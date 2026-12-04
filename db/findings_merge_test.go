package db

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
)

// mergeTestSnapshot builds a distinct evidence snapshot for tag.
func mergeTestSnapshot(tag string) PreparedTrafficEvidence {
	s := TrafficEvidenceSnapshot{
		SourceTrafficID: "tr-merge-" + tag,
		CapturedAt:      1700000000,
		URL:             "https://merge.example/" + tag,
		Method:          "GET",
		Status:          200,
		ContentType:     "text/html",
		ReqHash:         strings.Repeat("a", 63) + tag[:1],
		RespHash:        strings.Repeat("b", 63) + tag[:1],
		ReqLen:          1,
		RespLen:         2,
	}
	s.ID = TrafficSnapshotID(s)
	return PreparedTrafficEvidence{Ref: TrafficRef{TrafficID: s.SourceTrafficID, Role: "proof", Note: "note " + tag}, Snapshot: s}
}

type mergeTestEnv struct {
	d    *DB
	task *Task
}

func newMergeTestEnv(t *testing.T) *mergeTestEnv {
	t.Helper()
	d, err := Open(testDSN(t))
	if err != nil {
		SkipPGUnavailable(t, err)
	}
	t.Cleanup(func() { d.Close() })
	task, err := d.CreateTask("merge findings test", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.DeleteTask(task.ID) })
	// DeleteTask keeps standalone findings (with a NULL task) and these tests record
	// findings with no assets, stored as JSON null. Left behind, they break the
	// findings queries of a later run on the same database, so remove them first
	// (cleanups run last-in-first-out, so this runs before DeleteTask).
	t.Cleanup(func() { _, _ = d.Exec(`DELETE FROM findings WHERE task_id=$1`, task.ID) })
	return &mergeTestEnv{d: d, task: task}
}

// finding records a finding on the env's task, bound to the snapshots named by tags.
func (e *mergeTestEnv) finding(t *testing.T, task *Task, name, severity, evidence string, assets []int64, tags ...string) *RecordedFinding {
	t.Helper()
	var prepared []PreparedTrafficEvidence
	for _, tag := range tags {
		prepared = append(prepared, mergeTestSnapshot(tag))
	}
	var rec *RecordedFinding
	err := e.d.WithEvidenceTx(context.Background(), func(tx *sql.Tx) error {
		var err error
		rec, err = RecordFindingTx(context.Background(), tx, RecordFindingInput{
			TaskID: task.ID, ExplorationID: task.ExplorationID, Worker: "test", VulnClass: "XSS",
			Name: name, Severity: severity, Summary: name + " summary", Evidence: evidence, AssetIDs: assets,
		}, prepared)
		return err
	})
	if err != nil {
		t.Fatalf("record finding %q: %v", name, err)
	}
	return rec
}

