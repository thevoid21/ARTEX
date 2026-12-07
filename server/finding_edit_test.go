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

func TestEditFindingToolEditsFieldsAndLeavesTheStatusAlone(t *testing.T) {
	s, f, _ := trafficEvidenceServer(t)
	ctx := findingTaskContext(t, s, f.NodeID)
	before, _ := s.m.pg.GetFinding(f.FindingID)

	out := workflowCall(t, ctx, s.toolEditFinding(), map[string]any{
		"finding_id": f.FindingID, "severity": "critical", "name": "Reflected value is HTML-encoded",
		"reason": "the payload is HTML-encoded in the response; severity should reflect that it is worse elsewhere",
	}, false)
	var res struct {
		Changed []struct{ Field, From, To string } `json:"changed_fields"`
		Status  any                                `json:"status"`
		NodeID  int64                              `json:"finding_node_id"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("result is not JSON: %v: %s", err, out)
	}
	if len(res.Changed) != 2 || res.NodeID != f.NodeID || res.Status != nil {
		t.Fatalf("unexpected result: %s", out)
	}
	row, _ := s.m.pg.GetFinding(f.FindingID)
	if row.Severity != "critical" || row.Name != "Reflected value is HTML-encoded" {
		t.Fatalf("finding row = %+v", row)
	}
	if row.Status != before.Status || row.StatusNote != before.StatusNote {
		t.Fatalf("edit_finding changed the status or its note: %q/%q -> %q/%q", before.Status, before.StatusNote, row.Status, row.StatusNote)
	}
	if got := payloadOf(t, s, f.NodeID, "severity"); got != "critical" {
		t.Fatalf("node payload severity = %q", got)
	}

	again := workflowCall(t, ctx, s.toolEditFinding(), map[string]any{"finding_id": f.FindingID, "severity": "critical", "reason": "confirming the severity stays critical"}, false)
	if !strings.Contains(again, "Nothing changed") || !strings.Contains(again, "Do not call edit_finding again") {
		t.Fatalf("a no-op edit should say so and tell the agent to stop: %s", again)
	}
}

// The triage status is a person's decision. Whatever value an agent passes, it is refused with an
// explanation and nothing else in the same call is applied.
func TestEditFindingToolRefusesToChangeTheStatus(t *testing.T) {
	s, f, _ := trafficEvidenceServer(t)
	ctx := findingTaskContext(t, s, f.NodeID)
	before, _ := s.m.pg.GetFinding(f.FindingID)
	for _, status := range []string{"false_positive", "duplicate", "confirmed", "pending", "fixed"} {
		out := workflowCall(t, ctx, s.toolEditFinding(), map[string]any{
			"finding_id": f.FindingID, "status": status, "severity": "low", "reason": "evidence shows this is not exploitable",
		}, true)
		if !strings.Contains(out, "decided by a person") || !strings.Contains(out, "merge_findings") {
			t.Fatalf("status %q: want the explanation that a person decides: %s", status, out)
		}
	}
	after, _ := s.m.pg.GetFinding(f.FindingID)
	if after.Status != before.Status || after.Severity != before.Severity {
		t.Fatalf("a refused call changed the finding: status %q -> %q, severity %q -> %q", before.Status, after.Status, before.Severity, after.Severity)
	}
	// The tool does not list status among the things it can change.
	if desc := s.toolEditFinding().Description(); !strings.Contains(desc, "CANNOT change a finding's triage status") {
		t.Fatalf("the description should say the status cannot be changed: %s", desc)
	}
	if schema, _ := json.Marshal(s.toolEditFinding().InputSchema()); strings.Contains(string(schema), `"status"`) {
		t.Fatalf("the input schema must not offer a status field: %s", schema)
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
	out := workflowCall(t, ctx, s.toolEditFinding(), map[string]any{"finding_id": f.FindingID, "report_state": "submitted", "reason": "trying a field that does not exist"}, true)
	if !strings.Contains(out, "unknown argument(s) report_state") || !strings.Contains(out, "edit_finding accepts only") {
		t.Fatalf("an unknown argument must be refused by name, listing what is accepted: %s", out)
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
	if row, _ := s.m.pg.GetFinding(f.FindingID); row == nil || row.Severity == "urgent" {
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

func reportVersions(t *testing.T, s *Server, id int64) (ev, rev int64) {
	t.Helper()
	if err := s.m.pg.QueryRow(`SELECT evidence_version, report_evidence_version FROM findings WHERE id=$1`, id).Scan(&ev, &rev); err != nil {
		t.Fatal(err)
	}
	return
}

// The agent that asked for this could edit the record but not the long report, so a stale report
// stayed. edit_finding now writes it, with the same guard and verification as update_finding_report.
func TestEditFindingToolWritesTheDetailedReport(t *testing.T) {
	s, f, _ := trafficEvidenceServer(t)
	ctx := findingTaskContext(t, s, f.NodeID)
	// Give the finding an evidence version above zero, as one with bound traffic has (at zero there is
	// nothing a report could be behind, so it is always current).
	workflowCall(t, ctx, s.toolEditFinding(), map[string]any{"finding_id": f.FindingID, "evidence": "initial proof text", "reason": "recording the first proof text"}, false)
	ev, _ := reportVersions(t, s, f.FindingID)
	if ev == 0 {
		t.Fatal("the evidence edit should have bumped evidence_version")
	}
	const body = "# Overview\nProduction-first rewrite.\n\n## Reproduction\n1. send the request"

	// With the current evidence_version the report is recorded as current.
	out := workflowCall(t, ctx, s.toolEditFinding(), map[string]any{
		"finding_id": f.FindingID, "report": body, "evidence_version": ev, "poe_level": 0, "reason": "rewriting the report to the production-first version",
	}, false)
	var res struct {
		Report *struct {
			Characters int
			Current    bool
		} `json:"report"`
		Verification *struct{ Status string } `json:"verification"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil || res.Report == nil || !res.Report.Current || res.Verification == nil || res.Verification.Status == "" {
		t.Fatalf("report write result: %v: %s", err, out)
	}
	row, _ := s.m.pg.GetFinding(f.FindingID)
	if row.Report != body {
		t.Fatalf("report = %q", row.Report)
	}
	if ev2, rev := reportVersions(t, s, f.FindingID); rev != ev2 {
		t.Fatalf("report_evidence_version %d != evidence_version %d: the report should be current", rev, ev2)
	}

	// A stale evidence_version is refused and the report is left as it was.
	stale := workflowCall(t, ctx, s.toolEditFinding(), map[string]any{
		"finding_id": f.FindingID, "report": "overwriting with stale data", "evidence_version": ev + 50, "reason": "using an old evidence version",
	}, true)
	if !strings.Contains(stale, "evidence_version is stale") {
		t.Fatalf("a stale evidence_version must be refused: %s", stale)
	}
	if row, _ := s.m.pg.GetFinding(f.FindingID); row.Report != body {
		t.Fatalf("a refused report write changed the report: %q", row.Report)
	}

	// No evidence_version: saved, but marked out of date, and the reply says how to fix that.
	noVer := workflowCall(t, ctx, s.toolEditFinding(), map[string]any{"finding_id": f.FindingID, "report": body + "\nmore", "reason": "adding a line without the version"}, false)
	if !strings.Contains(noVer, "marked out of date") || !strings.Contains(noVer, "evidence_version") {
		t.Fatalf("a report without evidence_version should be flagged: %s", noVer)
	}
	if ev3, rev := reportVersions(t, s, f.FindingID); rev == ev3 {
		t.Fatalf("a report written without a version must not be recorded as current (%d == %d)", rev, ev3)
	}
}

func TestEditFindingToolReportWrittenWithNewEvidenceIsCurrent(t *testing.T) {
	s, f, _ := trafficEvidenceServer(t)
	ctx := findingTaskContext(t, s, f.NodeID)
	workflowCall(t, ctx, s.toolEditFinding(), map[string]any{
		"finding_id": f.FindingID, "evidence": "curl https://prod.example/x -> 200 open amount", "report": "# Overview\nwritten with the new proof",
		"reason": "re-tested on production and rewrote the report with it",
	}, false)
	ev, rev := reportVersions(t, s, f.FindingID)
	if ev == 0 || rev != ev {
		t.Fatalf("evidence_version %d, report_evidence_version %d: a report written with its new evidence should be current", ev, rev)
	}
	row, _ := s.m.pg.GetFinding(f.FindingID)
	if !strings.Contains(row.Report, "new proof") || !strings.Contains(row.Evidence, "open amount") {
		t.Fatalf("report/evidence not saved: %+v", row)
	}
}

func TestEditFindingToolReportOptionsNeedAReport(t *testing.T) {
	s, f, _ := trafficEvidenceServer(t)
	ctx := findingTaskContext(t, s, f.NodeID)
	for _, extra := range []map[string]any{{"poe_level": 3}, {"evidence_version": 1}, {"evidence_quotes": []string{"a line"}}} {
		in := map[string]any{"finding_id": f.FindingID, "summary": "a new summary", "reason": "passing report options alone"}
		for k, v := range extra {
			in[k] = v
		}
		if out := workflowCall(t, ctx, s.toolEditFinding(), in, true); !strings.Contains(out, "only apply together with report") {
			t.Fatalf("%v without a report: %s", extra, out)
		}
	}
	if out := workflowCall(t, ctx, s.toolEditFinding(), map[string]any{"finding_id": f.FindingID, "report": "x", "poe_level": 9, "reason": "poe level out of range"}, true); !strings.Contains(out, "invalid poe_level") {
		t.Fatalf("poe_level out of range: %s", out)
	}
	if out := workflowCall(t, ctx, s.toolEditFinding(), map[string]any{"finding_id": f.FindingID, "report": "  ", "reason": "blank the report out"}, true); !strings.Contains(out, "report cannot be empty") {
		t.Fatalf("blank report: %s", out)
	}
}

func TestEditFindingToolEditsTheOptionalNotes(t *testing.T) {
	s, f, _ := trafficEvidenceServer(t)
	ctx := findingTaskContext(t, s, f.NodeID)
	workflowCall(t, ctx, s.toolEditFinding(), map[string]any{
		"finding_id": f.FindingID, "counterevidence": "WAF blocked the encoded variants", "confidence_rationale": "the response differs only with the payload",
		"reason": "recording what was tried and why it holds",
	}, false)
	row, _ := s.m.pg.GetFinding(f.FindingID)
	if row.Counterevidence != "WAF blocked the encoded variants" || row.ConfidenceRationale != "the response differs only with the payload" {
		t.Fatalf("notes = %q / %q", row.Counterevidence, row.ConfidenceRationale)
	}
	// An empty string clears a note.
	workflowCall(t, ctx, s.toolEditFinding(), map[string]any{"finding_id": f.FindingID, "counterevidence": "", "reason": "the note was wrong, clearing it"}, false)
	if row, _ := s.m.pg.GetFinding(f.FindingID); row.Counterevidence != "" || row.ConfidenceRationale == "" {
		t.Fatalf("notes after clearing one = %q / %q", row.Counterevidence, row.ConfidenceRationale)
	}
}

func TestEditFindingToolRefusesUnknownAssets(t *testing.T) {
	s, f, _ := trafficEvidenceServer(t)
	ctx := findingTaskContext(t, s, f.NodeID)
	if out := workflowCall(t, ctx, s.toolEditFinding(), map[string]any{"finding_id": f.FindingID, "asset_ids": []int64{987654321}, "reason": "pointing at an asset that does not exist"}, true); !strings.Contains(out, "unknown asset id(s) 987654321") {
		t.Fatalf("unknown asset: %s", out)
	}
	if out := workflowCall(t, ctx, s.toolEditFinding(), map[string]any{"finding_id": f.FindingID, "asset_ids": []any{"nope"}, "reason": "passing something that is not an id"}, true); !strings.Contains(out, "asset_ids must be a list") {
		t.Fatalf("non-id asset: %s", out)
	}
}

// A stored definition from an older build is brought up to the code's on the next start, without
// touching which agents the tool is bound to.
func TestStartupRefreshesTheStoredEditFindingDefinition(t *testing.T) {
	s, _, _ := trafficEvidenceServer(t)
	pg := s.m.pg
	t.Cleanup(func() {
		_, _ = pg.Exec(`UPDATE tools SET agents=$1::jsonb WHERE key='edit_finding'`, findingCleanupDefaultAgents)
	})
	s.seedOrchestrationTools() // make sure the row exists
	if _, err := pg.Exec(`UPDATE tools SET description='stale', schema='{"type":"object","properties":{"evidence":{"type":"string"}}}'::jsonb, agents='["reporter"]'::jsonb, enabled=false WHERE key='edit_finding'`); err != nil {
		t.Fatal(err)
	}
	s.seedOrchestrationTools()
	var desc, fields, agents string
	var enabled bool
	if err := pg.QueryRow(`SELECT description, (SELECT string_agg(k, ',' ORDER BY k) FROM jsonb_object_keys(schema->'properties') k), agents::text, enabled FROM tools WHERE key='edit_finding'`).Scan(&desc, &fields, &agents, &enabled); err != nil {
		t.Fatal(err)
	}
	if desc == "stale" || !strings.Contains(desc, "CANNOT change a finding's triage status") {
		t.Fatalf("the stored description was not refreshed: %.80s", desc)
	}
	for _, want := range []string{"report", "asset_ids", "counterevidence", "evidence_version", "poe_level"} {
		if !strings.Contains(fields, want) {
			t.Fatalf("stored parameters %q lack %s: the model would never see it", fields, want)
		}
	}
	if strings.Contains(fields, "status") {
		t.Fatalf("stored parameters %q must not offer status", fields)
	}
	if agents != `["reporter"]` || enabled {
		t.Fatalf("bindings or enabled flag changed by the refresh: %s enabled=%v", agents, enabled)
	}
}
