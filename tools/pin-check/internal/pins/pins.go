// Package pins reads containers/pins.yaml (plan 3.8) line by line, in exactly the layout dev-images 3.4 fixes and
// the pin gate reads, and checks each tool's entry is complete.
package pins

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/andreibadescu/polycloud/tools/pin-check/internal/age"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/meta"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/pin"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/report"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/scan"
)

// The keys of an entry and of each architecture, in their order.
var (
	toolKeys = []string{"image", "version", "released", "source", "pgp_key", "pgp_fingerprint"}
	archKeys = []string{"url", "sha256", "checksum_source", "signature_url", "signature_sha256"}
	arches   = []string{"amd64", "arm64"}
)

var (
	toolRE        = regexp.MustCompile(`^  ([a-z0-9][a-z0-9-]*):$`)
	archRE        = regexp.MustCompile(`^    (amd64|arm64):$`)
	fieldRE       = regexp.MustCompile("^    ([a-z_0-9]+): ([^ \t\"'`#]+)$")
	archFieldRE   = regexp.MustCompile("^      ([a-z_0-9]+): ([^ \t\"'`#]+)$")
	hex64RE       = regexp.MustCompile(`^[0-9a-f]{64}$`)
	fingerprintRE = regexp.MustCompile(`^[0-9A-F]{40}$`)
	githubRE      = regexp.MustCompile(`^https://github\.com/([^/]+)/([^/]+)/releases/tag/([^/]+)$`)
)

// Field is a value and its line.
type Field struct {
	Value string
	Line  int
}

// Tool is one entry.
type Tool struct {
	Name   string
	Line   int
	Fields map[string]Field
	Arch   map[string]map[string]Field
	order  int // index of the last top-level key or architecture read
	arch   string
	aOrder int
	bad    *report.Finding // the first layout failure in the entry
}

// File is the parsed pins.yaml.
type File struct {
	Tools []*Tool
}

// Version returns a tool's version, if the file has an entry with one (Go and Terraform read theirs).
func (f *File) Version(name string) (string, bool) {
	if f == nil {
		return "", false
	}
	for _, t := range f.Tools {
		if t.Name == name {
			v, ok := t.Fields["version"]
			return v.Value, ok
		}
	}
	return "", false
}

func index(list []string, s string) int {
	for i, x := range list {
		if x == s {
			return i
		}
	}
	return -1
}

// Read reads pins.yaml; root resolves the image directories and key files.
func Read(f scan.File, root string) (*File, []pin.Occurrence, []report.Finding) {
	file := &File{}
	var finds []report.Finding
	var cur *Tool
	add := func(n int, p, detail string) {
		finds = append(finds, report.Finding{Path: f.Rel, Line: n, Rule: "tool-pin", Pin: p, Detail: detail})
	}
	lines := f.Lines()
	if len(lines) == 0 {
		add(1, "-", "an empty pins file")
	}
	fail := func(t *Tool, n int, detail string) {
		if t.bad == nil {
			t.bad = &report.Finding{Path: f.Rel, Line: n, Rule: "tool-pin", Detail: detail}
		}
	}
	for i, line := range lines {
		n := i + 1
		if n == 1 {
			if line != "tools:" {
				add(n, "-", "the first line must be tools:")
			}
			continue
		}
		if m := toolRE.FindStringSubmatch(line); m != nil {
			cur = &Tool{Name: m[1], Line: n, Fields: map[string]Field{}, Arch: map[string]map[string]Field{}, order: -1}
			file.Tools = append(file.Tools, cur)
			continue
		}
		if cur == nil {
			add(n, "-", "not the pins.yaml layout")
			continue
		}
		if m := archRE.FindStringSubmatch(line); m != nil {
			k := len(toolKeys) + index(arches, m[1])
			if k <= cur.order {
				fail(cur, n, m[1]+" out of order or repeated")
				continue
			}
			cur.order, cur.arch, cur.aOrder = k, m[1], -1
			cur.Arch[m[1]] = map[string]Field{}
			continue
		}
		if m := fieldRE.FindStringSubmatch(line); m != nil {
			k := index(toolKeys, m[1])
			if k < 0 || k <= cur.order {
				fail(cur, n, "an unknown, repeated or out-of-order key "+m[1])
				if _, ok := cur.Fields[m[1]]; !ok && k >= 0 {
					cur.Fields[m[1]] = Field{m[2], n} // names the pin; the entry has failed already
				}
				continue
			}
			cur.order, cur.arch = k, ""
			cur.Fields[m[1]] = Field{m[2], n}
			continue
		}
		if m := archFieldRE.FindStringSubmatch(line); m != nil && cur.arch != "" {
			k := index(archKeys, m[1])
			if k < 0 || k <= cur.aOrder {
				fail(cur, n, "an unknown, repeated or out-of-order key "+m[1]+" in "+cur.arch)
				continue
			}
			cur.aOrder = k
			cur.Arch[cur.arch][m[1]] = Field{m[2], n}
			continue
		}
		fail(cur, n, "not the pins.yaml layout")
	}

	var occs []pin.Occurrence
	seen := map[string]bool{}
	for _, t := range file.Tools {
		p := "-"
		if v, ok := t.Fields["version"]; ok {
			p = t.Name + "@" + v.Value
		}
		var bad *report.Finding
		switch {
		case seen[t.Name]:
			bad = &report.Finding{Line: t.Line, Detail: "a second entry for " + t.Name}
		case t.bad != nil:
			bad = t.bad
		default:
			if line, detail := t.problem(root); detail != "" {
				bad = &report.Finding{Line: line, Detail: detail}
			}
		}
		seen[t.Name] = true
		if bad != nil {
			add(bad.Line, p, bad.Detail)
			continue
		}
		occs = append(occs, t.occurrence(f.Rel))
	}
	return file, occs, finds
}

