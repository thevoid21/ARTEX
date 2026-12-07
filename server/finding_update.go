package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"

	"github.com/Autumn-27/artex/agent"
	"github.com/Autumn-27/artex/db"
	actool "github.com/Autumn-27/norma/tool"
)

// update_finding: the missing edit half of the finding tools.
//
// Agents could register a finding (report_finding), write its report (update_finding_report),
// bind traffic to it, merge it and delete it, but not correct it: a wrong severity, a vague
// name, a summary that no longer matches the evidence, or a finding that turned out to be a
// false positive could only be fixed by a person in the UI.
//
// It follows merge_findings and delete_finding: it works only on findings of the caller's own
// task (never inherited ones, never another task's), needs a task context, and requires a
// reason. The reason is logged and, when the status changes, stored as the finding's status
// note, so the person reading the finding sees why an agent dismissed or confirmed it.

const toolUpdateFinding = "update_finding"

// updateFindingStatuses are the statuses an agent may set: the four a person triages with.
// "fixed" and the others belong to the retest flow and to people, so they are not offered.
var updateFindingStatuses = []string{db.FindingPending, db.FindingConfirmed, db.FindingFalsePositive, db.FindingDuplicate}

func (s *Server) toolUpdateFinding() actool.CoreTool {
	return wrTool(toolUpdateFinding,
		"Correct a registered finding of this task: its name, vulnerability class, severity, summary, or triage status. Pass only the fields that should change. "+
			"Use it when a finding's severity or wording is wrong or has gone out of date, or when evidence shows it is a false positive (status false_positive), a repeat of another finding (status duplicate) or still unproven (status pending). "+
			"A reason is required: state the evidence for the change in one or two sentences. When you change the status the reason is saved as the finding's status note, which people and agents see next to the status, so make it specific (what you checked, or which finding it repeats). "+
			"Do not lower a severity or dismiss a finding without evidence; a false_positive or duplicate stops the finding proving a goal. If it duplicates another finding that has useful evidence, use merge_findings instead so the evidence is kept. "+
			"This changes the finding record only; to change its detailed report use update_finding_report. finding_id is the standalone finding_id from list_findings / list_task_findings, not an exploration node id. "+
			"Only this task's own findings can be updated (not inherited ones, never another task's). Statuses you may set: pending, confirmed, false_positive, duplicate.",
		objSchema(map[string]any{
			"finding_id": map[string]any{"type": "integer", "description": "the finding to update (standalone finding_id)"},
			"name":       strParam("new vulnerability name (a readable title); omit to keep it"),
			"vulnclass":  strParam("new vulnerability class, such as xss or sqli; omit to keep it"),
			"severity":   map[string]any{"type": "string", "enum": []string{"critical", "high", "medium", "low"}, "description": "new severity; omit to keep it"},
			"summary":    strParam("new one-line summary of the finding; omit to keep it"),
			"status": map[string]any{"type": "string", "enum": updateFindingStatuses,
				"description": "new triage status; omit to keep it. The reason becomes its status note"},
			"reason": strParam("the evidence for the change, in one or two sentences; logged, and saved as the status note when the status changes"),
		}, "finding_id", "reason"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				FindingID json.RawMessage `json:"finding_id"`
				Name      *string         `json:"name"`
				VulnClass *string         `json:"vulnclass"`
				Severity  *string         `json:"severity"`
				Summary   *string         `json:"summary"`
				Status    *string         `json:"status"`
				Reason    string          `json:"reason"`
			}
			if err := json.Unmarshal(in, &a); err != nil {
				return actool.Errorf(err.Error()), nil
			}
			fields := db.FindingFieldUpdate{Name: a.Name, VulnClass: a.VulnClass, Severity: a.Severity, Summary: a.Summary}
			if a.Status == nil && fieldsEmpty(fields) {
				return actool.Errorf("nothing to update: provide at least one of name, vulnclass, severity, summary, status"), nil
			}
			reason := strings.TrimSpace(a.Reason)
			if len([]rune(reason)) < findingCleanupMinReason {
				return actool.Errorf("reason is required: state the evidence for this change (it is logged, and saved as the status note when the status changes)"), nil
			}
			status := ""
			if a.Status != nil {
				status = strings.ToLower(strings.TrimSpace(*a.Status))
				if !statusAllowedForAgent(status) {
					return actool.Errorf(fmt.Sprintf("status must be one of %s (got %q); a fixed status is set by a passed retest", strings.Join(updateFindingStatuses, ", "), strings.TrimSpace(*a.Status))), nil
				}
			}
			id := parseProfileID(a.FindingID)
			before, err := s.loadEditableFinding(ctx, id, toolUpdateFinding)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}

			type statusChange struct {
				From string `json:"from"`
				To   string `json:"to"`
			}
			result := struct {
				FindingID int64                   `json:"finding_id"`
				Changed   []db.FindingFieldChange `json:"changed_fields"`
				Status    *statusChange           `json:"status,omitempty"`
				Note      string                  `json:"note"`
			}{FindingID: id, Changed: []db.FindingFieldChange{}}

			if !fieldsEmpty(fields) {
				_, changes, err := s.m.pg.UpdateFindingFields(ctx, id, fields)
				if err != nil {
					if errors.Is(err, db.ErrFindingUpdateInvalid) {
						return actool.Errorf(err.Error()), nil
					}
					return actool.Errorf("could not update the finding: " + err.Error()), nil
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
			log.Printf("[finding] update_finding task=%d finding=%d fields=%v status=%q reason=%q", ri.TaskID, id, changedFieldNames(result.Changed), status, reason)
			switch {
			case len(result.Changed) == 0 && result.Status == nil:
				result.Note = "Nothing changed: every value already matched."
			case result.Status != nil && result.Status.From != result.Status.To:
				result.Note = fmt.Sprintf("Finding %d updated. The reason is saved as its status note. If its report mentions the old values, rewrite it with update_finding_report.", id)
			default:
				result.Note = fmt.Sprintf("Finding %d updated. If its report mentions the old values, rewrite it with update_finding_report.", id)
			}
			raw, _ := json.Marshal(result)
			return actool.Text(string(raw)), nil
		})
}

func fieldsEmpty(u db.FindingFieldUpdate) bool {
	return u.Name == nil && u.VulnClass == nil && u.Severity == nil && u.Summary == nil
}

func statusAllowedForAgent(status string) bool {
	for _, s := range updateFindingStatuses {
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
