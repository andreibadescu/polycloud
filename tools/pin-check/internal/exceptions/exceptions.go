// Package exceptions reads contracts/pin-exceptions.yaml (plan 3.11) in exactly the layout the pin gate reads, and
// checks each entry: a pin in a known form, a critical, unwithdrawn GitHub advisory that names the pinned software
// where GitHub records it, and a young pin that needs it.
package exceptions

import (
	"regexp"
	"strings"

	"github.com/andreibadescu/polycloud/tools/pin-check/internal/images"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/meta"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/report"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/scan"
)

// MaxPin is the longest pin token: "  - pin: " takes 9 of yamllint's 120 columns, and a token can't wrap.
const MaxPin = 111

var (
	pinLineRE      = regexp.MustCompile("^  - pin: ([^ \"'`]+)$")
	advisoryLineRE = regexp.MustCompile("^    advisory: (https://[^ \"'`]+)$")
	advisoryRE     = regexp.MustCompile(`^https://github\.com/advisories/(GHSA(?:-[23456789cfghjmpqrvwx]{4}){3})$`)

	toolPinRE     = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*@[A-Za-z0-9._+~-]+$`)
	aptPinRE      = regexp.MustCompile(`^apt-snapshot@[0-9]{8}T[0-9]{6}Z$`)
	actionPinRE   = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+@[0-9a-f]{40}$`)
	goPinRE       = regexp.MustCompile(`^[A-Za-z0-9_~-]+\.[A-Za-z0-9._~-]+(?:/[A-Za-z0-9._~+-]+)*@v[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?(?:\+incompatible)?$`)
	providerPinRE = regexp.MustCompile(`^[a-z0-9-]+(?:\.[a-z0-9-]+)+/[A-Za-z0-9_-]+/[A-Za-z0-9_-]+@[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?$`)
)

// Entry is one exception.
type Entry struct {
	Pin      string
	Advisory string
	Line     int // the pin line
}

// Read reads the file. Any layout failure is reported at its line, and then the file contributes no exception.
func Read(f scan.File) ([]Entry, []report.Finding) {
	var entries []Entry
	var finds []report.Finding
	add := func(n int, p, detail string) {
		finds = append(finds, report.Finding{Path: f.Rel, Line: n, Rule: "exceptions", Pin: p, Detail: detail})
	}
	lines := f.Lines()
	switch {
	case len(lines) == 0:
		add(1, "-", "an empty exceptions file")
	case lines[0] == "exceptions: []":
		for i := 1; i < len(lines); i++ {
			add(i+1, "-", "a line after exceptions: []")
		}
	case lines[0] != "exceptions:":
		add(1, "-", "the file must start with exceptions: or be exceptions: []")
	default:
		for i := 1; i < len(lines); i++ {
			m := pinLineRE.FindStringSubmatch(lines[i])
			if m == nil {
				add(i+1, "-", "not the exceptions layout: entries of \"  - pin: <token>\" and \"    advisory: https://<url>\"")
				continue
			}
			var a []string
			if i+1 < len(lines) {
				a = advisoryLineRE.FindStringSubmatch(lines[i+1])
			}
			if a == nil {
				add(i+1, m[1], "no advisory line after the pin")
				continue
			}
			entries = append(entries, Entry{Pin: m[1], Advisory: a[1], Line: i + 1})
			i++
		}
	}
	if len(finds) > 0 {
		return nil, finds
	}
	return entries, nil
}

// KnownForm reports whether a pin token has one of the six pin forms.
func KnownForm(p string) bool {
	if _, ok := images.Canonical(p); ok {
		return true
	}
	for _, re := range []*regexp.Regexp{toolPinRE, aptPinRE, actionPinRE, goPinRE, providerPinRE} {
		if re.MatchString(p) {
			return true
		}
	}
	return false
}

// PinState is what the repository says about a pin an entry lists.
type PinState struct {
	// Needed is set when some occurrence is too young, or its date is unknown because an earlier check failed.
	Needed bool
	// Packages names the software, for actions and Go modules: ecosystem and name.
	Packages []meta.Package
}

// Check checks the entries, in the order form, consistency with the repository, metadata and age: one violation
// per entry, at its pin line. It returns the valid exceptions, pin to advisory URL.
func Check(path string, entries []Entry, pins map[string]*PinState, src meta.Source) (map[string]string, []report.Finding) {
	valid := map[string]string{}
	var finds []report.Finding
	seen := map[string]bool{}
	for _, e := range entries {
		bad := func(rule, detail string) {
			finds = append(finds, report.Finding{Path: path, Line: e.Line, Rule: rule, Pin: e.Pin, Detail: detail})
		}
		dup := seen[e.Pin]
		seen[e.Pin] = true
		m := advisoryRE.FindStringSubmatch(e.Advisory)
		state := pins[e.Pin]
		switch {
		case len(e.Pin) > MaxPin:
			bad("exceptions", "a pin longer than 111 characters, which make lint's 120 columns can't hold")
			continue
		case !KnownForm(e.Pin):
			bad("exceptions", "a pin in none of the forms of an image, tool, APT snapshot, action, Go module or provider")
			continue
		case dup:
			bad("exceptions", "the pin is listed twice")
			continue
		case m == nil:
			bad("exceptions", "the advisory isn't https://github.com/advisories/GHSA-xxxx-xxxx-xxxx")
			continue
		case state == nil:
			bad("exceptions", "matches no pin in the repository")
			continue
		}
		a, err := src.Advisory(m[1])
		if err != nil {
			bad("metadata", "advisory "+m[1]+": "+err.Error())
			continue
		}
		if a.Severity != "critical" {
			bad("exceptions", "advisory "+m[1]+" is "+a.Severity+", not critical")
			continue
		}
		if a.Withdrawn {
			bad("exceptions", "advisory "+m[1]+" is withdrawn")
			continue
		}
		if missing := unnamed(state.Packages, a.Packages); missing != "" {
			bad("exceptions", "advisory "+m[1]+" doesn't name "+missing)
			continue
		}
		if !state.Needed {
			bad("exceptions", "no longer needed: every occurrence of the pin is at least 7 days old")
			continue
		}
		valid[e.Pin] = e.Advisory
	}
	return valid, finds
}

// unnamed returns the first package the advisory doesn't name, or "".
func unnamed(want, have []meta.Package) string {
	for _, w := range want {
		found := false
		for _, h := range have {
			if h.Ecosystem != w.Ecosystem {
				continue
			}
			if h.Name == w.Name || (w.Ecosystem == "actions" && strings.EqualFold(h.Name, w.Name)) {
				found = true
				break
			}
		}
		if !found {
			return w.Ecosystem + " " + w.Name
		}
	}
	return ""
}
