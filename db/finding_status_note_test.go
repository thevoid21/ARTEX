package db

import (
	"context"
	"strings"
	"testing"
)

// payloadNote reads status_note off the finding's exploration node, the copy agents read.
func (e *mergeTestEnv) payloadNote(t *testing.T, nodeID int64) (note string, present bool) {
	t.Helper()
	var raw *string
	if err := e.d.QueryRow(`SELECT payload->>'status_note' FROM exploration_nodes WHERE id=$1`, nodeID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if raw == nil {
		return "", false
	}
	return *raw, true
}

func (e *mergeTestEnv) rowNote(t *testing.T, findingID int64) string {
	t.Helper()
	var note string
	if err := e.d.QueryRow(`SELECT status_note FROM findings WHERE id=$1`, findingID).Scan(&note); err != nil {
		t.Fatal(err)
	}
	return note
}

func strp(s string) *string { return &s }

// cleanupLessons removes the lessons the env's findings produced. Lessons are
// global and outlive their task, and other tests read the top few of them, so a
// test that sets negative statuses must not leave its lessons behind. Registered
// after newMergeTestEnv, so it runs before the task (and its findings) is deleted.
func (e *mergeTestEnv) cleanupLessons(t *testing.T) {
	t.Helper()
	taskID := e.task.ID
	t.Cleanup(func() {
		_, _ = e.d.Exec(`DELETE FROM rsi_lessons WHERE id IN (
			SELECT ev.lesson_id FROM rsi_lesson_evidence ev
			WHERE ev.source_kind='finding'
			  AND ev.source_id IN (SELECT id FROM findings WHERE task_id=$1))`, taskID)
	})
}

func TestFindingStatusNote_DuplicateReasonReachesRowNodeAndLesson(t *testing.T) {
	e := newMergeTestEnv(t)
	e.cleanupLessons(t)
	ctx := context.Background()
	f := e.finding(t, e.task, "Reflected XSS on /search", "high", "ev", nil, "n1")

	from, found, _, err := e.d.SetFindingStatusWithNoteNotify(ctx, f.FindingID, FindingDuplicate, strp("  same root cause as finding #12 (shared search template)  "))
	if err != nil || !found || from != FindingPending {
		t.Fatalf("set duplicate: from=%q found=%v err=%v", from, found, err)
	}
	const want = "same root cause as finding #12 (shared search template)"
	if got := e.rowNote(t, f.FindingID); got != want {
		t.Fatalf("row note = %q, want %q (trimmed)", got, want)
	}
	if got, ok := e.payloadNote(t, f.NodeID); !ok || got != want {
		t.Fatalf("node payload note = %q present=%v, want %q: agents read the node, not the row", got, ok, want)
	}

	// The lesson an agent sees quotes the reason.
	var action string
	err = e.d.QueryRow(`SELECT l.action FROM rsi_lessons l
		JOIN rsi_lesson_evidence ev ON ev.lesson_id=l.id
		WHERE ev.source_kind='finding' AND ev.source_id=$1 AND ev.withdrawn_at IS NULL AND l.kind='negative'`, f.FindingID).Scan(&action)
	if err != nil {
		t.Fatalf("negative lesson for the finding: %v", err)
	}
	if !strings.Contains(action, "(prior duplicate: "+want+")") {
		t.Fatalf("lesson action = %q, want the reason inside the (prior duplicate: ...) suffix", action)
	}
}

func TestFindingStatusNote_ClearedWhenStatusChanges(t *testing.T) {
	e := newMergeTestEnv(t)
	e.cleanupLessons(t)
	ctx := context.Background()
	f := e.finding(t, e.task, "SQLi on /item", "high", "ev", nil, "n2")

	if _, _, _, err := e.d.SetFindingStatusWithNoteNotify(ctx, f.FindingID, FindingDuplicate, strp("dup of #3")); err != nil {
		t.Fatal(err)
	}
	// A different status without a note drops the old reason: it explained the old verdict.
	if _, _, _, err := e.d.SetFindingStatusWithNotify(ctx, f.FindingID, FindingConfirmed); err != nil {
		t.Fatal(err)
	}
	if got := e.rowNote(t, f.FindingID); got != "" {
		t.Fatalf("row note after status change = %q, want empty", got)
	}
	if got, ok := e.payloadNote(t, f.NodeID); ok {
		t.Fatalf("node payload still carries status_note %q after the status changed", got)
	}
	// The lesson no longer cites the reason either (the finding left the negative group).
	n := e.count(t, `SELECT count(*) FROM rsi_lesson_evidence ev JOIN rsi_lessons l ON l.id=ev.lesson_id
		WHERE ev.source_kind='finding' AND ev.source_id=$1 AND ev.withdrawn_at IS NULL AND l.kind='negative'`, f.FindingID)
	if n != 0 {
		t.Fatalf("%d live negative lesson rows remain for a confirmed finding", n)
	}
}

func TestFindingStatusNote_NilKeepsAndNoteOnlyEditsWithoutNotification(t *testing.T) {
	e := newMergeTestEnv(t)
	e.cleanupLessons(t)
	ctx := context.Background()
	f := e.finding(t, e.task, "IDOR on /orders", "medium", "ev", nil, "n3")

	if _, _, _, err := e.d.SetFindingStatusWithNoteNotify(ctx, f.FindingID, FindingDuplicate, strp("first reason")); err != nil {
		t.Fatal(err)
	}
	// Same status, note omitted: nothing changes, the reason stays.
	if _, _, notified, err := e.d.SetFindingStatusWithNoteNotify(ctx, f.FindingID, FindingDuplicate, nil); err != nil || notified {
		t.Fatalf("resubmitting the status: notified=%v err=%v", notified, err)
	}
	if got := e.rowNote(t, f.FindingID); got != "first reason" {
		t.Fatalf("note = %q, want it kept", got)
	}

	events := func() int {
		return e.count(t, `SELECT count(*) FROM notification_events WHERE finding_id=$1`, f.FindingID)
	}
	before := events()
	found, err := e.d.SetFindingStatusNote(ctx, f.FindingID, "better reason")
	if err != nil || !found {
		t.Fatalf("note-only edit: found=%v err=%v", found, err)
	}
	if got := e.rowNote(t, f.FindingID); got != "better reason" {
		t.Fatalf("note = %q, want the edited reason", got)
	}
	if got, _ := e.payloadNote(t, f.NodeID); got != "better reason" {
		t.Fatalf("node payload note = %q, want the edited reason", got)
	}
	if after := events(); after != before {
		t.Fatalf("a note-only edit wrote %d notification events, want 0", after-before)
	}
	// The lesson follows the edit: one live lesson, citing the new reason only.
	var action string
	if err := e.d.QueryRow(`SELECT l.action FROM rsi_lessons l JOIN rsi_lesson_evidence ev ON ev.lesson_id=l.id
		WHERE ev.source_kind='finding' AND ev.source_id=$1 AND ev.withdrawn_at IS NULL AND l.kind='negative'`, f.FindingID).Scan(&action); err != nil {
		t.Fatalf("negative lesson after the edit: %v", err)
	}
	if !strings.Contains(action, "better reason") || strings.Contains(action, "first reason") {
		t.Fatalf("lesson action = %q, want the edited reason only", action)
	}

	// "" removes the reason from both copies.
	if _, err := e.d.SetFindingStatusNote(ctx, f.FindingID, "   "); err != nil {
		t.Fatal(err)
	}
	if got := e.rowNote(t, f.FindingID); got != "" {
		t.Fatalf("note = %q, want removed", got)
	}
	if _, ok := e.payloadNote(t, f.NodeID); ok {
		t.Fatal("node payload still carries status_note after removal")
	}
	if found, err := e.d.SetFindingStatusNote(ctx, 987654321, "x"); err != nil || found {
		t.Fatalf("unknown finding: found=%v err=%v, want found=false", found, err)
	}
}

func TestFindingStatusNote_BulkAppliesOneReasonAndCountsNoteOnlyChanges(t *testing.T) {
	e := newMergeTestEnv(t)
	e.cleanupLessons(t)
	ctx := context.Background()
	a := e.finding(t, e.task, "Bulk A", "low", "ev", nil, "n4")
	b := e.finding(t, e.task, "Bulk B", "low", "ev", nil, "n5")

	res, err := e.d.SetFindingStatusesWithNoteNotify(ctx, []int64{a.FindingID, b.FindingID, 987654321}, FindingDuplicate, strp("scanner noise, one root cause"))
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range res[:2] {
		if !r.Found || !r.Changed || !r.NoteChanged {
			t.Fatalf("result %+v: want found+changed+note_changed", r)
		}
	}
	if res[2].Found {
		t.Fatalf("unknown id reported found: %+v", res[2])
	}
	for _, f := range []*RecordedFinding{a, b} {
		if got := e.rowNote(t, f.FindingID); got != "scanner noise, one root cause" {
			t.Fatalf("finding %d note = %q", f.FindingID, got)
		}
	}
	// Same status again with a new reason: no status change, but the batch still reports the edit.
	res, err = e.d.SetFindingStatusesWithNoteNotify(ctx, []int64{a.FindingID}, FindingDuplicate, strp("reworded"))
	if err != nil {
		t.Fatal(err)
	}
	if res[0].Changed || !res[0].NoteChanged {
		t.Fatalf("result %+v: want changed=false note_changed=true", res[0])
	}
}

func TestCleanFindingStatusNote_CapsInRunes(t *testing.T) {
	long := strings.Repeat("é", FindingStatusNoteMax+50)
	got := CleanFindingStatusNote("  " + long + "  ")
	if n := len([]rune(got)); n != FindingStatusNoteMax {
		t.Fatalf("len = %d runes, want %d", n, FindingStatusNoteMax)
	}
	if CleanFindingStatusNote(" \n\t ") != "" {
		t.Fatal("whitespace-only note must clean to empty")
	}
}

// The Findings page cards count findings per triage status next to the severity counts.
// The table is shared with other tests, so the test compares counts before and after.
func TestFindingStatsCountsStatuses(t *testing.T) {
	e := newMergeTestEnv(t)
	ctx := context.Background()
	before, err := e.d.FindingStats()
	if err != nil {
		t.Fatal(err)
	}
	a := e.finding(t, e.task, "Stats confirmed", "high", "ev", nil, "s1")
	b := e.finding(t, e.task, "Stats duplicate", "low", "ev", nil, "s2")
	c := e.finding(t, e.task, "Stats false positive", "low", "ev", nil, "s3")
	e.finding(t, e.task, "Stats pending", "medium", "ev", nil, "s4")
	e.cleanupLessons(t)
	for id, status := range map[int64]string{a.FindingID: FindingConfirmed, b.FindingID: FindingDuplicate, c.FindingID: FindingFalsePositive} {
		if _, _, _, err := e.d.SetFindingStatusWithNotify(ctx, id, status); err != nil {
			t.Fatal(err)
		}
	}
	after, err := e.d.FindingStats()
	if err != nil {
		t.Fatal(err)
	}
	for name, got := range map[string][2]int{
		"total":          {after.Total - before.Total, 4},
		"pending":        {after.Pending - before.Pending, 1},
		"confirmed":      {after.Confirmed - before.Confirmed, 1},
		"duplicate":      {after.Duplicate - before.Duplicate, 1},
		"false_positive": {after.FalsePositive - before.FalsePositive, 1},
	} {
		if got[0] != got[1] {
			t.Errorf("%s grew by %d, want %d", name, got[0], got[1])
		}
	}
}
