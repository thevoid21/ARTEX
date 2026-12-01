package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"

	"github.com/Autumn-27/artex/agent"
	"github.com/Autumn-27/artex/db"
	actool "github.com/Autumn-27/norma/tool"
)

// merge_findings and delete_finding: the clean-up half of duplicate handling.
//
// report_finding stops a confident duplicate at registration, but one that got through
// stayed forever: an agent had no way to merge or delete it, only a person could delete
// it, and nothing could merge it at all. Agents then wrote a "deduplicated view" into a
// markdown file, leaving the findings list and the counts wrong.
//
// Both tools are deliberately narrow. They act only on findings of the caller's own task
// (never inherited ones, never another task's), need a task context, and require a
// reason that is logged and, for a merge, written into the kept finding.

const (
	toolMergeFindings = "merge_findings"
	toolDeleteFinding = "delete_finding"

	// findingCleanupDefaultAgents are the agents the two tools are bound to by default:
	// the ones that look across a task's findings. Workers are left out on purpose: they
	// see one intent and should not be rewriting the task's findings list.
	findingCleanupDefaultAgents = `["planner","auto","mainagent"]`

	findingCleanupMinReason = 8
)

// findingEditableByCaller fails closed unless the caller runs for the task that owns
// the finding. Inherited findings (read-only copies from a source task) and findings of
// other tasks are refused, as is a caller with no task context at all.
func (s *Server) findingEditableByCaller(ctx context.Context, f *db.DBFinding, tool string) error {
	ids := findingCallerTaskIDs(ctx)
	if len(ids) == 0 {
		return fmt.Errorf("%s requires a task context; a manual chat cannot change a task's findings", tool)
	}
	inherited := false
	for _, id := range ids {
		task := s.m.ResolveTask(strconv.FormatInt(id, 10))
		if task == nil {
			continue
		}
		_, in, allowed := findingProvenanceInTask(task, f.TaskID)
		if !allowed {
			continue
		}
		if !in {
			return nil
		}
		inherited = true
	}
	if inherited {
		return fmt.Errorf("finding %d is inherited from another task and is read-only here; change it in the source task", f.ID)
	}
	return fmt.Errorf("finding %d belongs to another task; %s only works on this task's own findings", f.ID, tool)
}

// loadEditableFinding resolves a standalone finding id and checks the caller may edit it.
func (s *Server) loadEditableFinding(ctx context.Context, id int64, tool string) (*db.DBFinding, error) {
	if id <= 0 {
		return nil, errors.New("finding ids must be the standalone finding_id (from list_findings / list_task_findings), not an exploration node id")
	}
	f, err := s.m.pg.GetFinding(id)
	if err != nil {
		return nil, err
	}
	if f == nil {
		return nil, fmt.Errorf("no finding with finding_id=%d; use the standalone finding_id from list_findings / list_task_findings (not the exploration node id)", id)
	}
	if err := s.findingEditableByCaller(ctx, f, tool); err != nil {
		return nil, err
	}
	return f, nil
}

func parseFindingIDList(raw []json.RawMessage) []int64 {
	out := make([]int64, 0, len(raw))
	for _, r := range raw {
		if id := parseProfileID(r); id > 0 {
			out = append(out, id)
		}
	}
	return out
}

