package server

import (
	"net/url"
	"reflect"
	"testing"
)

// The list, grouped list, asset tree and filtered export all parse their filters here. Repeating a parameter selects
// several values; one value, "all" and absent parameters keep their original meaning.
func TestFindingFilterFromQueryAcceptsRepeatedValues(t *testing.T) {
	parse := func(raw string) url.Values {
		q, err := url.ParseQuery(raw)
		if err != nil {
			t.Fatal(err)
		}
		return q
	}

	f := findingFilterFromQuery(parse("status=pending&status=confirmed&status=fixed&severity=high&severity=critical"))
	if f.Status != "pending" || !reflect.DeepEqual(f.StatusAny, []string{"confirmed", "fixed"}) {
		t.Fatalf("status: single=%q extra=%v", f.Status, f.StatusAny)
	}
	if f.Severity != "high" || !reflect.DeepEqual(f.SeverityAny, []string{"critical"}) {
		t.Fatalf("severity: single=%q extra=%v", f.Severity, f.SeverityAny)
	}

	// One value is exactly the old shape: no extras.
	one := findingFilterFromQuery(parse("status=pending&report_state=submitted"))
	if one.Status != "pending" || one.StatusAny != nil || one.ReportState != "submitted" || one.ReportStateAny != nil {
		t.Fatalf("single values changed shape: %+v", one)
	}

	// "all", empty entries and duplicates mean no filter / no extra value.
	loose := findingFilterFromQuery(parse("status=all&severity=&report_state=all&report_state=none&report_state=none&vulnclass=all"))
	if loose.Status != "" || loose.StatusAny != nil || loose.Severity != "" || loose.SeverityAny != nil || loose.VulnClass != "" {
		t.Fatalf("all/empty must not filter: %+v", loose)
	}
	if loose.ReportState != "none" || loose.ReportStateAny != nil {
		t.Fatalf("report_state: all dropped and duplicates merged, got single=%q extra=%v", loose.ReportState, loose.ReportStateAny)
	}

	// A vulnerability class may contain a comma: values are separate parameters, never comma-split.
	vc := findingFilterFromQuery(parse("vulnclass=" + url.QueryEscape("SQL Injection, blind") + "&vulnclass=XSS"))
	if vc.VulnClass != "SQL Injection, blind" || !reflect.DeepEqual(vc.VulnClassAny, []string{"XSS"}) {
		t.Fatalf("vulnclass: single=%q extra=%v", vc.VulnClass, vc.VulnClassAny)
	}

	// Several tasks, and the unassigned bucket, ride on task_id.
	tk := findingFilterFromQuery(parse("task_id=7&task_id=9&task_id=__unassigned__"))
	if tk.TaskID != "7" || !reflect.DeepEqual(tk.TaskIDAny, []string{"9", "__unassigned__"}) {
		t.Fatalf("task_id: single=%q extra=%v", tk.TaskID, tk.TaskIDAny)
	}

	// Everything else is untouched.
	other := findingFilterFromQuery(parse("q=hello&sort=time&asset_scope=a:5&company=3&verification_status=verified&verification_status=blocked"))
	if other.Query != "hello" || other.Sort != "time" || other.AssetScope != "a:5" || other.Company != "3" {
		t.Fatalf("non-list parameters changed: %+v", other)
	}
	if other.VerificationStatus != "verified" || !reflect.DeepEqual(other.VerificationStatusAny, []string{"blocked"}) {
		t.Fatalf("verification_status: single=%q extra=%v", other.VerificationStatus, other.VerificationStatusAny)
	}
}
