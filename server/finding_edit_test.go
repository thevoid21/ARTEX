package server

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestEditFindingToolIsRegisteredForPlanningAgents(t *testing.T) {
	skipWithoutDSN(t)
	s := &Server{}
	found := false
	for _, tool := range s.orchestrationTools() {
		if tool.Name() == "edit_finding" {
			found = true
		}
		if tool.Name() == "update_finding" {
			t.Fatal("the tool was renamed to edit_finding; update_finding must not be offered any more")
		}
	}
	if !found {
		t.Fatal("edit_finding is not in the orchestration tool list, so it would never be seeded or offered to an agent")
	}
}

func payloadOf(t *testing.T, s *Server, nodeID int64, path ...string) string {
	t.Helper()
	var v *string
	if err := s.m.pg.QueryRow(`SELECT payload #>> $2::text[] FROM exploration_nodes WHERE id=$1`, nodeID, "{"+strings.Join(path, ",")+"}").Scan(&v); err != nil {
		t.Fatal(err)
	}
	if v == nil {
		return ""
	}
	return *v
}

func TestEditFindingToolEditsFieldsAndStatusWithTheReasonAsNote(t *testing.T) {
	s, f, _ := trafficEvidenceServer(t)
	// A dismissed finding writes a lesson; lessons are global, so remove it afterwards.
	t.Cleanup(func() {
		_, _ = s.m.pg.Exec(`DELETE FROM rsi_lessons WHERE id IN (SELECT lesson_id FROM rsi_lesson_evidence WHERE source_kind='finding' AND source_id=$1)`, f.FindingID)
	})
	ctx := findingTaskContext(t, s, f.NodeID)

	out := workflowCall(t, ctx, s.toolEditFinding(), map[string]any{
		"finding_id": f.FindingID, "severity": "critical", "name": "Reflected value is HTML-encoded",
		"status": "false_positive", "reason": "the payload is HTML-encoded in the response; no script executes",
	}, false)
	var res struct {
		Changed []struct{ Field, From, To string } `json:"changed_fields"`
		Status  *struct{ From, To string }         `json:"status"`
		NodeID  int64                              `json:"finding_node_id"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("result is not JSON: %v: %s", err, out)
	}
	if res.Status == nil || res.Status.To != "false_positive" || len(res.Changed) != 2 || res.NodeID != f.NodeID {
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

	again := workflowCall(t, ctx, s.toolEditFinding(), map[string]any{"finding_id": f.FindingID, "severity": "critical", "reason": "confirming the severity stays critical"}, false)
	if !strings.Contains(again, "Nothing changed") || !strings.Contains(again, "Do not call edit_finding again") {
		t.Fatalf("a no-op edit should say so and tell the agent to stop: %s", again)
	}
}

// The agent that asked for this passed the node id (what report_finding and update_finding_report use)
// and was refused, and passed evidence and poc, which were silently ignored.
func TestEditFindingToolAcceptsTheNodeIDAndHintsAtItWhenMixedUp(t *testing.T) {
	s, f, _ := trafficEvidenceServer(t)
	ctx := findingTaskContext(t, s, f.NodeID)

	out := workflowCall(t, ctx, s.toolEditFinding(), map[string]any{"finding_node_id": f.NodeID, "summary": "Edited through the node id", "reason": "addressing the finding by its node id"}, false)
	if !strings.Contains(out, fmt.Sprintf(`"finding_id":%d`, f.FindingID)) {
		t.Fatalf("a node id should resolve to the finding: %s", out)
	}
	if row, _ := s.m.pg.GetFinding(f.FindingID); row.Summary != "Edited through the node id" {
		t.Fatalf("summary = %q", row.Summary)
	}
	// Passing the node id as finding_id gets a hint that names the right argument.
	hint := workflowCall(t, ctx, s.toolEditFinding(), map[string]any{"finding_id": f.NodeID, "summary": "x", "reason": "mixed up the two ids"}, true)
	if f.NodeID != f.FindingID && !strings.Contains(hint, "is a node id") {
		t.Fatalf("a node id passed as finding_id should be explained: %s", hint)
	}
	// Both ids that disagree are refused rather than guessed.
	if f.NodeID != f.FindingID {
		both := workflowCall(t, ctx, s.toolEditFinding(), map[string]any{"finding_id": f.FindingID + 100000, "finding_node_id": f.NodeID, "summary": "y", "reason": "ids that disagree"}, true)
		if !strings.Contains(both, "point at different findings") {
			t.Fatalf("disagreeing ids: %s", both)
		}
	}
	if out := workflowCall(t, ctx, s.toolEditFinding(), map[string]any{"summary": "z", "reason": "no id given at all"}, true); !strings.Contains(out, "is required") {
		t.Fatalf("no id: %s", out)
	}
}

func TestEditFindingToolRejectsUnknownArgumentsInsteadOfIgnoringThem(t *testing.T) {
	s, f, _ := trafficEvidenceServer(t)
	ctx := findingTaskContext(t, s, f.NodeID)
	out := workflowCall(t, ctx, s.toolEditFinding(), map[string]any{"finding_id": f.FindingID, "report": "a long report body", "reason": "trying to pass a report"}, true)
	if !strings.Contains(out, "unknown argument(s) report") || !strings.Contains(out, "update_finding_report") {
		t.Fatalf("an unknown argument must be refused by name with a pointer to the right tool: %s", out)
	}
}

func TestEditFindingToolReplacesEvidenceAndMarksTheReportOutOfDate(t *testing.T) {
	s, f, _ := trafficEvidenceServer(t)
	ctx := findingTaskContext(t, s, f.NodeID)
	before, _ := s.m.pg.GetFinding(f.FindingID)

	const poc = "curl -s https://prod.example/pay?amt=0  ->  HTTP/1.1 200, tag54=0, order total 0.00 USD"
	// poc is accepted as another name for evidence.
	out := workflowCall(t, ctx, s.toolEditFinding(), map[string]any{"finding_id": f.FindingID, "poc": poc, "reason": "re-tested against the production link"}, false)
	if strings.Contains(out, "tag54") {
		t.Fatalf("the evidence text must not be echoed back in the reply: %s", out)
	}
	if !strings.Contains(out, `"field":"evidence"`) {
		t.Fatalf("the reply should list evidence as changed: %s", out)
	}
	after, _ := s.m.pg.GetFinding(f.FindingID)
	if after.Evidence != poc {
		t.Fatalf("evidence = %q", after.Evidence)
	}
	if after.EvidenceVersion != before.EvidenceVersion+1 {
		t.Fatalf("evidence_version %d -> %d, want one more: the report is now out of date", before.EvidenceVersion, after.EvidenceVersion)
	}
	if got := payloadOf(t, s, f.NodeID, "evidence", "poc"); got != poc {
		t.Fatalf("node payload evidence.poc = %q: agents read the node", got)
	}
	// evidence and poc with different text are ambiguous and refused.
	if out := workflowCall(t, ctx, s.toolEditFinding(), map[string]any{"finding_id": f.FindingID, "evidence": "one", "poc": "two", "reason": "two different texts"}, true); !strings.Contains(out, "not both") {
		t.Fatalf("evidence and poc that differ: %s", out)
	}
}

func TestEditFindingToolRefusesBadInput(t *testing.T) {
	s, f, _ := trafficEvidenceServer(t)
	ctx := findingTaskContext(t, s, f.NodeID)
	call := func(ctx context.Context, in map[string]any) string {
		return workflowCall(t, ctx, s.toolEditFinding(), in, true)
	}
	if out := call(ctx, map[string]any{"finding_id": f.FindingID, "reason": "no field to change here"}); !strings.Contains(out, "nothing to edit") {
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
	if out := call(ctx, map[string]any{"finding_id": f.FindingID, "evidence": "  ", "reason": "blank the evidence out"}); !strings.Contains(out, "evidence cannot be empty") {
		t.Fatalf("empty evidence: %s", out)
	}
	// A manual chat has no task and must not rewrite a task's findings.
	if out := call(context.Background(), map[string]any{"finding_id": f.FindingID, "severity": "low", "reason": "lowering from a manual chat"}); !strings.Contains(out, "requires a task context") {
		t.Fatalf("no task context: %s", out)
	}
	if row, _ := s.m.pg.GetFinding(f.FindingID); row == nil || row.Status == "fixed" {
		t.Fatalf("a refused call changed the finding: %+v", row)
	}
}

// The tool was first called update_finding. Startup removes that row but keeps any change made to
// its bindings on the Tools page.
func TestRetireRenamedEditFindingToolCarriesBindingsAndRemovesTheOldRow(t *testing.T) {
	s, _, _ := trafficEvidenceServer(t)
	pg := s.m.pg
	t.Cleanup(func() { _, _ = pg.Exec(`DELETE FROM tools WHERE key IN ('update_finding')`) })
	if _, err := pg.Exec(`INSERT INTO tools(key, system, description, schema, agents, enabled) VALUES ('update_finding', true, 'old', '{}', '["mainagent","reporter"]', true) ON CONFLICT (key) DO UPDATE SET agents='["mainagent","reporter"]', enabled=true`); err != nil {
		t.Fatal(err)
	}
	var before string
	if err := pg.QueryRow(`SELECT agents::text FROM tools WHERE key='edit_finding'`).Scan(&before); err != nil {
		// edit_finding is seeded when the server seeds the orchestration tools.
		s.seedOrchestrationTools()
	}
	s.seedOrchestrationTools()
	var agents string
	if err := pg.QueryRow(`SELECT agents::text FROM tools WHERE key='edit_finding'`).Scan(&agents); err != nil {
		t.Fatalf("edit_finding row: %v", err)
	}
	if !strings.Contains(agents, "reporter") || !strings.Contains(agents, "mainagent") {
		t.Fatalf("edit_finding agents = %s, want the old row's bindings carried over", agents)
	}
	var n int
	_ = pg.QueryRow(`SELECT count(*) FROM tools WHERE key='update_finding'`).Scan(&n)
	if n != 0 {
		t.Fatal("the old update_finding row should be removed")
	}
	// Restore the default bindings so other tests see the shipped defaults.
	_, _ = pg.Exec(`UPDATE tools SET agents=$1::jsonb WHERE key='edit_finding'`, findingCleanupDefaultAgents)
}
