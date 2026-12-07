package db

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func (e *mergeTestEnv) payloadField(t *testing.T, nodeID int64, key string) string {
	t.Helper()
	var v *string
	if err := e.d.QueryRow(`SELECT payload->>$2 FROM exploration_nodes WHERE id=$1`, nodeID, key).Scan(&v); err != nil {
		t.Fatal(err)
	}
	if v == nil {
		return ""
	}
	return *v
}

func TestUpdateFindingFieldsChangesRowAndNodeTogether(t *testing.T) {
	e := newMergeTestEnv(t)
	ctx := context.Background()
	f := e.finding(t, e.task, "Old name", "low", "ev", nil, "u1")

	found, changes, err := e.d.UpdateFindingFields(ctx, f.FindingID, FindingFieldUpdate{
		Name: strp("  Stored XSS in the profile bio  "), Severity: strp("HIGH"), Summary: strp("Bio field renders script"), VulnClass: strp("xss"),
	})
	if err != nil || !found {
		t.Fatalf("update: found=%v err=%v", found, err)
	}
	got := map[string]string{}
	for _, c := range changes {
		got[c.Field] = c.To
	}
	if got["name"] != "Stored XSS in the profile bio" || got["severity"] != "high" || got["summary"] != "Bio field renders script" || got["vulnclass"] != "xss" {
		t.Fatalf("changes = %+v", changes)
	}
	row, _ := e.d.GetFinding(f.FindingID)
	if row.Name != "Stored XSS in the profile bio" || row.Severity != "high" || row.Summary != "Bio field renders script" || row.VulnClass != "xss" {
		t.Fatalf("row = %+v", row)
	}
	for key, want := range map[string]string{"name": "Stored XSS in the profile bio", "severity": "high", "summary": "Bio field renders script", "vulnclass": "xss"} {
		if v := e.payloadField(t, f.NodeID, key); v != want {
			t.Fatalf("node payload %s = %q, want %q: agents read the node, not the row", key, v, want)
		}
	}
}

func TestUpdateFindingFieldsIsANoOpForEqualValuesAndRefusesBadOnes(t *testing.T) {
	e := newMergeTestEnv(t)
	ctx := context.Background()
	f := e.finding(t, e.task, "Same name", "medium", "ev", nil, "u2")

	found, changes, err := e.d.UpdateFindingFields(ctx, f.FindingID, FindingFieldUpdate{Name: strp("Same name"), Severity: strp("medium")})
	if err != nil || !found || len(changes) != 0 {
		t.Fatalf("equal values: found=%v changes=%+v err=%v, want found and no changes", found, changes, err)
	}
	bad := map[string]FindingFieldUpdate{
		"severity must be":  {Severity: strp("urgent")},
		"name cannot be":    {Name: strp("   ")},
		"summary cannot be": {Summary: strp("")},
		"too long":          {Name: strp(strings.Repeat("n", FindingNameMax+1))},
		"nothing to update": {},
	}
	for want, u := range bad {
		_, _, err := e.d.UpdateFindingFields(ctx, f.FindingID, u)
		if !errors.Is(err, ErrFindingUpdateInvalid) || !strings.Contains(err.Error(), want) {
			t.Fatalf("%q: err = %v, want an ErrFindingUpdateInvalid containing it", want, err)
		}
	}
	// A refused update changes nothing, even when another field in the same call was fine.
	if _, _, err := e.d.UpdateFindingFields(ctx, f.FindingID, FindingFieldUpdate{Summary: strp("fine"), Severity: strp("urgent")}); err == nil {
		t.Fatal("a bad severity must fail the whole update")
	}
	row, _ := e.d.GetFinding(f.FindingID)
	if row.Summary == "fine" || row.Severity != "medium" {
		t.Fatalf("a refused update changed the finding: %+v", row)
	}
	if found, _, err := e.d.UpdateFindingFields(ctx, 987654321, FindingFieldUpdate{Name: strp("x")}); err != nil || found {
		t.Fatalf("unknown finding: found=%v err=%v", found, err)
	}
}
