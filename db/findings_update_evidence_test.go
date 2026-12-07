package db

import (
	"context"
	"errors"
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

func TestUpdateFindingFieldsReplacesAssetsAndAnchorsAndEditsNotes(t *testing.T) {
	e := newMergeTestEnv(t)
	ctx := context.Background()
	const root = "update-fields-test.example"
	defer e.d.Exec(`DELETE FROM assets WHERE root_domain=$1`, root) //nolint:errcheck
	a1 := seedTreeAsset(t, e.d, "root_domain", map[string]any{"domain": root, "root_domain": root})
	a2 := seedTreeAsset(t, e.d, "subdomain", map[string]any{"domain": "www." + root, "root_domain": root})
	f := e.finding(t, e.task, "Assets edit", "low", "ev", []int64{a1}, "as1")
	anchors := func() int {
		return e.count(t, `SELECT count(*) FROM exploration_anchors WHERE node_id=$1`, f.NodeID)
	}

	found, changes, err := e.d.UpdateFindingFields(ctx, f.FindingID, FindingFieldUpdate{AssetIDs: &[]int64{a2, a2}})
	if err != nil || !found || len(changes) != 1 || changes[0].Field != "asset_ids" {
		t.Fatalf("replace assets: found=%v changes=%+v err=%v", found, changes, err)
	}
	row, _ := e.d.GetFinding(f.FindingID)
	if len(row.AssetIDs) != 1 || row.AssetIDs[0] != a2 {
		t.Fatalf("asset_ids = %v, want [%d]: the set is replaced, not added to", row.AssetIDs, a2)
	}
	if anchors() != 1 || e.count(t, `SELECT count(*) FROM exploration_anchors WHERE node_id=$1 AND asset_id=$2`, f.NodeID, a2) != 1 {
		t.Fatalf("anchors should follow the asset set: %d", anchors())
	}
	// The same set again is not a change; an empty set clears them; an unknown id is refused.
	if _, changes, _ := e.d.UpdateFindingFields(ctx, f.FindingID, FindingFieldUpdate{AssetIDs: &[]int64{a2}}); len(changes) != 0 {
		t.Fatalf("same assets: %+v", changes)
	}
	if _, _, err := e.d.UpdateFindingFields(ctx, f.FindingID, FindingFieldUpdate{AssetIDs: &[]int64{}}); err != nil || anchors() != 0 {
		t.Fatalf("clearing assets: err=%v anchors=%d", err, anchors())
	}
	if _, _, err := e.d.UpdateFindingFields(ctx, f.FindingID, FindingFieldUpdate{AssetIDs: &[]int64{a1, 987654321}}); !errors.Is(err, ErrFindingUpdateInvalid) || !strings.Contains(err.Error(), "987654321") {
		t.Fatalf("unknown asset: %v", err)
	}
	if _, _, err := e.d.UpdateFindingFields(ctx, f.FindingID, FindingFieldUpdate{AssetIDs: &[]int64{-1}}); !errors.Is(err, ErrFindingUpdateInvalid) {
		t.Fatalf("negative asset id: %v", err)
	}

	// Optional notes: set, report by size, clear with an empty string, refuse an over-long one.
	_, changes, err = e.d.UpdateFindingFields(ctx, f.FindingID, FindingFieldUpdate{Counterevidence: strp("blocked by the WAF")})
	if err != nil || len(changes) != 1 || strings.Contains(changes[0].To, "WAF") {
		t.Fatalf("counterevidence: changes=%+v err=%v (sizes only, not the text)", changes, err)
	}
	if _, _, err := e.d.UpdateFindingFields(ctx, f.FindingID, FindingFieldUpdate{Counterevidence: strp("")}); err != nil {
		t.Fatal(err)
	}
	if row, _ := e.d.GetFinding(f.FindingID); row.Counterevidence != "" {
		t.Fatalf("counterevidence not cleared: %q", row.Counterevidence)
	}
	if _, _, err := e.d.UpdateFindingFields(ctx, f.FindingID, FindingFieldUpdate{ConfidenceRationale: strp(strings.Repeat("r", FindingNoteMax+1))}); !errors.Is(err, ErrFindingUpdateInvalid) {
		t.Fatalf("over-long rationale: %v", err)
	}
}
