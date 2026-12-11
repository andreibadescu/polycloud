package images

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/andreibadescu/polycloud/tools/pin-check/internal/pin"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/report"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/scan"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/yamlx"
)

// reader collects one file's occurrences and findings.
type reader struct {
	path  string
	occs  []pin.Occurrence
	finds []report.Finding
	hit   map[int]bool // lines with a finding
	pins  map[string]bool
}

func newReader(path string) *reader {
	return &reader{path: path, hit: map[int]bool{}, pins: map[string]bool{}}
}

func (r *reader) add(line int, rule, p, detail string) {
	r.finds = append(r.finds, report.Finding{Path: r.path, Line: line, Rule: rule, Pin: p, Detail: detail})
	r.hit[line] = true
	r.pins[fmt.Sprint(line, " ", p)] = true
}

func (r *reader) flagged(line int, p string) bool {
	return r.pins[fmt.Sprint(line, " ", p)]
}

// tokens returns the tokens that start at a recognised position (the line start, or after a blank, a quote, =, (
// or ,) with a valid <host>/. A token ends at a blank, a quote, ), , or the end of the line.
func tokens(s string) []string {
	var out []string
	for i := 0; i < len(s); i++ {
		if i > 0 && !strings.ContainsRune(" \t\"'=(,", rune(s[i-1])) {
			continue
		}
		j := i
		for j < len(s) && !strings.ContainsRune(" \t\"'),", rune(s[j])) {
			j++
		}
		if t := s[i:j]; t != "" && HostPrefix(t) {
			out = append(out, t)
		}
	}
	return out
}

// isRef reports whether a token is something rules 1, 2 and 4 look at: it holds $, or is a reference with a tag or
// a digest.
func isRef(t string) bool {
	if strings.Contains(t, "$") {
		return true
	}
	ref, ok := ParseRef(t)
	return ok && (ref.Tag != "" || ref.Digest != "")
}

// variableTokens applies rule 4: a token assembled from a variable can be neither pinned nor dated.
func (r *reader) variableTokens(n int, text string) {
	for _, t := range tokens(text) {
		if strings.Contains(t, "$") {
			r.add(n, "unreadable", t, "an image reference assembled from a variable can't be pinned or dated")
		}
	}
}

// refTokens applies rules 1 and 2 to every reference on the line except the pair's own pin.
func (r *reader) refTokens(n int, text, pairPin string) {
	for _, t := range tokens(text) {
		if strings.Contains(t, "$") || t == pairPin {
			continue
		}
		ref, ok := ParseRef(t)
		if !ok || (ref.Tag == "" && ref.Digest == "") {
			continue
		}
		if problem := RefProblem(ref); problem != "" {
			r.add(n, "image-digest", t, problem)
			continue
		}
		r.add(n, "image-comment", t, "a digest outside a pair: pin it as the whole value of a line directly under its comment line")
	}
}

// pair checks a pair's comment line (problem is set when none was found directly above) and, if it dates the pin,
// records the occurrence.
func (r *reader) pair(n int, ref Ref, c Comment, problem string) {
	p := ref.Pin()
	if problem == "" {
		problem = CommentProblem(ref, c)
	}
	if problem != "" {
		r.add(n, "image-comment", p, problem)
		return
	}
	if r.flagged(n, p) {
		return
	}
	r.occs = append(r.occs, NewOccurrence(r.path, n, ref, c))
}

// orphan applies rule 3 to a comment line whose next line holds no image.
func (r *reader) orphan(n int, c Comment) {
	r.add(n, "image-comment", "-", fmt.Sprintf("a comment line for %s with no pin on the next line", c.Repo))
}

// Above returns the image comment line directly above line i (0-based), which must start at the wanted column, or
// why there is none.
func Above(lines []string, i, indent int, form string) (Comment, string) {
	if i == 0 || !isComment(lines[i-1]) || strings.HasPrefix(lines[i-1], "\t") {
		return Comment{}, "no comment line " + form + " directly above"
	}
	c, ok := ParseComment(lines[i-1])
	switch {
	case !ok && LooksLikeComment(lines[i-1]):
		return Comment{}, "the comment line above isn't " + form
	case !ok:
		return Comment{}, "no comment line " + form + " directly above"
	case c.Indent != indent:
		return Comment{}, "the comment line above doesn't start in the column of this line"
	}
	return c, ""
}

func isComment(line string) bool {
	return strings.HasPrefix(strings.TrimLeft(line, " \t"), "#")
}

var makePairRE = regexp.MustCompile(`^([A-Z][A-Z0-9_]*)[ \t]*(?::=|\?=|=)[ \t]*(\S+)[ \t]*$`)

