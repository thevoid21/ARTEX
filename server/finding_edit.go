package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"

	"github.com/Autumn-27/artex/agent"
	"github.com/Autumn-27/artex/db"
	actool "github.com/Autumn-27/norma/tool"
)

// edit_finding: the missing edit half of the finding tools.
//
// Agents could register a finding (report_finding), write its report (update_finding_report),
// bind traffic to it, merge it and delete it, but not correct it: a wrong severity, a vague name,
// a summary or PoC that no longer matches the evidence, or a finding that turned out to be a false
// positive could only be fixed by a person in the UI.
//
// It follows merge_findings and delete_finding: it works only on findings of the caller's own
// task (never inherited ones, never another task's), needs a task context, and requires a reason.
// The reason is logged and, when the status changes, stored as the finding's status note, so the
// person reading the finding sees why an agent dismissed or confirmed it.
//
// The name avoids "update": update_finding_report already exists, and two names that differ by one
// word were being mixed up. This tool edits the finding's record; the long report is written by
// update_finding_report.

const (
	toolEditFinding = "edit_finding"
	// toolEditFindingOldName is what this tool was first called; its stale row is removed at startup.
	toolEditFindingOldName = "update_finding"
)

// editFindingFields are every argument the tool accepts. Anything else is refused by name instead of
// being ignored, so a caller that passes a field the tool does not have finds out at once.
var editFindingFields = []string{"finding_id", "finding_node_id", "reason", "name", "vulnclass", "severity", "summary", "evidence", "poc", "status"}

// editFindingStatuses are the statuses an agent may set: the four a person triages with.
// "fixed" and the others belong to the retest flow and to people, so they are not offered.
var editFindingStatuses = []string{db.FindingPending, db.FindingConfirmed, db.FindingFalsePositive, db.FindingDuplicate}

