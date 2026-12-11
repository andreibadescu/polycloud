// Package gomod reads go.mod, go.sum and go.work files (plan 3.9): no workspace, no Go newer than the go image's,
// every required module at an exact version, a replace to a path only inside the repository, and a go.sum with
// Go's checksum database lines for every module version that is built.
package gomod

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/andreibadescu/polycloud/tools/pin-check/internal/meta"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/pin"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/report"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/scan"
)

var (
	// versionRE is an exact module version: a semantic version, a pseudo-version, with an optional +incompatible.
	versionRE = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?(\+incompatible)?$`)
	pathRE    = regexp.MustCompile(`^[A-Za-z0-9._~+-]+(/[A-Za-z0-9._~+-]+)*$`)
	hashRE    = regexp.MustCompile(`^h1:[A-Za-z0-9+/]{43}=$`)
	goRE      = regexp.MustCompile(`^1\.(0|[1-9][0-9]*)(?:\.(0|[1-9][0-9]*))?$`)
	preRE     = regexp.MustCompile(`^1\.(0|[1-9][0-9]*)(?:\.(0|[1-9][0-9]*))?(?:rc|beta|alpha)[0-9]+$`)
)

// Work reports a go.work file: design 3.10 builds each module on its own.
func Work(f scan.File) []report.Finding {
	return []report.Finding{{Path: f.Rel, Line: 1, Rule: "go-module", Pin: "-", Detail: "a go.work file, where design 3.10 builds each module on its own"}}
}

type reader struct {
	path  string
	occs  []pin.Occurrence
	finds []report.Finding
}

func (r *reader) add(path string, n int, rule, p, detail string) {
	r.finds = append(r.finds, report.Finding{Path: path, Line: n, Rule: rule, Pin: p, Detail: detail})
}

type require struct {
	path, version string
	line          int
	indirect      bool
}

type replace struct {
	old, oldVersion string
	new, newVersion string // newVersion "" for a path
	line            int
	ok              bool // a module version that can be built, or a path that passed
}

// effective is a module version the build uses, at the line that names it.
type effective struct {
	module, version string
	line            int
	indirect        bool
}

// Read reads a go.mod and the go.sum in its directory (nil if there is none). root resolves replace paths, and
// goVersion is containers/pins.yaml's go version, if haveGo.
func Read(mod scan.File, sum *scan.File, root, goVersion string, haveGo bool) ([]pin.Occurrence, []report.Finding) {
	r := &reader{path: mod.Rel}
	stmts, ok := r.parse(mod.Lines())
	if !ok {
		return nil, r.finds
	}
	dir := path.Dir(mod.Rel)
	var reqs []require
	var reps []replace
	for _, s := range stmts {
		switch s.verb {
		case "go":
			r.goVersion(s.line, s.args[0].text, goVersion, haveGo)
		case "toolchain":
			v, ok := strings.CutPrefix(s.args[0].text, "go")
			if !ok {
				r.add(r.path, s.line, "go-module", "-", "toolchain "+s.args[0].text+" isn't go<version>")
				continue
			}
			r.goVersion(s.line, v, goVersion, haveGo)
		case "require":
			q := require{path: s.args[0].text, version: s.args[1].text, line: s.line, indirect: indirect(s.comment)}
			if !versionRE.MatchString(q.version) {
				r.add(r.path, s.line, "go-module", q.path+"@"+q.version, "not an exact module version: a semantic version or a pseudo-version")
				continue
			}
			reqs = append(reqs, q)
		case "replace":
			reps = append(reps, r.replace(s, dir, root))
		}
	}

	// The module versions the build uses: each requirement, or the module version a replace puts in its place.
	var effs []effective
	seen := map[string]bool{}
	for _, q := range reqs {
		e := effective{module: q.path, version: q.version, line: q.line, indirect: q.indirect}
		if rp := find(reps, q); rp != nil {
			if rp.newVersion == "" || !rp.ok {
				continue // repository code, or a replace that already failed
			}
			e.module, e.version, e.line = rp.new, rp.newVersion, rp.line
		}
		if k := e.module + "@" + e.version; !seen[k] {
			seen[k] = true
			effs = append(effs, e)
		}
	}

	// go.sum: every line well formed; the lines of each effective module version present.
	have := map[string]bool{}
	type sumLine struct {
		module, version, text string
		line                  int
	}
	var lines []sumLine
	if sum != nil {
		for i, l := range sum.Lines() {
			f := strings.Fields(l)
			if len(f) == 0 {
				continue
			}
			m, v, problem := sumFields(f)
			if problem != "" {
				p := "-"
				if m != "" {
					p = m + "@" + v
				}
				r.add(sum.Rel, i+1, "go-sum", p, problem)
				continue
			}
			have[f[0]+" "+f[1]] = true
			if seen[m+"@"+v] {
				lines = append(lines, sumLine{module: m, version: v, text: strings.Join(f, " "), line: i + 1})
			}
		}
	}
	for _, e := range effs {
		p := e.module + "@" + e.version
		switch {
		case sum == nil:
			r.add(r.path, e.line, "go-sum", p, "no go.sum in the go.mod's directory")
		case !have[e.module+" "+e.version+"/go.mod"]:
			r.add(r.path, e.line, "go-sum", p, "go.sum has no line "+e.module+" "+e.version+"/go.mod h1:<hash>")
		case !e.indirect && !have[e.module+" "+e.version]:
			r.add(r.path, e.line, "go-sum", p, "go.sum has no line "+e.module+" "+e.version+" h1:<hash>")
		default:
			r.occs = append(r.occs, occurrence(r.path, e))
		}
	}
	for _, l := range lines {
		r.occs = append(r.occs, sumOccurrence(sum.Rel, l.line, l.module, l.version, l.text))
	}
	return r.occs, r.finds
}

// indirect reports whether a require line's comment is Go's // indirect marker.
func indirect(comment string) bool {
	return comment == "indirect" || strings.HasPrefix(comment, "indirect;")
}

// find returns the replace that applies to a requirement: one for its version first, then one for every version.
func find(reps []replace, q require) *replace {
	for i := range reps {
		if reps[i].old == q.path && reps[i].oldVersion == q.version {
			return &reps[i]
		}
	}
	for i := range reps {
		if reps[i].old == q.path && reps[i].oldVersion == "" {
			return &reps[i]
		}
	}
	return nil
}

// replace checks a replace: a target path must be relative, inside the root, with no testdata component and hold a
// go.mod; a target module version must be exact.
func (r *reader) replace(s stmt, dir, root string) replace {
	var left, right []string
	side := &left
	for _, t := range s.args {
		if t.text == "=>" && !t.quoted {
			side = &right
			continue
		}
		*side = append(*side, t.text)
	}
	rp := replace{old: left[0], line: s.line}
	if len(left) == 2 {
		rp.oldVersion = left[1]
	}
	if len(right) == 2 {
		rp.new, rp.newVersion = right[0], right[1]
		if !versionRE.MatchString(rp.newVersion) {
			r.add(r.path, s.line, "go-module", rp.new+"@"+rp.newVersion, "not an exact module version: a semantic version or a pseudo-version")
			return rp
		}
		rp.ok = true
		return rp
	}
	target := right[0]
	rp.new = target
	if why := targetProblem(target, dir, root); why != "" {
		r.add(r.path, s.line, "go-module", target, "the replace target "+why)
		return rp
	}
	rp.ok = true
	return rp
}

func targetProblem(target, dir, root string) string {
	if target != "." && target != ".." && !strings.HasPrefix(target, "./") && !strings.HasPrefix(target, "../") {
		return "is neither a relative path (./ or ../) nor a module version"
	}
	rel := target
	if dir != "." {
		rel = dir + "/" + target
	}
	clean, why := scan.Inside(rel)
	if why != "" {
		return why
	}
	mod := path.Join(clean, "go.mod")
	if scan.Symlinked(root, mod) {
		return "passes through a symlink"
	}
	info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(mod)))
	if err != nil || !info.Mode().IsRegular() {
		return "holds no go.mod"
	}
	return ""
}

// goVersion checks a go or toolchain version against containers/pins.yaml's go, which the go image runs with
// GOTOOLCHAIN=local.
func (r *reader) goVersion(line int, v, pinned string, haveGo bool) {
	p := "go@" + v
	switch {
	case preRE.MatchString(v):
		r.add(r.path, line, "go-module", p, "a Go pre-release")
	case !goRE.MatchString(v):
		r.add(r.path, line, "go-module", p, "not a Go version 1.N[.P]")
	case !haveGo:
		r.add(r.path, line, "go-module", p, "containers/pins.yaml has no go entry to compare it with")
	case !goRE.MatchString(pinned):
		r.add(r.path, line, "go-module", p, "containers/pins.yaml's go version "+pinned+" isn't 1.N[.P]")
	case newer(v, pinned):
		r.add(r.path, line, "go-module", p, "newer than containers/pins.yaml's go "+pinned+", which the go image runs")
	}
}

// newer reports whether Go version a is newer than b, both 1.N[.P] with a missing patch as 0.
func newer(a, b string) bool {
	parse := func(v string) (int, int) {
		m := goRE.FindStringSubmatch(v)
		minor, _ := strconv.Atoi(m[1])
		patch := 0
		if m[2] != "" {
			patch, _ = strconv.Atoi(m[2])
		}
		return minor, patch
	}
	am, ap := parse(a)
	bm, bp := parse(b)
	return am > bm || (am == bm && ap > bp)
}

// sumFields reads a go.sum line: <module> <version>[/go.mod] h1:<44 base64>. It returns the module and version
// whenever it can read them, and why the line is malformed.
func sumFields(f []string) (string, string, string) {
	if len(f) != 3 {
		return "", "", "not <module> <version>[/go.mod] h1:<hash>"
	}
	m, v := f[0], strings.TrimSuffix(f[1], "/go.mod")
	if !pathRE.MatchString(m) || !versionRE.MatchString(v) {
		return "", "", "not <module> <version>[/go.mod] h1:<hash>"
	}
	if !hashRE.MatchString(f[2]) {
		return m, v, "the hash isn't h1: and 44 base64 characters"
	}
	return m, v, ""
}

// occurrence returns a module version's occurrence, dated by its release facts.
func occurrence(path string, e effective) pin.Occurrence {
	return pin.Occurrence{
		Kind: pin.GoModule, Pin: e.module + "@" + e.version, Path: path, Line: e.line,
		Dated: true, Ecosystem: "go", Package: e.module,
		Facts: func(src meta.Source) pin.Result {
			g, err := src.Go(e.module, e.version)
			if err != nil {
				return pin.Result{Rule: "metadata", Detail: err.Error()}
			}
			return pin.Result{Date: g.Released}
		},
	}
}

// sumOccurrence returns a go.sum line's occurrence: it must be one of the checksum database's lines for its module
// version, when the facts hold them. A failed lookup is reported at the require line, not here.
func sumOccurrence(path string, line int, module, version, text string) pin.Occurrence {
	p := module + "@" + version
	return pin.Occurrence{
		Kind: pin.GoSum, Pin: p, Path: path, Line: line,
		Facts: func(src meta.Source) pin.Result {
			g, err := src.Go(module, version)
			if err != nil || len(g.GoSum) == 0 {
				return pin.Result{}
			}
			for _, want := range g.GoSum {
				if strings.Join(strings.Fields(want), " ") == text {
					return pin.Result{}
				}
			}
			return pin.Result{Rule: "go-sum", Detail: fmt.Sprintf("differs from Go's checksum database for %s", p)}
		},
	}
}
