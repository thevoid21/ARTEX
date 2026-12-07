package server

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestUpdateFindingToolIsRegisteredForPlanningAgents(t *testing.T) {
	skipWithoutDSN(t)
	s := &Server{}
	found := false
	for _, tool := range s.orchestrationTools() {
		if tool.Name() == "update_finding" {
			found = true
		}
	}
	if !found {
		t.Fatal("update_finding is not in the orchestration tool list, so it would never be seeded or offered to an agent")
	}
}

func payloadOf(t *testing.T, s *Server, nodeID int64, key string) string {
	t.Helper()
	var v *string
	if err := s.m.pg.QueryRow(`SELECT payload->>$2 FROM exploration_nodes WHERE id=$1`, nodeID, key).Scan(&v); err != nil {
		t.Fatal(err)
	}
	if v == nil {
		return ""
	}
	return *v
}

func TestUpdateFindingToolEditsFieldsAndStatusWithTheReasonAsNote(t *testing.T) {
	s, f, _ := trafficEvidenceServer(t)
	// A dismissed finding writes a lesson; lessons are global, so remove it afterwards.
	t.Cleanup(func() {
		_, _ = s.m.pg.Exec(`DELETE FROM rsi_lessons WHERE id IN (SELECT lesson_id FROM rsi_lesson_evidence WHERE source_kind='finding' AND source_id=$1)`, f.FindingID)
	})
	ctx := findingTaskContext(t, s, f.NodeID)

	out := workflowCall(t, ctx, s.toolUpdateFinding(), map[string]any{
		"finding_id": f.FindingID, "severity": "critical", "name": "Reflected value is HTML-encoded",
		"status": "false_positive", "reason": "the payload is HTML-encoded in the response; no script executes",
	}, false)
	var res struct {
		Changed []struct{ Field, From, To string } `json:"changed_fields"`
		Status  *struct{ From, To string }         `json:"status"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("result is not JSON: %v: %s", err, out)
	}
	if res.Status == nil || res.Status.To != "false_positive" || len(res.Changed) != 2 {
		t.Fatalf("unexpected result: %s", out)
	}
	row, _ := s.m.pg.GetFinding(f.FindingID)
	if row.Severity != "critical" || row.Name != "Reflected value is HTML-encoded" || row.Status != "false_positive" {
		t.Fatalf("finding row = %+v", row)
	}
	const why = "the payload is HTML-encoded in the response; no script executes"
	if row.StatusNote != why {
		t.Fatalf("status note = %q, want the reason", row.StatusNote)
	}
	if got := payloadOf(t, s, f.NodeID, "status_note"); got != why {
		t.Fatalf("node payload status_note = %q: agents read the node", got)
	}
	if got := payloadOf(t, s, f.NodeID, "severity"); got != "critical" {
		t.Fatalf("node payload severity = %q", got)
	}

	// Same values again: nothing changes, and it says so.
	again := workflowCall(t, ctx, s.toolUpdateFinding(), map[string]any{"finding_id": f.FindingID, "severity": "critical", "reason": "confirming the severity stays critical"}, false)
	if !strings.Contains(again, "Nothing changed") {
		t.Fatalf("a no-op update should say so: %s", again)
	}
}

func TestUpdateFindingToolRefusesBadInput(t *testing.T) {
	s, f, _ := trafficEvidenceServer(t)
	ctx := findingTaskContext(t, s, f.NodeID)
	call := func(ctx context.Context, in map[string]any) string {
		return workflowCall(t, ctx, s.toolUpdateFinding(), in, true)
	}
	if out := call(ctx, map[string]any{"finding_id": f.FindingID, "reason": "no field to change here"}); !strings.Contains(out, "nothing to update") {
		t.Fatalf("no fields: %s", out)
	}
	if out := call(ctx, map[string]any{"finding_id": f.FindingID, "severity": "low", "reason": "  "}); !strings.Contains(out, "reason is required") {
		t.Fatalf("no reason: %s", out)
	}
	if out := call(ctx, map[string]any{"finding_id": f.FindingID, "status": "fixed", "reason": "a retest passed earlier"}); !strings.Contains(out, "status must be one of") {
		t.Fatalf("an agent must not set fixed: %s", out)
	}
	if out := call(ctx, map[string]any{"finding_id": f.FindingID, "severity": "urgent", "reason": "this is very important"}); !strings.Contains(out, "severity must be") {
		t.Fatalf("bad severity: %s", out)
	}
	if out := call(ctx, map[string]any{"finding_id": f.FindingID, "name": "  ", "reason": "blank the name out"}); !strings.Contains(out, "name cannot be empty") {
		t.Fatalf("empty name: %s", out)
	}
	// A manual chat has no task and must not rewrite a task's findings.
	if out := call(context.Background(), map[string]any{"finding_id": f.FindingID, "severity": "low", "reason": "lowering from a manual chat"}); !strings.Contains(out, "requires a task context") {
		t.Fatalf("no task context: %s", out)
	}
	if row, _ := s.m.pg.GetFinding(f.FindingID); row == nil || row.Status == "fixed" {
		t.Fatalf("a refused call changed the finding: %+v", row)
	}
}