// problem returns the first reason the entry is incomplete (plan 3.8), at the field's line, or at the tool's line
// when a field is missing; "" if it is complete.
func (t *Tool) problem(root string) (int, string) {
	missing := func(what string) (int, string) { return t.Line, "no " + what }
	at := func(f Field, detail string) (int, string) { return f.Line, detail }
	for _, k := range []string{"image", "version", "released", "source"} {
		if _, ok := t.Fields[k]; !ok {
			return missing(k)
		}
	}
	ver := t.Fields["version"].Value
	if img := t.Fields["image"]; strings.Contains(img.Value, "/") || img.Value == "." || img.Value == ".." || !isDir(root, "containers/"+img.Value) {
		return at(img, "image "+img.Value+" names no directory containers/"+img.Value+"/")
	}
	if r := t.Fields["released"]; !age.Valid(r.Value) {
		return at(r, "released "+r.Value+" is not a calendar date")
	}
	if s := t.Fields["source"]; !strings.HasPrefix(s.Value, "https://") {
		return at(s, "source is not https://")
	}
	key, signed := t.Fields["pgp_key"]
	if signed {
		clean, problem := scan.Inside(path.Join("containers", key.Value))
		if problem != "" || !strings.HasPrefix(clean, "containers/") || !isFile(root, clean) {
			return at(key, "pgp_key "+key.Value+" is no file under containers/")
		}
		fp, ok := t.Fields["pgp_fingerprint"]
		if !ok {
			return missing("pgp_fingerprint")
		}
		if !fingerprintRE.MatchString(fp.Value) {
			return at(fp, "pgp_fingerprint is not 40 hex [0-9A-F]")
		}
	} else if fp, ok := t.Fields["pgp_fingerprint"]; ok {
		return at(fp, "pgp_fingerprint without pgp_key")
	}
	for _, a := range arches {
		fields, ok := t.Arch[a]
		if !ok {
			return missing(a)
		}
		for _, k := range []string{"url", "sha256", "checksum_source"} {
			if _, ok := fields[k]; !ok {
				return missing(k + " for " + a)
			}
		}
		if u := fields["url"]; !strings.HasPrefix(u.Value, "https://") || !strings.Contains(u.Value, ver) {
			return at(u, "url for "+a+" is not https:// or lacks the version "+ver)
		}
		if s := fields["sha256"]; !hex64RE.MatchString(s.Value) {
			return at(s, "sha256 for "+a+" is not 64 lowercase hex")
		}
		if c := fields["checksum_source"]; !strings.HasPrefix(c.Value, "https://") {
			return at(c, "checksum_source for "+a+" is not https://")
		}
		su, hasURL := fields["signature_url"]
		ss, hasSum := fields["signature_sha256"]
		if !signed {
			if hasURL {
				return at(su, "signature_url without pgp_key")
			}
			if hasSum {
				return at(ss, "signature_sha256 without pgp_key")
			}
			continue
		}
		if !hasURL {
			return missing("signature_url for " + a)
		}
		if !hasSum {
			return missing("signature_sha256 for " + a)
		}
		if !strings.HasPrefix(su.Value, "https://") || !strings.Contains(su.Value, ver) {
			return at(su, "signature_url for "+a+" is not https:// or lacks the version "+ver)
		}
		if !hex64RE.MatchString(ss.Value) {
			return at(ss, "signature_sha256 for "+a+" is not 64 lowercase hex")
		}
	}
	return 0, ""
}

func isDir(root, rel string) bool {
	info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel)))
	return err == nil && info.IsDir()
}

func isFile(root, rel string) bool {
	if scan.Symlinked(root, rel) {
		return false
	}
	info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel)))
	return err == nil && info.Mode().IsRegular()
}

// occurrence returns the entry's occurrence, dated by released at its line. A GitHub release source needs
// released on or after GitHub's published_at.
func (t *Tool) occurrence(path string) pin.Occurrence {
	released := t.Fields["released"]
	p := t.Name + "@" + t.Fields["version"].Value
	o := pin.Occurrence{Kind: pin.Tool, Pin: p, Path: path, Line: released.Line, Dated: true, Date: released.Value}
	if m := githubRE.FindStringSubmatch(t.Fields["source"].Value); m != nil {
		owner, repo, tag := m[1], m[2], m[3]
		o.Facts = func(src meta.Source) pin.Result {
			f, err := src.Tool(p, owner, repo, tag)
			if err != nil {
				return pin.Result{Rule: "metadata", Detail: err.Error()}
			}
			if f.Published > released.Value {
				return pin.Result{Rule: "tool-pin", Detail: fmt.Sprintf("released %s is before GitHub's published_at %s", released.Value, f.Published)}
			}
			return pin.Result{}
		}
	}
	return o
}
