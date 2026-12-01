package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/Autumn-27/artex/agent"
	"github.com/Autumn-27/artex/db"
)

// mergeToolFinding records one more finding on the same task as base.
func mergeToolFinding(t *testing.T, s *Server, base *db.RecordedFinding, name, severity, evidence string) *db.RecordedFinding {
	t.Helper()
	bf, err := s.m.pg.GetFinding(base.FindingID)
	if err != nil || bf == nil || bf.TaskID == nil {
		t.Fatalf("load base finding: %v %+v", err, bf)
	}
	task, err := s.m.pg.GetTask(*bf.TaskID)
	if err != nil || task == nil {
		t.Fatalf("load task: %v", err)
	}
	var rec *db.RecordedFinding
	err = s.m.pg.WithEvidenceTx(context.Background(), func(tx *sql.Tx) error {
		var e error
		rec, e = db.RecordFindingTx(context.Background(), tx, db.RecordFindingInput{
			TaskID: task.ID, ExplorationID: task.ExplorationID, Worker: "test", VulnClass: "XSS",
			Name: name, Severity: severity, Summary: name, Evidence: evidence,
		}, nil)
		return e
	})
	if err != nil {
		t.Fatalf("record finding %q: %v", name, err)
	}
	t.Cleanup(func() { _, _ = s.m.pg.DeleteFinding(rec.FindingID) })
	return rec
}

func TestMergeAndDeleteFindingToolsAreRegisteredForPlanningAgents(t *testing.T) {
	skipWithoutDSN(t)
	s := &Server{}
	names := map[string]bool{}
	for _, tool := range s.orchestrationTools() {
		names[tool.Name()] = true
	}
	for _, want := range []string{"merge_findings", "delete_finding"} {
		if !names[want] {
			t.Fatalf("%s is not in the orchestration tool list, so it would never be seeded or offered to an agent", want)
		}
	}
	var agents []string
	if err := json.Unmarshal([]byte(findingCleanupDefaultAgents), &agents); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(agents, ",")
	for _, want := range []string{"planner", "auto", "mainagent"} {
		if !strings.Contains(got, want) {
			t.Fatalf("default agents %q should include %s", got, want)
		}
	}
	if strings.Contains(got, "worker") {
		t.Fatalf("default agents %q must not include worker: a worker sees one intent, not the task's findings", got)
	}
}

func TestMergeFindingsToolMergesWithinTheCallersTask(t *testing.T) {
	s, f, _ := trafficEvidenceServer(t)
	dup := mergeToolFinding(t, s, f, "dup of the first", "critical", "dup evidence text")
	ctx := findingTaskContext(t, s, f.NodeID)

	in := map[string]any{"keep_finding_id": f.FindingID, "merge_finding_ids": []int64{dup.FindingID}, "reason": "same endpoint and parameter, found twice"}
	out := workflowCall(t, ctx, s.toolMergeFindings(), in, false)
	if !strings.Contains(out, fmt.Sprintf(`"keep_finding_id":%d`, f.FindingID)) || !strings.Contains(out, `"severity":"critical"`) {
		t.Fatalf("unexpected merge result: %s", out)
	}
	if got, _ := s.m.pg.GetFinding(dup.FindingID); got != nil {
		t.Fatal("merged finding should be deleted")
	}
	kept, _ := s.m.pg.GetFinding(f.FindingID)
	if kept == nil || !strings.Contains(kept.Evidence, "dup evidence text") || !strings.Contains(kept.Evidence, "same endpoint and parameter") {
		t.Fatalf("kept finding should carry the merged evidence and the reason: %+v", kept)
	}
}

func TestFindingCleanupToolsRequireAReasonAndATaskContext(t *testing.T) {
	s, f, _ := trafficEvidenceServer(t)
	dup := mergeToolFinding(t, s, f, "dup", "low", "")
	ctx := findingTaskContext(t, s, f.NodeID)
	merge := map[string]any{"keep_finding_id": f.FindingID, "merge_finding_ids": []int64{dup.FindingID}, "reason": "same defect, found twice"}

	if out := workflowCall(t, ctx, s.toolMergeFindings(), map[string]any{"keep_finding_id": f.FindingID, "merge_finding_ids": []int64{dup.FindingID}, "reason": "  "}, true); !strings.Contains(out, "reason is required") {
		t.Fatalf("merge without a reason: %s", out)
	}
	if out := workflowCall(t, ctx, s.toolDeleteFinding(), map[string]any{"finding_id": dup.FindingID, "reason": "dup"}, true); !strings.Contains(out, "reason is required") {
		t.Fatalf("delete with a too-short reason: %s", out)
	}
	// A manual chat has no task: it must not be able to rewrite a task's findings.
	manual := context.Background()
	if out := workflowCall(t, manual, s.toolMergeFindings(), merge, true); !strings.Contains(out, "requires a task context") {
		t.Fatalf("merge with no task context: %s", out)
	}
	if out := workflowCall(t, manual, s.toolDeleteFinding(), map[string]any{"finding_id": dup.FindingID, "reason": "duplicate of the first"}, true); !strings.Contains(out, "requires a task context") {
		t.Fatalf("delete with no task context: %s", out)
	}
	for _, id := range []int64{f.FindingID, dup.FindingID} {
		if got, _ := s.m.pg.GetFinding(id); got == nil {
			t.Fatalf("finding %d was deleted by a refused call", id)
		}
	}
}