func (s *Server) toolEditFinding() actool.CoreTool {
	return wrTool(toolEditFinding,
		"Edit a registered finding of this task: its name, vulnerability class, severity, summary, evidence/PoC text, or triage status. Pass only the fields that should change. "+
			"Use it when a finding's severity or wording is wrong or has gone out of date, when its evidence/PoC text should be replaced (for example after re-testing against the real target), or when evidence shows it is a false positive (status false_positive), a repeat of another finding (status duplicate) or still unproven (status pending). "+
			"A reason is required: state the evidence for the change in one or two sentences. When you change the status the reason is saved as the finding's status note, which people and agents see next to the status, so make it specific (what you checked, or which finding it repeats). "+
			"Replacing the evidence text overwrites it, and marks the finding's detailed report as out of date. Do not lower a severity or dismiss a finding without evidence; a false_positive or duplicate stops the finding proving a goal. If it duplicates another finding that has useful evidence, use merge_findings instead so the evidence is kept. "+
			"This edits the finding record only. It does NOT write the long detailed report: that is update_finding_report (a different tool, and it takes the finding's node id). Traffic evidence is attached with bind_finding_traffic. "+
			"Identify the finding with finding_id (the standalone id from list_findings / list_task_findings) or with finding_node_id (the exploration node id, the one report_finding and update_finding_report use); pass one of them. "+
			"Only this task's own findings can be edited (not inherited ones, never another task's). Statuses you may set: pending, confirmed, false_positive, duplicate. Unknown arguments are refused.",
		objSchema(map[string]any{
			"finding_id":      map[string]any{"type": "integer", "description": "the finding to edit: its standalone finding_id (give this or finding_node_id)"},
			"finding_node_id": map[string]any{"type": "integer", "description": "the finding's exploration node id, as returned by report_finding (give this or finding_id)"},
			"name":            strParam("new vulnerability name (a readable title); omit to keep it"),
			"vulnclass":       strParam("new vulnerability class, such as xss or sqli; omit to keep it"),
			"severity":        map[string]any{"type": "string", "enum": []string{"critical", "high", "medium", "low"}, "description": "new severity; omit to keep it"},
			"summary":         strParam("new one-line summary of the finding; omit to keep it"),
			"evidence":        strParam("new evidence / PoC text (the command and the key output lines that prove it); replaces the old text; omit to keep it. 'poc' is accepted as another name for it"),
			"status": map[string]any{"type": "string", "enum": editFindingStatuses,
				"description": "new triage status; omit to keep it. The reason becomes its status note"},
			"reason": strParam("the evidence for the change, in one or two sentences; logged, and saved as the status note when the status changes"),
		}, "reason"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var rawArgs map[string]json.RawMessage
			if err := json.Unmarshal(in, &rawArgs); err != nil {
				return actool.Errorf(err.Error()), nil
			}
			if unknown := unknownEditFindingArgs(rawArgs); len(unknown) > 0 {
				return actool.Errorf(fmt.Sprintf("unknown argument(s) %s. edit_finding accepts only: %s. The detailed report is written with update_finding_report, and traffic is attached with bind_finding_traffic.",
					strings.Join(unknown, ", "), strings.Join(editFindingFields, ", "))), nil
			}
			var a struct {
				FindingID     json.RawMessage `json:"finding_id"`
				FindingNodeID json.RawMessage `json:"finding_node_id"`
				Name          *string         `json:"name"`
				VulnClass     *string         `json:"vulnclass"`
				Severity      *string         `json:"severity"`
				Summary       *string         `json:"summary"`
				Evidence      *string         `json:"evidence"`
				PoC           *string         `json:"poc"`
				Status        *string         `json:"status"`
				Reason        string          `json:"reason"`
			}
			if err := json.Unmarshal(in, &a); err != nil {
				return actool.Errorf(err.Error()), nil
			}
			evidence := a.Evidence
			if a.PoC != nil {
				if evidence != nil && strings.TrimSpace(*evidence) != strings.TrimSpace(*a.PoC) {
					return actool.Errorf("pass the evidence text as evidence or as poc, not both with different text"), nil
				}
				evidence = a.PoC
			}
			fields := db.FindingFieldUpdate{Name: a.Name, VulnClass: a.VulnClass, Severity: a.Severity, Summary: a.Summary, Evidence: evidence}
			if a.Status == nil && fieldsEmpty(fields) {
				return actool.Errorf("nothing to edit: provide at least one of name, vulnclass, severity, summary, evidence, status"), nil
			}
			reason := strings.TrimSpace(a.Reason)
			if len([]rune(reason)) < findingCleanupMinReason {
				return actool.Errorf("reason is required: state the evidence for this change (it is logged, and saved as the status note when the status changes)"), nil
			}
			status := ""
			if a.Status != nil {
				status = strings.ToLower(strings.TrimSpace(*a.Status))
				if !statusAllowedForAgent(status) {
					return actool.Errorf(fmt.Sprintf("status must be one of %s (got %q); a fixed status is set by a passed retest", strings.Join(editFindingStatuses, ", "), strings.TrimSpace(*a.Status))), nil
				}
			}
			id, err := s.resolveEditFindingID(parseProfileID(a.FindingID), parseProfileID(a.FindingNodeID))
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			before, err := s.loadEditableFinding(ctx, id, toolEditFinding)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}

			type statusChange struct {
				From string `json:"from"`
				To   string `json:"to"`
			}
			result := struct {
				FindingID     int64                   `json:"finding_id"`
				FindingNodeID int64                   `json:"finding_node_id,omitempty"`
				Changed       []db.FindingFieldChange `json:"changed_fields"`
				Status        *statusChange           `json:"status,omitempty"`
				Note          string                  `json:"note"`
			}{FindingID: id, Changed: []db.FindingFieldChange{}}
			if before.NodeID != nil {
				result.FindingNodeID = *before.NodeID
			}

			if !fieldsEmpty(fields) {
				_, changes, err := s.m.pg.UpdateFindingFields(ctx, id, fields)
				if err != nil {
					if errors.Is(err, db.ErrFindingUpdateInvalid) {
						return actool.Errorf(err.Error()), nil
					}
					return actool.Errorf("could not edit the finding: " + err.Error()), nil
				}
				if changes != nil {
					result.Changed = changes
				}
			}
			if status != "" {
				note := reason
				from, found, _, err := s.m.pg.SetFindingStatusWithNoteNotify(ctx, id, status, &note)
				if err != nil {
					applied := "no field was changed"
					if len(result.Changed) > 0 {
						applied = "the field changes above were already saved"
					}
					return actool.Errorf(fmt.Sprintf("could not set the status (%s): %v", applied, err)), nil
				}
				if !found {
					return actool.Errorf(fmt.Sprintf("finding %d no longer exists", id)), nil
				}
				if from == "" {
					from = before.Status
				}
				result.Status = &statusChange{From: from, To: status}
			}

			ri := agent.RunInfoFrom(ctx)
			log.Printf("[finding] edit_finding task=%d finding=%d fields=%v status=%q reason=%q", ri.TaskID, id, changedFieldNames(result.Changed), status, reason)
			const reportHint = " If its detailed report mentions the old values, rewrite it with update_finding_report if you have that tool; otherwise tell the operator or the reporter."
			switch {
			case len(result.Changed) == 0 && result.Status == nil:
				result.Note = "Nothing changed: every value already matched. Do not call edit_finding again for this finding unless something needs to change."
			case result.Status != nil && result.Status.From != result.Status.To:
				result.Note = fmt.Sprintf("Finding %d edited. The reason is saved as its status note.%s", id, reportHint)
			default:
				result.Note = fmt.Sprintf("Finding %d edited.%s", id, reportHint)
			}
			raw, _ := json.Marshal(result)
			return actool.Text(string(raw)), nil
		})
}

