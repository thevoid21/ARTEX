package db

import (
	"fmt"
	"testing"
)

// Multi-value filters: a finding matches a column when it has ANY of that column's values (the single-value field plus
// the *Any extras), and different columns are ANDed. A single value must behave exactly as it always did.
func TestFindingFilterMatchesAnyOfSeveralValues(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		SkipPGUnavailable(t, err)
	}
	defer d.Close()

	const vcA, vcB, vcC = "__test_multi_filter_a__", "__test_multi_filter_b__", "__test_multi_filter_c__"
	cleanup := func() {
		_, _ = d.Exec(`DELETE FROM findings WHERE vulnclass IN ($1,$2,$3)`, vcA, vcB, vcC)
	}
	cleanup()
	defer cleanup()

	task1, err := d.CreateTask("multi filter task 1", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer d.DeleteTask(task1.ID)
	task2, err := d.CreateTask("multi filter task 2", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer d.DeleteTask(task2.ID)

	// f1 critical/pending/A/task1   f2 high/confirmed/A/task1   f3 high/pending/B/task2
	// f4 low/false_positive/B/task2 f5 medium/pending/C/no task
	seed := []struct {
		vc, sev, status string
		task            int64
	}{
		{vcA, "critical", "pending", task1.ID},
		{vcA, "high", "confirmed", task1.ID},
		{vcB, "high", "pending", task2.ID},
		{vcB, "low", "false_positive", task2.ID},
		{vcC, "medium", "pending", 0},
	}
	for i, s := range seed {
		id, err := d.AddFinding(s.task, 0, s.vc, fmt.Sprintf("f%d", i+1), s.sev, "summary", "poc", "tester", nil)
		if err != nil {
			t.Fatalf("AddFinding[%d]: %v", i, err)
		}
		if _, err := d.SetFindingStatus(id, s.status); err != nil {
			t.Fatalf("SetFindingStatus[%d]: %v", i, err)
		}
	}

	// Every case is scoped to the three marker classes, so other data in the shared test database never counts.
	scope := func(f FindingFilter) FindingFilter {
		f.VulnClass, f.VulnClassAny = vcA, []string{vcB, vcC}
		return f
	}
	names := func(f FindingFilter) string {
		t.Helper()
		items, total, err := d.ListFindingsPage(f, 1, 50)
		if err != nil {
			t.Fatal(err)
		}
		if total != len(items) {
			t.Fatalf("total %d does not match the %d rows returned", total, len(items))
		}
		got := ""
		for _, it := range items {
			got += it.Name + " "
		}
		return got
	}
	count := func(f FindingFilter) int {
		t.Helper()
		_, total, err := d.ListFindingsPage(f, 1, 50)
		if err != nil {
			t.Fatal(err)
		}
		return total
	}
	taskID := func(id int64) string { return fmt.Sprintf("%d", id) }

	cases := []struct {
		name string
		f    FindingFilter
		want int
	}{
		{"no filters beyond the scope", scope(FindingFilter{}), 5},
		{"one severity, unchanged behaviour", scope(FindingFilter{Severity: "low"}), 1},
		{"two severities", scope(FindingFilter{Severity: "critical", SeverityAny: []string{"high"}}), 3},
		{"two statuses", scope(FindingFilter{Status: "pending", StatusAny: []string{"confirmed"}}), 4},
		{"columns are ANDed: (critical|high) and pending", scope(FindingFilter{Severity: "high", SeverityAny: []string{"critical"}, Status: "pending"}), 2},
		{"duplicate values count once", scope(FindingFilter{Severity: "high", SeverityAny: []string{"high", "high"}}), 2},
		{"empty extras are ignored", scope(FindingFilter{Severity: "low", SeverityAny: []string{"", ""}}), 1},
		{"extras alone, no single value", scope(FindingFilter{SeverityAny: []string{"low", "medium"}}), 2},
		{"two report states", scope(FindingFilter{ReportState: "none", ReportStateAny: []string{"submitted"}}), 5},
		{"two vulnerability classes", FindingFilter{VulnClass: vcA, VulnClassAny: []string{vcB}}, 4},
		{"two tasks", scope(FindingFilter{TaskID: taskID(task1.ID), TaskIDAny: []string{taskID(task2.ID)}}), 4},
		{"a task plus the unassigned bucket", scope(FindingFilter{TaskID: taskID(task1.ID), TaskIDAny: []string{FindingUnassignedTask}}), 3},
		{"unassigned alone, unchanged behaviour", scope(FindingFilter{TaskID: FindingUnassignedTask}), 1},
		{"an unusable task value adds no condition", scope(FindingFilter{TaskID: "abc"}), 5},
		{"a bad task value next to a good one is ignored", scope(FindingFilter{TaskID: taskID(task2.ID), TaskIDAny: []string{"abc"}}), 2},
	}
	for _, c := range cases {
		if got := count(c.f); got != c.want {
			t.Errorf("%s: got %d findings (%s), want %d", c.name, got, names(c.f), c.want)
		}
	}

	// The exact rows, not just the counts, for one multi-column case.
	if got, want := names(scope(FindingFilter{Severity: "high", SeverityAny: []string{"critical"}, Status: "pending"})), "f1 f3 "; got != want && got != "f3 f1 " {
		t.Fatalf("rows for (critical|high) and pending: got %q, want f1 and f3", got)
	}

	// The by-task grouped list and the filtered export read the same filter.
	if _, _, findingTotal, err := d.ListFindingGroups(scope(FindingFilter{Severity: "critical", SeverityAny: []string{"high"}}), 1, 10); err != nil || findingTotal != 3 {
		t.Fatalf("grouped list: findingTotal=%d err=%v, want 3", findingTotal, err)
	}
	if rows, err := d.ListFindingsForExport(scope(FindingFilter{Status: "pending", StatusAny: []string{"confirmed"}}), nil); err != nil || len(rows) != 4 {
		t.Fatalf("export: %d rows err=%v, want 4", len(rows), err)
	}
}
