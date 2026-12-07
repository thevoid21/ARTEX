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
// or a summary or PoC that no longer matches the evidence could only be fixed by a person in the UI.
//
// It follows merge_findings and delete_finding: it works only on findings of the caller's own
// task (never inherited ones, never another task's), needs a task context, and requires a reason
// that is logged.
//
// The triage status is deliberately NOT editable here. Whether a finding is confirmed, a false
// positive or a duplicate is a person's decision, made on the Findings page. An agent that thinks a
// finding is a false positive or a duplicate says so, with its evidence; it does not decide.
//
// It edits every part of a finding except the status: name, class, severity, summary, evidence/PoC
// text, counter-evidence, confidence rationale, affected assets, and the long detailed report. The
// report goes through the same checks as update_finding_report (the evidence-version guard, and the
// proof-of-exploitation and quote checks that decide whether the finding is "verified"), so an agent
// that has this tool does not also need that one.
//
// The name avoids "update": update_finding_report already exists, and two names that differ by one
// word were being mixed up.

const (
	toolEditFinding = "edit_finding"
	// toolEditFindingOldName is what this tool was first called; its stale row is removed at startup.
	toolEditFindingOldName = "update_finding"
)

// editFindingFields are every argument the tool accepts. Anything else is refused by name instead of
// being ignored, so a caller that passes a field the tool does not have finds out at once.
var editFindingFields = []string{"finding_id", "finding_node_id", "reason", "name", "vulnclass", "severity", "summary", "evidence", "poc",
	"counterevidence", "confidence_rationale", "asset_ids", "report", "evidence_version", "poe_level", "evidence_quotes"}

// editFindingReportMax is a sanity cap on the detailed report (it is stored as one text value).
const editFindingReportMax = 300000