// unknownEditFindingArgs lists the arguments edit_finding does not have, sorted.
func unknownEditFindingArgs(args map[string]json.RawMessage) []string {
	known := make(map[string]bool, len(editFindingFields))
	for _, f := range editFindingFields {
		known[f] = true
	}
	var out []string
	for k := range args {
		if !known[k] {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// resolveEditFindingID turns finding_id and/or finding_node_id into the standalone finding id. A
// number that is not a finding_id but is a finding's node id gets a pointed hint, because the two
// ids are easy to mix up (update_finding_report and report_finding use the node id).
func (s *Server) resolveEditFindingID(id, nodeID int64) (int64, error) {
	if nodeID > 0 {
		fid, err := s.m.pg.FindingIDByNodeID(nodeID)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, fmt.Errorf("node %d is not a finding; finding_node_id is the exploration node id that report_finding returned", nodeID)
		}
		if err != nil {
			return 0, err
		}
		if id > 0 && id != fid {
			return 0, fmt.Errorf("finding_id %d and finding_node_id %d point at different findings (node %d is finding_id %d); pass only one", id, nodeID, nodeID, fid)
		}
		return fid, nil
	}
	if id <= 0 {
		return 0, errors.New("finding_id (the standalone id from list_findings) or finding_node_id (the node id from report_finding) is required")
	}
	if f, _ := s.m.pg.GetFinding(id); f == nil {
		if fid, err := s.m.pg.FindingIDByNodeID(id); err == nil {
			return 0, fmt.Errorf("%d is a node id, not a finding_id (it is finding_id %d). Pass finding_node_id=%d, or finding_id=%d", id, fid, id, fid)
		}
	}
	return id, nil
}

func fieldsEmpty(u db.FindingFieldUpdate) bool {
	return u.Name == nil && u.VulnClass == nil && u.Severity == nil && u.Summary == nil && u.Evidence == nil
}

func statusAllowedForAgent(status string) bool {
	for _, s := range editFindingStatuses {
		if s == status {
			return true
		}
	}
	return false
}

func changedFieldNames(c []db.FindingFieldChange) []string {
	out := make([]string, len(c))
	for i, ch := range c {
		out[i] = ch.Field
	}
	return out
}