// ReadMake reads the Makefile or a make/*.mk fragment: a pair is a comment line in column 1 and
// <NAME> := <pin> (or =, ?=) directly below it.
func ReadMake(f scan.File) ([]pin.Occurrence, []report.Finding) {
	r := newReader(f.Rel)
	lines := f.Lines()
	for i, text := range lines {
		n := i + 1
		if isComment(text) {
			if c, ok := ParseComment(text); ok && c.Indent == 0 && c.Kind != Unpublished && !strings.HasPrefix(text, "\t") {
				if !makeBearing(lines, i+1) {
					r.orphan(n, c)
				}
			}
			continue
		}
		r.variableTokens(n, text)
		pairPin := ""
		if m := makePairRE.FindStringSubmatch(text); m != nil {
			if ref, ok := Canonical(m[2]); ok {
				pairPin = m[2]
				c, problem := Above(lines, i, 0, ReleasedForm)
				r.pair(n, ref, c, problem)
			}
		}
		r.refTokens(n, text, pairPin)
	}
	return r.occs, r.finds
}

func makeBearing(lines []string, i int) bool {
	if i >= len(lines) || isComment(lines[i]) {
		return false
	}
	for _, t := range tokens(lines[i]) {
		if isRef(t) {
			return true
		}
	}
	return false
}

// ReadYAML reads a workflow or an action file: pairs of a comment line and <key>: <pin>, uses: docker://<pin>, the
// image positions of plan 3.6, and every other image reference. root resolves an action's local Dockerfile path.
func ReadYAML(f scan.File, root string) ([]pin.Occurrence, []report.Finding) {
	r := newReader(f.Rel)
	action := f.Is(scan.ActionFile)
	texts := f.Lines()
	lines := yamlx.Parse(texts)
	bearing := make([]bool, len(lines)+2)
	type orphanCandidate struct {
		n int
		c Comment
	}
	var candidates []orphanCandidate
	for i, l := range lines {
		n := l.N
		if l.Indent < 0 {
			continue
		}
		if l.Comment {
			if c, ok := ParseComment(l.Text); ok && c.Kind != Unpublished {
				candidates = append(candidates, orphanCandidate{n, c})
			}
			continue
		}
		for _, t := range tokens(l.Text) {
			if isRef(t) {
				bearing[n] = true
			}
		}
		uses := l.Key == "uses"
		if uses && strings.Contains(l.Text, "${{") {
			bearing[n] = true
			continue // the actions reader reports it
		}
		if !uses {
			r.variableTokens(n, l.Text)
		}

		runsImage := action && yamlx.PathIs(l.Path, "runs", "image")
		position := runsImage ||
			yamlx.PathIs(l.Path, "jobs", "*", "container", "image") ||
			yamlx.PathIs(l.Path, "jobs", "*", "services", "*", "image") ||
			(yamlx.PathIs(l.Path, "jobs", "*", "container") && (l.Value != "" || l.Quoted))
		if position {
			bearing[n] = true
			if !r.hit[n] {
				r.position(n, l, runsImage, root)
			}
		}
		if yamlx.PathIs(l.Path, "jobs", "*", "container") && l.Value == "" && !l.Quoted {
			if scalar := r.blockContainer(lines, i); scalar > 0 {
				bearing[scalar] = true
			}
		}

		pairPin := ""
		docker := (uses || runsImage) && strings.HasPrefix(strings.ToLower(l.Value), "docker://")
		switch {
		case docker:
			bearing[n] = true
			rest := l.Value[len("docker://"):]
			switch {
			case !strings.HasPrefix(l.Value, "docker://"):
				r.add(n, "image-digest", rest, "docker:// must be lowercase")
			case strings.Contains(rest, "$"):
				r.add(n, "unreadable", rest, "an image reference assembled from a variable can't be pinned or dated")
			default:
				if ref, ok := Canonical(rest); ok {
					c, problem := Above(texts, i, l.Indent, ReleasedForm)
					r.pair(n, ref, c, problem)
				} else {
					r.add(n, "image-digest", rest, "not <repo>@sha256:<digest>")
				}
			}
		case l.Key != "" && !uses:
			if ref, ok := Canonical(l.Value); ok {
				bearing[n] = true
				pairPin = l.Value
				c, problem := Above(texts, i, l.Indent, ReleasedForm)
				r.pair(n, ref, c, problem)
			}
		}
		if !uses {
			r.refTokens(n, l.Text, pairPin)
		}
	}
	for _, c := range candidates {
		if !bearing[c.n+1] {
			r.orphan(c.n, c.c)
		}
	}
	return r.occs, r.finds
}

// position checks the value in an image position: a canonical pin in a workflow; in an action file's runs.image,
// docker://<canonical pin> (checked as a pair) or a local Dockerfile path.
func (r *reader) position(n int, l yamlx.Line, runsImage bool, root string) {
	v := l.Value
	if v == "" {
		r.add(n, "unreadable", "-", "an empty value in an image position")
		return
	}
	if !l.Quoted && strings.ContainsAny(v[:1], "[{*|>") {
		r.add(n, "unreadable", "-", "a flow collection, alias or block scalar in an image position")
		return
	}
	if !runsImage {
		if _, ok := Canonical(v); !ok {
			r.add(n, "image-digest", v, "not <repo>@sha256:<digest>")
		}
		return
	}
	if strings.HasPrefix(strings.ToLower(v), "docker://") {
		return // checked as a pair
	}
	if problem := localDockerfile(root, r.path, v); problem != "" {
		r.add(n, "image-digest", v, problem)
	}
}