// goal adds a goal node in the given state, proved by the given finding nodes.
func (e *mergeTestEnv) goal(t *testing.T, state string, provers ...int64) int64 {
	t.Helper()
	id, err := e.d.Exploration(e.task.ExplorationID).AddNode(KindGoal, map[string]any{"summary": "goal"}, 5, state, "test", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range provers {
		if _, err := e.d.Exec(`INSERT INTO exploration_edges(exploration_id,src_id,dst_id,rel) VALUES ($1,$2,$3,'proves')`, e.task.ExplorationID, p, id); err != nil {
			t.Fatal(err)
		}
	}
	return id
}

func (e *mergeTestEnv) count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := e.d.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestMergeFindingsFoldsDuplicatesIntoKeptFinding(t *testing.T) {
	e := newMergeTestEnv(t)
	const root = "merge-findings-test.example"
	defer e.d.Exec(`DELETE FROM assets WHERE root_domain=$1`, root) //nolint:errcheck
	a1 := seedTreeAsset(t, e.d, "root_domain", map[string]any{"domain": root, "root_domain": root})
	a2 := seedTreeAsset(t, e.d, "subdomain", map[string]any{"domain": "www." + root, "root_domain": root})
	keep := e.finding(t, e.task, "Reflected XSS /search", "high", "keep poc", []int64{a1}, "s1")
	dupB := e.finding(t, e.task, "XSS on search", "critical", "dup B poc", []int64{a1, a2}, "s1", "s2")
	dupC := e.finding(t, e.task, "search xss again", "low", "", nil)
	goal := e.goal(t, "met", dupB.NodeID)

	var versionBefore int64
	e.d.QueryRow(`SELECT evidence_version FROM findings WHERE id=$1`, keep.FindingID).Scan(&versionBefore)

	res, err := e.d.MergeFindings(context.Background(), keep.FindingID, []int64{dupB.FindingID, dupC.FindingID, keep.FindingID, dupB.FindingID}, "same defect")
	if err != nil {
		t.Fatalf("MergeFindings: %v", err)
	}
	if len(res.Merged) != 2 {
		t.Fatalf("merged = %+v, want the 2 distinct duplicates (the kept id and the repeat are ignored)", res.Merged)
	}
	if res.Severity != "critical" {
		t.Fatalf("severity = %q, want it raised to the highest of the group", res.Severity)
	}
	if res.BindingsMoved != 1 {
		t.Fatalf("bindings moved = %d, want 1 (s1 already bound to the kept finding, only s2 is new)", res.BindingsMoved)
	}
	if res.AssetsAdded != 1 || res.GoalProofMoved != 1 {
		t.Fatalf("assets added = %d, goal proofs moved = %d, want 1 and 1", res.AssetsAdded, res.GoalProofMoved)
	}

	for _, gone := range []*RecordedFinding{dupB, dupC} {
		if f, _ := e.d.GetFinding(gone.FindingID); f != nil {
			t.Fatalf("merged finding %d should be deleted", gone.FindingID)
		}
		if n := e.count(t, `SELECT count(*) FROM exploration_nodes WHERE id=$1`, gone.NodeID); n != 0 {
			t.Fatalf("merged finding's node %d should be deleted", gone.NodeID)
		}
	}

	kept, err := e.d.GetFinding(keep.FindingID)
	if err != nil || kept == nil {
		t.Fatalf("kept finding missing: %v", err)
	}
	if kept.Severity != "critical" {
		t.Fatalf("kept severity = %q, want critical", kept.Severity)
	}
	if len(kept.AssetIDs) != 2 || kept.AssetIDs[0] != a1 || kept.AssetIDs[1] != a2 {
		t.Fatalf("kept assets = %v, want [%d %d]", kept.AssetIDs, a1, a2)
	}
	for _, want := range []string{"keep poc", "Merged from duplicate finding #", "dup B poc", "[merge note] same defect"} {
		if !strings.Contains(kept.Evidence, want) {
			t.Fatalf("kept evidence missing %q:\n%s", want, kept.Evidence)
		}
	}
	ft, err := e.d.GetFindingTraffic(context.Background(), keep.FindingID)
	if err != nil {
		t.Fatal(err)
	}
	if len(ft.Bindings) != 2 {
		t.Fatalf("kept bindings = %d, want 2 without a duplicate of s1", len(ft.Bindings))
	}
	if ft.Version <= versionBefore {
		t.Fatalf("evidence version %d not bumped from %d, so the kept finding's report would not be marked out of date", ft.Version, versionBefore)
	}

	// The exploration node agents read follows the row.
	var sev, poc string
	if err := e.d.QueryRow(`SELECT payload->>'severity', payload->'evidence'->>'poc' FROM exploration_nodes WHERE id=$1`, keep.NodeID).Scan(&sev, &poc); err != nil {
		t.Fatal(err)
	}
	if sev != "critical" || !strings.Contains(poc, "dup B poc") {
		t.Fatalf("node payload not synced: severity=%q poc=%q", sev, poc)
	}
	// The goal the duplicate proved is now proved by the kept finding.
	if n := e.count(t, `SELECT count(*) FROM exploration_edges WHERE src_id=$1 AND dst_id=$2 AND rel='proves'`, keep.NodeID, goal); n != 1 {
		t.Fatalf("goal proof edge from the kept finding = %d, want 1", n)
	}
}

func TestMergeFindingsRefusesUnsafeRequests(t *testing.T) {
	e := newMergeTestEnv(t)
	other, err := e.d.CreateTask("merge findings other task", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer e.d.DeleteTask(other.ID)
	defer func() { _, _ = e.d.Exec(`DELETE FROM findings WHERE task_id=$1`, other.ID) }()

	keep := e.finding(t, e.task, "keep", "high", "", nil)
	same := e.finding(t, e.task, "same task", "high", "", nil)
	foreign := e.finding(t, other, "other task", "high", "", nil)
	flagged := e.finding(t, e.task, "flagged", "high", "", nil)
	if _, err := e.d.SetFindingStatus(flagged.FindingID, FindingFalsePositive); err != nil {
		t.Fatal(err)
	}
	busy := e.finding(t, e.task, "busy", "high", "", nil)
	if _, _, _, err := e.d.CreateFindingRetest(context.Background(), busy.FindingID, ""); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		keep int64
		dups []int64
		want string
	}{
		{"no duplicates", keep.FindingID, nil, "at least one"},
		{"only the kept id", keep.FindingID, []int64{keep.FindingID}, "at least one"},
		{"unknown duplicate", keep.FindingID, []int64{999999999}, "no finding with finding_id=999999999"},
		{"unknown keep", 999999999, []int64{same.FindingID}, "no finding with finding_id=999999999"},
		{"other task", keep.FindingID, []int64{foreign.FindingID}, "different task"},
		{"keep is a false positive", flagged.FindingID, []int64{same.FindingID}, "cannot be the finding that is kept"},
		{"retest running", keep.FindingID, []int64{busy.FindingID}, "retest in progress"},
		{"no keep id", 0, []int64{same.FindingID}, "keep_finding_id is required"},
	}
	for _, c := range cases {
		_, err := e.d.MergeFindings(context.Background(), c.keep, c.dups, "")
		if err == nil {
			t.Fatalf("%s: merge succeeded, want a refusal", c.name)
		}
		if !errors.Is(err, ErrFindingMergeInvalid) {
			t.Fatalf("%s: err = %v, want ErrFindingMergeInvalid", c.name, err)
		}
		if !strings.Contains(err.Error(), c.want) {
			t.Fatalf("%s: err = %q, want it to mention %q", c.name, err, c.want)
		}
	}
	// Every refusal rolled back: nothing was deleted.
	for _, f := range []*RecordedFinding{keep, same, foreign, flagged, busy} {
		if got, _ := e.d.GetFinding(f.FindingID); got == nil {
			t.Fatalf("finding %d was deleted by a refused merge", f.FindingID)
		}
	}
}

func TestMergeFindingsMovesFinishedRetests(t *testing.T) {
	e := newMergeTestEnv(t)
	keep := e.finding(t, e.task, "keep", "high", "", nil)
	dup := e.finding(t, e.task, "dup", "high", "", nil)
	r, _, _, err := e.d.CreateFindingRetest(context.Background(), dup.FindingID, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.d.FinishFindingRetest(r.ID, "completed", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := e.d.MergeFindings(context.Background(), keep.FindingID, []int64{dup.FindingID}, ""); err != nil {
		t.Fatalf("MergeFindings: %v", err)
	}
	if n := e.count(t, `SELECT count(*) FROM finding_retests WHERE finding_id=$1`, keep.FindingID); n != 1 {
		t.Fatalf("kept finding retests = %d, want the finished retest moved over", n)
	}
}

func TestRemoveFindingReopensGoalsItAloneProved(t *testing.T) {
	e := newMergeTestEnv(t)
	target := e.finding(t, e.task, "target", "high", "", nil)
	other := e.finding(t, e.task, "other", "high", "", nil)
	soleGoal := e.goal(t, "met", target.NodeID)
	sharedGoal := e.goal(t, "met", target.NodeID, other.NodeID)

	removed, err := e.d.RemoveFinding(context.Background(), target.FindingID)
	if err != nil {
		t.Fatalf("RemoveFinding: %v", err)
	}
	if removed.ID != target.FindingID || removed.Name != "target" {
		t.Fatalf("removed = %+v", removed)
	}
	if f, _ := e.d.GetFinding(target.FindingID); f != nil {
		t.Fatal("finding row should be gone")
	}
	if n := e.count(t, `SELECT count(*) FROM exploration_nodes WHERE id=$1`, target.NodeID); n != 0 {
		t.Fatal("finding node should be gone")
	}
	var soleState, sharedState string
	e.d.QueryRow(`SELECT state FROM exploration_nodes WHERE id=$1`, soleGoal).Scan(&soleState)
	e.d.QueryRow(`SELECT state FROM exploration_nodes WHERE id=$1`, sharedGoal).Scan(&sharedState)
	if soleState != "open" {
		t.Fatalf("a goal only the removed finding proved is %q, want open (not met by missing evidence)", soleState)
	}
	if sharedState != "met" {
		t.Fatalf("a goal another finding also proves is %q, want it to stay met", sharedState)
	}

	if _, err := e.d.RemoveFinding(context.Background(), target.FindingID); !errors.Is(err, ErrFindingMergeInvalid) {
		t.Fatalf("removing it again: err = %v, want a refusal", err)
	}
}

func TestRemoveFindingRefusesActiveRetest(t *testing.T) {
	e := newMergeTestEnv(t)
	f := e.finding(t, e.task, "busy", "high", "", nil)
	if _, _, _, err := e.d.CreateFindingRetest(context.Background(), f.FindingID, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := e.d.RemoveFinding(context.Background(), f.FindingID); !errors.Is(err, ErrFindingMergeInvalid) {
		t.Fatalf("err = %v, want a refusal while a retest is in progress", err)
	}
	if got, _ := e.d.GetFinding(f.FindingID); got == nil {
		t.Fatal("finding must survive a refused removal")
	}
}