func (s *Server) toolMergeFindings() actool.CoreTool {
	return wrTool(toolMergeFindings,
		"Merge duplicate findings of this task into one. Use it when two or more registered findings describe the SAME defect (same root cause, endpoint and parameter): the findings listed in merge_finding_ids are folded into keep_finding_id and deleted. "+
			"The kept finding receives their traffic bindings, affected assets, evidence text (appended under a 'Merged from duplicate finding' heading), finished retests, and the goals they proved; its severity is raised to the highest of the group, never lowered, and its report is marked out of date so it gets rewritten. "+
			"Choose as keep_finding_id the finding with the strongest evidence (verified, most bound traffic). Do NOT merge findings that are genuinely distinct (a different endpoint, parameter, or privilege level): those stay separate. "+
			"All ids are the standalone finding_id from list_findings / list_task_findings, not exploration node ids. Only this task's own findings can be merged (not inherited ones, and never across tasks); a finding with a retest in progress, or one already marked false_positive / duplicate / ignored as the kept one, is refused. A merge cannot be undone, so read the findings first. At most 20 findings per call.",
		objSchema(map[string]any{
			"keep_finding_id": map[string]any{"type": "integer", "description": "the finding that survives and absorbs the others (standalone finding_id)"},
			"merge_finding_ids": map[string]any{"type": "array", "items": map[string]any{"type": "integer"},
				"description": "the duplicate findings to fold into keep_finding_id and delete (standalone finding_ids)"},
			"reason": strParam("why these are the same defect, in one or two sentences; written into the kept finding's evidence"),
		}, "keep_finding_id", "merge_finding_ids", "reason"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Keep   json.RawMessage   `json:"keep_finding_id"`
				Merge  []json.RawMessage `json:"merge_finding_ids"`
				Reason string            `json:"reason"`
			}
			if err := json.Unmarshal(in, &a); err != nil {
				return actool.Errorf(err.Error()), nil
			}
			reason := strings.TrimSpace(a.Reason)
			if len([]rune(reason)) < findingCleanupMinReason {
				return actool.Errorf("reason is required: state why these findings are the same defect (it is recorded in the kept finding's evidence)"), nil
			}
			keepID := parseProfileID(a.Keep)
			mergeIDs := parseFindingIDList(a.Merge)
			if _, err := s.loadEditableFinding(ctx, keepID, toolMergeFindings); err != nil {
				return actool.Errorf(err.Error()), nil
			}
			for _, id := range mergeIDs {
				if _, err := s.loadEditableFinding(ctx, id, toolMergeFindings); err != nil {
					return actool.Errorf(err.Error()), nil
				}
			}
			res, err := s.m.pg.MergeFindings(ctx, keepID, mergeIDs, reason)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			ri := agent.RunInfoFrom(ctx)
			log.Printf("[finding] merge_findings task=%d keep=%d merged=%v bindings_moved=%d reason=%q", ri.TaskID, keepID, mergedIDs(res.Merged), res.BindingsMoved, reason)
			raw, _ := json.Marshal(struct {
				*db.MergeFindingsResult
				Note string `json:"note"`
			}{res, fmt.Sprintf("Merged %d finding(s) into finding_id %d. The merged findings no longer exist; use finding_id %d from now on. Its report is now out of date: rewrite it with update_finding_report (finding_id there is the node id %d) if you are the report writer, otherwise it will be refreshed by the report agent.", len(res.Merged), res.KeepID, res.KeepID, res.KeepNodeID)})
			return actool.Text(string(raw)), nil
		})
}

func mergedIDs(m []db.MergedFinding) []int64 {
	out := make([]int64, len(m))
	for i, f := range m {
		out[i] = f.ID
	}
	return out
}

func (s *Server) toolDeleteFinding() actool.CoreTool {
	return wrTool(toolDeleteFinding,
		"Permanently delete one finding of this task, together with its traffic bindings and exploration node. Use it only for a finding that should not exist: a duplicate with nothing to add, or one registered by mistake. "+
			"If the finding duplicates another one that has useful evidence, use merge_findings instead so the evidence is kept. If the finding is real but not exploitable or out of scope, do not delete it: it is a result, not clutter. "+
			"Goals that only this finding proved are reopened; goals another valid finding also proves stay met. finding_id is the standalone finding_id from list_findings / list_task_findings, not an exploration node id. "+
			"Only this task's own findings can be deleted (not inherited ones, never another task's), and not while a retest is in progress. This cannot be undone.",
		objSchema(map[string]any{
			"finding_id": map[string]any{"type": "integer", "description": "the finding to delete (standalone finding_id)"},
			"reason":     strParam("why this finding should be deleted, in one or two sentences; recorded in the server log"),
		}, "finding_id", "reason"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				FindingID json.RawMessage `json:"finding_id"`
				Reason    string          `json:"reason"`
			}
			if err := json.Unmarshal(in, &a); err != nil {
				return actool.Errorf(err.Error()), nil
			}
			reason := strings.TrimSpace(a.Reason)
			if len([]rune(reason)) < findingCleanupMinReason {
				return actool.Errorf("reason is required: state why this finding should be deleted (it is recorded in the server log)"), nil
			}
			id := parseProfileID(a.FindingID)
			if _, err := s.loadEditableFinding(ctx, id, toolDeleteFinding); err != nil {
				return actool.Errorf(err.Error()), nil
			}
			removed, err := s.m.pg.RemoveFinding(ctx, id)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			ri := agent.RunInfoFrom(ctx)
			log.Printf("[finding] delete_finding task=%d finding=%d name=%q severity=%s reason=%q", ri.TaskID, removed.ID, removed.Name, removed.Severity, reason)
			raw, _ := json.Marshal(struct {
				Deleted *db.MergedFinding `json:"deleted"`
				Note    string            `json:"note"`
			}{removed, "The finding is permanently deleted. Goals that only it proved were reopened."})
			return actool.Text(string(raw)), nil
		})
}
