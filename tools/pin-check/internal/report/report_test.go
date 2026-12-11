package report

import (
	"reflect"
	"testing"
)

func TestAddKeepsOneViolationPerPinOccurrence(t *testing.T) {
	var r Report
	if !r.Add(Finding{Path: "a", Line: 1, Rule: "image-digest", Pin: "p", Detail: "first"}) {
		t.Fatal("first finding dropped")
	}
	if r.Add(Finding{Path: "a", Line: 1, Rule: "image-comment", Pin: "p", Detail: "second"}) {
		t.Error("second finding for the same occurrence kept")
	}
	if !r.Add(Finding{Path: "a", Line: 1, Rule: "unreadable", Pin: "q", Detail: "other pin"}) {
		t.Error("finding for another pin dropped")
	}
	if !r.Add(Finding{Path: "a", Line: 1, Rule: "age", Pin: "p", Exception: true, Advisory: "u"}) {
		t.Error("exception line dropped")
	}
	if !r.Add(Finding{Path: "a", Line: 1, Rule: "tf-lock", Pin: "p", Detail: "root r1", Scope: "r1"}) {
		t.Error("a finding in its own scope dropped")
	}
	if r.Add(Finding{Path: "a", Line: 1, Rule: "tf-lock", Pin: "p", Detail: "root r1 again", Scope: "r1"}) {
		t.Error("a second finding in the same scope kept")
	}
	if r.Violations() != 3 {
		t.Errorf("Violations = %d, want 3", r.Violations())
	}
}

func TestSortedAndLines(t *testing.T) {
	var r Report
	r.Add(Finding{Path: "b", Line: 1, Rule: "age", Pin: "x", Detail: "d"})
	r.Add(Finding{Path: "a", Line: 10, Rule: "age", Pin: "x", Detail: "d"})
	r.Add(Finding{Path: "a", Line: 2, Rule: "metadata", Pin: "y", Detail: "d"})
	r.Add(Finding{Path: "a", Line: 2, Rule: "action-sha", Pin: "z", Detail: "d"})
	r.Add(Finding{Path: "a", Line: 3, Rule: "age", Pin: "w", Exception: true, Advisory: "https://u"})
	want := []string{
		"a:2: action-sha: z: d",
		"a:2: metadata: y: d",
		"pin-check: age exception: w https://u",
		"a:10: age: x: d",
		"b:1: age: x: d",
	}
	if got := r.Lines(); !reflect.DeepEqual(got, want) {
		t.Errorf("Lines =\n%q\nwant\n%q", got, want)
	}
	if got := (Finding{Path: "p", Line: 1, Rule: "r", Detail: "d"}).String(); got != "p:1: r: -: d" {
		t.Errorf("empty pin: %q", got)
	}
}

func TestDiff(t *testing.T) {
	missing, extra := Diff([]string{"b", "a", "a", "c"}, []string{"a", "b", "d", "d"})
	if !reflect.DeepEqual(missing, []string{"d", "d"}) || !reflect.DeepEqual(extra, []string{"a", "c"}) {
		t.Errorf("Diff = %q, %q", missing, extra)
	}
	missing, extra = Diff(nil, nil)
	if missing != nil || extra != nil {
		t.Error("empty lists differ")
	}
}