func TestFindingCleanupToolsRefuseAnotherTasksFindings(t *testing.T) {
	s, f, _ := trafficEvidenceServer(t)
	mine := mergeToolFinding(t, s, f, "mine", "high", "")

	other, err := s.m.CreateTask("another task", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	otherID := int64(atoiDefault(other.ID, 0))
	t.Cleanup(func() {
		_, _ = s.m.pg.DeleteFindingsByTask(otherID)
		_ = s.m.pg.DeleteTask(otherID)
	})
	task, err := s.m.pg.GetTask(otherID)
	if err != nil || task == nil {
		t.Fatalf("load other task: %v", err)
	}
	var theirs *db.RecordedFinding
	err = s.m.pg.WithEvidenceTx(context.Background(), func(tx *sql.Tx) error {
		var e error
		theirs, e = db.RecordFindingTx(context.Background(), tx, db.RecordFindingInput{
			TaskID: task.ID, ExplorationID: task.ExplorationID, Worker: "test", VulnClass: "XSS", Name: "theirs", Severity: "high", Summary: "theirs",
		}, nil)
		return e
	})
	if err != nil {
		t.Fatal(err)
	}

	// The caller runs for the first task: the other task's finding is off limits.
	ctx := agent.WithRunInfo(context.Background(), agent.RunInfo{TaskID: *mergeTestTaskID(t, s, f.FindingID)})
	if out := workflowCall(t, ctx, s.toolDeleteFinding(), map[string]any{"finding_id": theirs.FindingID, "reason": "not my finding, trying anyway"}, true); !strings.Contains(out, "another task") {
		t.Fatalf("delete another task's finding: %s", out)
	}
	if out := workflowCall(t, ctx, s.toolMergeFindings(), map[string]any{"keep_finding_id": mine.FindingID, "merge_finding_ids": []int64{theirs.FindingID}, "reason": "not my finding, trying anyway"}, true); !strings.Contains(out, "another task") {
		t.Fatalf("merge another task's finding: %s", out)
	}
	if got, _ := s.m.pg.GetFinding(theirs.FindingID); got == nil {
		t.Fatal("another task's finding must survive")
	}
}

func mergeTestTaskID(t *testing.T, s *Server, findingID int64) *int64 {
	t.Helper()
	f, err := s.m.pg.GetFinding(findingID)
	if err != nil || f == nil || f.TaskID == nil {
		t.Fatalf("load finding %d: %v", findingID, err)
	}
	return f.TaskID
}

func TestDeleteFindingToolRemovesOwnTaskFinding(t *testing.T) {
	s, f, _ := trafficEvidenceServer(t)
	dup := mergeToolFinding(t, s, f, "mistaken finding", "low", "")
	ctx := findingTaskContext(t, s, f.NodeID)

	out := workflowCall(t, ctx, s.toolDeleteFinding(), map[string]any{"finding_id": dup.FindingID, "reason": "registered by mistake, no evidence"}, false)
	if !strings.Contains(out, "permanently deleted") {
		t.Fatalf("unexpected delete result: %s", out)
	}
	if got, _ := s.m.pg.GetFinding(dup.FindingID); got != nil {
		t.Fatal("finding should be deleted")
	}
	if got, _ := s.m.pg.GetFinding(f.FindingID); got == nil {
		t.Fatal("other findings of the task must be untouched")
	}
	// An unknown id (for example an exploration node id) is a clear error, not a delete.
	if out := workflowCall(t, ctx, s.toolDeleteFinding(), map[string]any{"finding_id": 987654321, "reason": "no such finding id"}, true); !strings.Contains(out, "no finding with finding_id=987654321") {
		t.Fatalf("unknown id: %s", out)
	}
}