// localDockerfile checks runs.image as a local path: relative, inside the root from the action file's directory
// with no testdata component, an existing regular file with no symlink on the way, named as a build file.
func localDockerfile(root, actionFile, v string) string {
	const neither = "neither docker://<pin> nor a local Dockerfile path"
	if strings.HasPrefix(v, "/") || strings.Contains(v, "://") || !scan.IsBuildFile(path.Base(v)) {
		return neither
	}
	clean, problem := scan.Inside(path.Join(path.Dir(actionFile), v))
	if problem != "" {
		return "the Dockerfile path " + problem
	}
	if scan.Symlinked(root, clean) {
		return "the Dockerfile path passes through a symlink"
	}
	info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(clean)))
	if err != nil || !info.Mode().IsRegular() {
		return "no Dockerfile at " + clean
	}
	return ""
}

var lockRE = regexp.MustCompile(`^POLYCLOUD_[A-Z0-9_]+_IMAGE :=(?: (.*))?$`)

// ReadLock reads containers/images.lock: only built and not-published-yet comment lines, each followed by its
// POLYCLOUD_<NAME>_IMAGE := line, with a canonical pin of an own image or nothing. Anything else fails
// image-comment.
func ReadLock(f scan.File) ([]pin.Occurrence, []report.Finding) {
	r := newReader(f.Rel)
	lines := f.Lines()
	isLockLine := func(i int) bool { return i < len(lines) && lockRE.MatchString(lines[i]) }
	for i, text := range lines {
		n := i + 1
		if c, ok := ParseComment(text); ok && c.Indent == 0 && c.Kind != Released {
			switch {
			case c.Kind == Built && !Own(c.Repo):
				r.add(n, "image-comment", "-", `"built" is only for `+OwnPrefix+`* images`)
			case !isLockLine(i + 1):
				r.orphan(n, c)
			}
			continue
		}
		m := lockRE.FindStringSubmatch(text)
		if m == nil {
			r.add(n, "image-comment", "-", "not a line of containers/images.lock: a built or not-published-yet comment line, or POLYCLOUD_<NAME>_IMAGE :=")
			continue
		}
		c, problem := Above(lines, i, 0, BuiltForm)
		v := m[1]
		if v == "" {
			if problem != "" || c.Kind != Unpublished {
				r.add(n, "image-comment", "-", `an empty value needs "# <repo>: not published yet" directly above`)
			}
			continue
		}
		ref, canonical := Canonical(v)
		if !canonical || !Own(ref.Repo) {
			r.add(n, "image-comment", v, "not a canonical pin of an "+OwnPrefix+"* image")
			continue
		}
		if problem == "" && c.Kind == Released {
			problem = "the comment line above isn't " + BuiltForm
		}
		r.pair(n, ref, c, problem)
	}
	return r.occs, r.finds
}

// blockContainer checks a block-form jobs.<job>.container:, empty on its line (owner-decisions-1 item 7). Its
// indented lines must be a mapping with an image: key, which is checked as an image position of its own. An indented
// scalar or a mapping with no image: key fails image-digest, and nothing indented is an empty value. It returns the
// line of a scalar it reported, or 0.
func (r *reader) blockContainer(lines []yamlx.Line, i int) int {
	l := lines[i]
	first, image := -1, false
	for j := i + 1; j < len(lines); j++ {
		m := lines[j]
		if m.Indent < 0 || m.Comment {
			continue
		}
		if m.Indent <= l.Indent {
			break
		}
		if first < 0 {
			first = j
		}
		image = image || yamlx.PathIs(m.Path, "jobs", "*", "container", "image")
	}
	switch {
	case first < 0:
		r.add(l.N, "unreadable", "-", "an empty value in an image position")
	case lines[first].Key == "":
		m := lines[first]
		v, quoted := yamlx.Value(strings.TrimLeft(m.Text, " \t"))
		switch {
		case !quoted && strings.ContainsAny(v[:1], "[{*|>"):
			r.add(m.N, "unreadable", "-", "a flow collection, alias or block scalar in an image position")
		case !quoted && (v == "-" || strings.HasPrefix(v, "- ")):
			r.add(m.N, "image-digest", "-", "a block-form container holding a sequence, not an image: key with <repo>@sha256:<digest>")
		default:
			r.add(m.N, "image-digest", v, "a block-form container holding a scalar, not an image: key with <repo>@sha256:<digest>")
		}
		return m.N
	case !image:
		r.add(l.N, "image-digest", "-", "a block-form container with no image: key")
	}
	return 0
}
