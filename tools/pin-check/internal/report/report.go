// Package report holds what pin-check prints: violations and age exception lines, in one sorted order, and the
// comparison that -expect makes.
package report

import (
	"fmt"
	"sort"
	"strconv"
)

// Finding is a violation, or an age exception line when Exception is set.
type Finding struct {
	Path      string
	Line      int
	Rule      string
	Pin       string // the pin as written, or "-"
	Detail    string
	Exception bool
	Advisory  string // for an exception line
	// Scope tells apart violations the plan reports more than once at the same path, line and pin: a Terraform
	// entry checked against the lock of each root module whose tree holds it.
	Scope string
}

// String gives the line pin-check prints for the finding.
func (f Finding) String() string {
	if f.Exception {
		return "pin-check: age exception: " + f.Pin + " " + f.Advisory
	}
	pin := f.Pin
	if pin == "" {
		pin = "-"
	}
	return fmt.Sprintf("%s:%d: %s: %s: %s", f.Path, f.Line, f.Rule, pin, f.Detail)
}

// Report collects findings. It keeps one violation per pin occurrence: a later violation for the same path, line,
// pin and scope is dropped, so the first check that fails is the one reported.
type Report struct {
	findings []Finding
	seen     map[string]bool
}

func key(path string, line int, pin, scope string) string {
	if pin == "" {
		pin = "-"
	}
	return path + "\x00" + strconv.Itoa(line) + "\x00" + pin + "\x00" + scope
}

// Add records a finding and reports whether it was kept.
func (r *Report) Add(f Finding) bool {
	if f.Pin == "" {
		f.Pin = "-"
	}
	if !f.Exception {
		k := key(f.Path, f.Line, f.Pin, f.Scope)
		if r.seen == nil {
			r.seen = map[string]bool{}
		}
		if r.seen[k] {
			return false
		}
		r.seen[k] = true
	}
	r.findings = append(r.findings, f)
	return true
}

// Violations counts the violations, exception lines aside.
func (r *Report) Violations() int {
	n := 0
	for _, f := range r.findings {
		if !f.Exception {
			n++
		}
	}
	return n
}

// Sorted returns the findings by path, line, rule and pin. An exception line sorts as the age violation it replaces.
func (r *Report) Sorted() []Finding {
	out := append([]Finding(nil), r.findings...)
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		if a.Rule != b.Rule {
			return a.Rule < b.Rule
		}
		if a.Pin != b.Pin {
			return a.Pin < b.Pin
		}
		return a.String() < b.String()
	})
	return out
}

// Lines returns the printed lines of the findings, in order.
func (r *Report) Lines() []string {
	var out []string
	for _, f := range r.Sorted() {
		out = append(out, f.String())
	}
	return out
}

// Diff compares the printed lines with the expected ones as sorted lists, duplicates included. Missing lines are
// expected but not printed; extra lines are printed but not expected.
func Diff(got, want []string) (missing, extra []string) {
	count := map[string]int{}
	for _, l := range got {
		count[l]++
	}
	for _, l := range want {
		count[l]--
	}
	keys := make([]string, 0, len(count))
	for l := range count {
		keys = append(keys, l)
	}
	sort.Strings(keys)
	for _, l := range keys {
		for n := count[l]; n > 0; n-- {
			extra = append(extra, l)
		}
		for n := count[l]; n < 0; n++ {
			missing = append(missing, l)
		}
	}
	return missing, extra
}