func (s *Server) toolEditFinding() actool.CoreTool {
	return wrTool(toolEditFinding,
		"Edit a registered finding of this task. You can change any of: name, vulnerability class, severity, summary, evidence/PoC text, counterevidence, confidence_rationale, affected assets (asset_ids), and the long detailed report (report). Pass only the fields that should change. "+
			"Use it when a finding's severity or wording is wrong or out of date, when its evidence/PoC text should be replaced (for example after re-testing against the real target), or when its detailed report must be rewritten to match. "+
			"A reason is required: state the evidence for the change in one or two sentences; it is logged. "+
			"Replacing the evidence text overwrites it and marks the detailed report as out of date. Do not lower a severity without evidence. "+
			"Writing the report: pass the full Markdown text as report; it replaces the old report whole. Also pass evidence_version (from get_finding_traffic) so the report is recorded as written against the current evidence, and poe_level (3 or 4 when you proved it) with evidence_quotes (exact lines copied from a bound proof response) if the finding should reach verified; these are the same rules as update_finding_report. If you change the evidence in the same call, the new report counts as current and evidence_version is not needed. "+
			"You CANNOT change a finding's triage status (confirmed, false positive, duplicate...): that is decided by a person on the Findings page. If you believe a finding is a false positive, say so with your evidence in your report to the operator and leave the status alone. If it is a true duplicate of another finding that has useful evidence, use merge_findings. "+
			"Traffic evidence is attached with bind_finding_traffic. "+
			"Identify the finding with finding_id (the standalone id from list_findings / list_task_findings) or with finding_node_id (the exploration node id, the one report_finding and update_finding_report use); pass one of them. "+
			"Only this task's own findings can be edited (not inherited ones, never another task's). Unknown arguments are refused.",
		objSchema(map[string]any{
			"finding_id":           map[string]any{"type": "integer", "description": "the finding to edit: its standalone finding_id (give this or finding_node_id)"},
			"finding_node_id":      map[string]any{"type": "integer", "description": "the finding's exploration node id, as returned by report_finding (give this or finding_id)"},
			"name":                 strParam("new vulnerability name (a readable title); omit to keep it"),
			"vulnclass":            strParam("new vulnerability class, such as xss or sqli; omit to keep it"),
			"severity":             map[string]any{"type": "string", "enum": []string{"critical", "high", "medium", "low"}, "description": "new severity; omit to keep it"},
			"summary":              strParam("new one-line summary of the finding; omit to keep it"),
			"evidence":             strParam("new evidence / PoC text (the command and the key output lines that prove it); replaces the old text; omit to keep it. 'poc' is accepted as another name for it"),
			"counterevidence":      strParam("what you tested that did not work (variants or bypasses that were blocked or came back negative); replaces the old note; an empty string clears it; omit to keep it"),
			"confidence_rationale": strParam("why the conclusion holds (which observation rules out the benign explanation); replaces the old note; an empty string clears it; omit to keep it"),
			"asset_ids": map[string]any{"type": "array", "items": map[string]any{"type": "integer"},
				"description": "the finding's affected assets, as ids from list_assets; REPLACES the whole set (an empty list means none); omit to keep it"},
			"report":           strParam("the full detailed report in Markdown (overview, impact, reproduction steps, evidence, fix advice); replaces the old report whole; omit to keep it"),
			"evidence_version": map[string]any{"type": "integer", "description": "with report: the evidence version returned by get_finding_traffic; prevents the report from overwriting newer evidence changes, and records the report as current"},
			"poe_level":        map[string]any{"type": "integer", "description": "with report: proof-of-exploitation level 0-4: 1 error/timing/response variation, 2 structural manipulation, 3 actual data extracted, 4 critical impact. L3 is the minimum for verified. Omit or 0 when not proven"},
			"evidence_quotes":  map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "with report: exact lines copied from a bound proof/verification response body (get_finding_traffic), never from memory; the server checks each one verbatim after whitespace normalization"},
			"reason":           strParam("the evidence for the change, in one or two sentences; logged"),
		}, "reason"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var rawArgs map[string]json.RawMessage
			if err := json.Unmarshal(in, &rawArgs); err != nil {
				return actool.Errorf(err.Error()), nil
			}
			if _, ok := rawArgs["status"]; ok {
				return actool.Errorf("status cannot be changed by an agent: the triage status of a finding is decided by a person on the Findings page. " +
					"If you believe this finding is a false positive, say so with your evidence in your report to the operator and leave the status alone. " +
					"If it is a true duplicate of another finding, use merge_findings."), nil
			}
			if unknown := unknownEditFindingArgs(rawArgs); len(unknown) > 0 {
				return actool.Errorf(fmt.Sprintf("unknown argument(s) %s. edit_finding accepts only: %s. Traffic is attached with bind_finding_traffic.",
					strings.Join(unknown, ", "), strings.Join(editFindingFields, ", "))), nil
			}
			var a struct {
				FindingID     json.RawMessage    `json:"finding_id"`
				FindingNodeID json.RawMessage    `json:"finding_node_id"`
				Name          *string            `json:"name"`
				VulnClass     *string            `json:"vulnclass"`
				Severity      *string            `json:"severity"`
				Summary       *string            `json:"summary"`
				Evidence      *string            `json:"evidence"`
				PoC           *string            `json:"poc"`
				Counter       *string            `json:"counterevidence"`
				Rationale     *string            `json:"confidence_rationale"`
				AssetIDs      *[]json.RawMessage `json:"asset_ids"`
				Report        *string            `json:"report"`
				EvidenceVer   *int64             `json:"evidence_version"`
				PoELevel      *int               `json:"poe_level"`
				Quotes        []string           `json:"evidence_quotes"`
				Reason        string             `json:"reason"`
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
			fields := db.FindingFieldUpdate{Name: a.Name, VulnClass: a.VulnClass, Severity: a.Severity, Summary: a.Summary, Evidence: evidence,
				Counterevidence: a.Counter, ConfidenceRationale: a.Rationale}
			if a.AssetIDs != nil {
				ids := parseFindingIDList(*a.AssetIDs)
				if len(ids) != len(*a.AssetIDs) {
					return actool.Errorf("asset_ids must be a list of positive asset ids from list_assets"), nil
				}
				fields.AssetIDs = &ids
			}
			report := ""
			poe := 0
			if a.Report != nil {
				report = strings.TrimSpace(*a.Report)
				if report == "" {
					return actool.Errorf("report cannot be empty; omit it to keep the current report"), nil
				}
				if n := len([]rune(report)); n > editFindingReportMax {
					return actool.Errorf(fmt.Sprintf("report is too long (%d characters, at most %d)", n, editFindingReportMax)), nil
				}
				if a.PoELevel != nil {
					poe = *a.PoELevel
				}
				if poe < 0 || poe > 4 {
					return actool.Errorf(fmt.Sprintf("invalid poe_level %d (want 0-4)", poe)), nil
				}
			} else if a.EvidenceVer != nil || a.PoELevel != nil || len(a.Quotes) > 0 {
				return actool.Errorf("evidence_version, poe_level and evidence_quotes only apply together with report; pass report, or remove them"), nil
			}
			if fieldsEmpty(fields) && a.Report == nil {
				return actool.Errorf("nothing to edit: provide at least one of name, vulnclass, severity, summary, evidence, counterevidence, confidence_rationale, asset_ids, report"), nil
			}
			reason := strings.TrimSpace(a.Reason)
			if len([]rune(reason)) < findingCleanupMinReason {
				return actool.Errorf("reason is required: state the evidence for this change (it is logged)"), nil
			}
			id, err := s.resolveEditFindingID(parseProfileID(a.FindingID), parseProfileID(a.FindingNodeID))
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			before, err := s.loadEditableFinding(ctx, id, toolEditFinding)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}

			result := struct {
				FindingID     int64                   `json:"finding_id"`
				FindingNodeID int64                   `json:"finding_node_id,omitempty"`
				Changed       []db.FindingFieldChange `json:"changed_fields"`
				Report        *editReportResult       `json:"report,omitempty"`
				Verification  *editVerification       `json:"verification,omitempty"`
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
			evidenceChanged := false
			for _, c := range result.Changed {
				if c.Field == "evidence" {
					evidenceChanged = true
				}
			}

			if a.Report != nil {
				saved := ""
				if len(result.Changed) > 0 {
					saved = " (the field changes above were already saved)"
				}
				if before.NodeID == nil {
					return actool.Errorf("this finding has no exploration node, so its report cannot be written here" + saved), nil
				}
				if err := s.findingReportWritableByCaller(ctx, before); err != nil {
					return actool.Errorf(err.Error() + saved), nil
				}
				// A report written together with new evidence is current for it. Otherwise the agent's
				// evidence_version is the guard: a stale one is refused, and none leaves the report marked out of date.
				var ver *int64
				if evidenceChanged {
					if cur, _ := s.m.pg.GetFinding(id); cur != nil {
						v := cur.EvidenceVersion
						ver = &v
					}
				} else if a.EvidenceVer != nil {
					ver = a.EvidenceVer
				}
				n, err := s.m.pg.SetFindingReportVersionByNodeID(ctx, *before.NodeID, report, ver)
				if errors.Is(err, db.ErrEvidenceConflict) {
					return actool.Errorf("the finding's traffic evidence changed since you read it (evidence_version is stale); read it again with get_finding_traffic and retry with the new evidence_version" + saved), nil
				}
				if err != nil {
					return actool.Errorf("could not write the report: " + err.Error() + saved), nil
				}
				if n == 0 {
					return actool.Errorf(fmt.Sprintf("no vulnerability record found for finding_node_id=%d", *before.NodeID)), nil
				}
				// The report is saved; verification only decides the status. A downgrade is recorded and
				// reported, never used to drop the report.
				status, note := s.assessFindingVerification(ctx, id, poe, a.Quotes)
				if err := s.m.pg.SetFindingVerification(id, status, poe, note); err != nil {
					return actool.Errorf("report saved, but verification not recorded: " + err.Error()), nil
				}
				// Whether the report counts as current is read back, not guessed: a finding that never had
				// traffic evidence has nothing the report could be behind.
				current := ver != nil
				if after, _ := s.m.pg.GetFinding(id); after != nil {
					current = after.ReportEvidenceVersion == after.EvidenceVersion
				}
				result.Report = &editReportResult{Characters: len([]rune(report)), Current: current}
				result.Verification = &editVerification{Status: status, POELevel: poe, Note: note}
			}

			ri := agent.RunInfoFrom(ctx)
			log.Printf("[finding] edit_finding task=%d finding=%d fields=%v report=%v reason=%q", ri.TaskID, id, changedFieldNames(result.Changed), a.Report != nil, reason)
			switch {
			case len(result.Changed) == 0 && result.Report == nil:
				result.Note = "Nothing changed: every value already matched. Do not call edit_finding again for this finding unless something needs to change."
			case result.Report != nil && !result.Report.Current:
				result.Note = fmt.Sprintf("Finding %d edited and its report written, but the report is marked out of date because no evidence_version was given. Pass the evidence_version from get_finding_traffic to record it as current.", id)
			case result.Report != nil:
				result.Note = fmt.Sprintf("Finding %d edited and its report written.", id)
			case evidenceChanged:
				result.Note = fmt.Sprintf("Finding %d edited. Its evidence changed, so its detailed report is now out of date: rewrite it by calling edit_finding again with report.", id)
			default:
				result.Note = fmt.Sprintf("Finding %d edited. If its detailed report mentions the old values, rewrite it with report.", id)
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

// editReportResult and editVerification are the report part of the reply.
type editReportResult struct {
	Characters int  `json:"characters"`
	Current    bool `json:"current"`
}

type editVerification struct {
	Status   string `json:"status"`
	POELevel int    `json:"poe_level"`
	Note     string `json:"note,omitempty"`
}

func fieldsEmpty(u db.FindingFieldUpdate) bool {
	return u.Name == nil && u.VulnClass == nil && u.Severity == nil && u.Summary == nil && u.Evidence == nil &&
		u.Counterevidence == nil && u.ConfidenceRationale == nil && u.AssetIDs == nil
}

func changedFieldNames(c []db.FindingFieldChange) []string {
	out := make([]string, len(c))
	for i, ch := range c {
		out[i] = ch.Field
	}
	return out
}
