package db

import (
	"context"
	"strings"
	"testing"
)

func TestUpdateFindingFieldsReplacesEvidenceOnRowAndNodeAndBumpsTheVersion(t *testing.T) {
	e := newMergeTestEnv(t)
	ctx := context.Background()
	f := e.finding(t, e.task, "Evidence edit", "medium", "old poc", nil, "ev1")
	before, _ := e.d.GetFinding(f.FindingID)

	found, changes, err := e.d.UpdateFindingFields(ctx, f.FindingID, FindingFieldUpdate{Evidence: strp("  new poc text  ")})
	if err != nil || !found || len(changes) != 1 || changes[0].Field != "evidence" {
		t.Fatalf("update: found=%v changes=%+v err=%v", found, changes, err)
	}
	if strings.Contains(changes[0].From+changes[0].To, "poc") {
		t.Fatalf("the change should report sizes, not the text: %+v", changes[0])
	}
	after, _ := e.d.GetFinding(f.FindingID)
	if after.Evidence != "new poc text" || after.EvidenceVersion != before.EvidenceVersion+1 {
		t.Fatalf("row: evidence=%q version %d -> %d", after.Evidence, before.EvidenceVersion, after.EvidenceVersion)
	}
	if got := e.payloadField(t, f.NodeID, "evidence"); !strings.Contains(got, "new poc text") {
		t.Fatalf("node payload evidence = %q, want the new text under poc", got)
	}
	// The same text again changes nothing and does not bump the version.
	found, changes, err = e.d.UpdateFindingFields(ctx, f.FindingID, FindingFieldUpdate{Evidence: strp("new poc text")})
	if err != nil || !found || len(changes) != 0 {
		t.Fatalf("same evidence: changes=%+v err=%v", changes, err)
	}
	if again, _ := e.d.GetFinding(f.FindingID); again.EvidenceVersion != after.EvidenceVersion {
		t.Fatalf("an unchanged evidence text bumped the version: %d", again.EvidenceVersion)
	}
	if _, _, err := e.d.UpdateFindingFields(ctx, f.FindingID, FindingFieldUpdate{Evidence: strp(strings.Repeat("e", FindingEvidenceMax+1))}); err == nil {
		t.Fatal("an over-long evidence text must be refused")
	}
}
