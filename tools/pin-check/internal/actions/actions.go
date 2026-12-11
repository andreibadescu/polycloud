// Package actions reads the uses: lines of workflows and action files (plan 3.5): every action is pinned by a full
// commit SHA with a version comment, and a local action stays inside the root.
package actions

import (
	"regexp"
	"strings"

	"github.com/andreibadescu/polycloud/tools/pin-check/internal/meta"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/pin"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/report"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/scan"
)

var (
	// usesWordRE finds the word uses, as a key, outside a uses: line: a quoted key or flow style.
	usesWordRE = regexp.MustCompile(`(^|[ \t{,"'])uses["']?:`)
	remoteRE   = regexp.MustCompile(`^([A-Za-z0-9_.-]+)/([A-Za-z0-9_.-]+)((?:/[^@ \t]*)?)@([^@ \t]+)$`)
	shaRE      = regexp.MustCompile(`^[0-9a-f]{40}$`)
	commentRE  = regexp.MustCompile(`^# ([A-Za-z0-9._/+-]+)$`)
)

// Read reads one workflow or action file. root resolves local actions.
func Read(f scan.File, root string) ([]pin.Occurrence, []report.Finding) {
	var occs []pin.Occurrence
	var finds []report.Finding
	add := func(n int, rule, p, detail string) {
		finds = append(finds, report.Finding{Path: f.Rel, Line: n, Rule: rule, Pin: p, Detail: detail})
	}
	for i, line := range f.Lines() {
		n := i + 1
		text := strings.TrimLeft(line, " \t")
		if strings.HasPrefix(text, "#") {
			continue
		}
		rest, ok := strings.CutPrefix(strings.TrimPrefix(text, "- "), "uses:")
		if !ok {
			if usesWordRE.MatchString(line) {
				add(n, "unreadable", "-", "a uses key that isn't a plain uses: line (a quoted key or flow style)")
			}
			continue
		}
		if strings.Contains(line, "${{") {
			add(n, "unreadable", "-", "an expression in a uses: line")
			continue
		}
		v, comment, ok := split(rest)
		if !ok {
			add(n, "unreadable", "-", "a uses: line whose value pin-check can't read")
			continue
		}
		switch {
		case strings.HasPrefix(strings.ToLower(v), "docker://"):
			// an image reference, read by the images reader
		case strings.HasPrefix(v, "./") || strings.HasPrefix(v, "$/") || v == "." || v == "$":
			p := strings.TrimPrefix(strings.TrimPrefix(v, "$"), ".")
			p = strings.TrimPrefix(p, "/")
			if p == "" {
				p = "."
			}
			clean, problem := scan.Inside(p)
			if problem == "" && scan.Symlinked(root, clean) {
				problem = "passes through a symlink"
			}
			if problem != "" {
				add(n, "action-sha", v, "the local action's path "+problem+", where pin-check never reads it")
			}
		default:
			m := remoteRE.FindStringSubmatch(v)
			if m == nil {
				add(n, "action-sha", v, "not <owner>/<repo>@<commit>, ./<path> or docker://<image>")
				continue
			}
			owner, repo, ref := m[1], m[2], m[4]
			p := owner + "/" + repo + "@" + ref
			if !shaRE.MatchString(ref) {
				add(n, "action-sha", p, "not pinned to a full commit SHA")
				continue
			}
			cm := commentRE.FindStringSubmatch(comment)
			if cm == nil {
				add(n, "action-sha", p, `no version comment "# <tag>" ending the line`)
				continue
			}
			occs = append(occs, occurrence(f.Rel, n, owner, repo, ref, cm[1]))
		}
	}
	return occs, finds
}

// split reads the value of a uses: line, bare or in matching quotes, and the trailing comment, if any.
func split(rest string) (value, comment string, ok bool) {
	if rest == "" || (rest[0] != ' ' && rest[0] != '\t') {
		return "", "", false
	}
	s := strings.TrimLeft(rest, " \t")
	if s == "" {
		return "", "", false
	}
	var tail string
	if s[0] == '"' || s[0] == '\'' {
		end := strings.IndexByte(s[1:], s[0])
		if end < 0 {
			return "", "", false
		}
		value, tail = s[1:end+1], s[end+2:]
		if strings.ContainsAny(value, `"'\`) {
			return "", "", false
		}
	} else {
		end := strings.IndexAny(s, " \t")
		if end < 0 {
			return s, "", true
		}
		value, tail = s[:end], s[end:]
	}
	if tail == "" {
		return value, "", true
	}
	if tail[0] != ' ' && tail[0] != '\t' {
		return "", "", false
	}
	tail = strings.TrimLeft(tail, " \t")
	if tail != "" && !strings.HasPrefix(tail, "#") {
		return "", "", false
	}
	return value, tail, true
}

// occurrence returns an action's occurrence: its tag must resolve to the commit in its own repository, and its date
// is the release date the facts give.
func occurrence(path string, line int, owner, repo, sha, tag string) pin.Occurrence {
	return pin.Occurrence{
		Kind: pin.Action, Pin: owner + "/" + repo + "@" + sha, Path: path, Line: line,
		Value: tag, ValueName: "tag", Rule: "action-sha",
		Dated: true, Ecosystem: "actions", Package: owner + "/" + repo,
		Facts: func(src meta.Source) pin.Result {
			a, err := src.Action(owner, repo, sha, tag)
			if err != nil {
				return pin.Result{Rule: "metadata", Detail: err.Error()}
			}
			if a.Tag != tag {
				return pin.Result{Rule: "action-sha", Detail: "tag " + tag + " doesn't resolve to this commit in " + owner + "/" + repo}
			}
			return pin.Result{Date: a.Released}
		},
	}
}
