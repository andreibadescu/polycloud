// Package images reads image references and their comment lines (plan 3.6) in make files, workflows, action files
// and containers/images.lock, and gives every pinned image an occurrence for the engine.
package images

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/andreibadescu/polycloud/tools/pin-check/internal/age"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/meta"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/pin"
)

// OwnPrefix starts the repository of every image the project builds (dev-images 3.10).
const OwnPrefix = "ghcr.io/andreibadescu/polycloud-"

var (
	hostRE      = regexp.MustCompile(`^[a-z0-9-]+(\.[a-z0-9-]+)+(:[0-9]+)?$`)
	componentRE = regexp.MustCompile(`^[a-z0-9]+([._-][a-z0-9]+)*$`)
	tagRE       = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$`)
	hex64RE     = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// Ref is an image reference: <repo>[:<tag>][@sha256:<digest>], where <repo> is <host>/<path>.
type Ref struct {
	Repo   string
	Host   string
	Tag    string
	Digest string // 64 lowercase hex, without sha256:
}

// HostPrefix reports whether s begins with a valid <host>/.
func HostPrefix(s string) bool {
	i := strings.IndexByte(s, '/')
	return i > 0 && hostRE.MatchString(s[:i])
}

// ValidRepo reports whether s is <host>/<path>.
func ValidRepo(s string) bool {
	i := strings.IndexByte(s, '/')
	if i <= 0 || !hostRE.MatchString(s[:i]) {
		return false
	}
	for _, c := range strings.Split(s[i+1:], "/") {
		if !componentRE.MatchString(c) {
			return false
		}
	}
	return true
}

// ParseRef reads s as exactly <repo>[:<tag>][@sha256:<64 hex>]. Anything else, such as a digest that isn't 64
// hex or trailing text, isn't a reference.
func ParseRef(s string) (Ref, bool) {
	var r Ref
	rest := s
	if at := strings.IndexByte(s, '@'); at >= 0 {
		d := s[at+1:]
		if !strings.HasPrefix(d, "sha256:") || !hex64RE.MatchString(d[len("sha256:"):]) {
			return Ref{}, false
		}
		r.Digest = d[len("sha256:"):]
		rest = s[:at]
	}
	slash := strings.IndexByte(rest, '/')
	if slash <= 0 {
		return Ref{}, false
	}
	name := rest
	if c := strings.LastIndexByte(rest, ':'); c > slash {
		r.Tag = rest[c+1:]
		name = rest[:c]
		if !tagRE.MatchString(r.Tag) {
			return Ref{}, false
		}
	}
	if !ValidRepo(name) {
		return Ref{}, false
	}
	r.Repo = name
	r.Host = name[:slash]
	return r, true
}

// FullPath reports whether a reference names Docker Hub images with their full path: docker.io needs at least two
// path components, docker.io/library/<name> for an official image.
func (r Ref) FullPath() bool {
	return r.Host != "docker.io" || strings.Count(r.Repo, "/") >= 2
}

// Canonical reports whether the reference is a canonical pin: <repo>@sha256:<64 hex>, with no tag.
func (r Ref) Canonical() bool {
	return r.Digest != "" && r.Tag == "" && r.FullPath()
}

// Pin returns <repo>@sha256:<digest>.
func (r Ref) Pin() string {
	return r.Repo + "@sha256:" + r.Digest
}

// Own reports whether the repository is one of the project's own images.
func Own(repo string) bool {
	return strings.HasPrefix(repo, OwnPrefix)
}

// Canonical parses s and reports whether it is a canonical pin.
func Canonical(s string) (Ref, bool) {
	r, ok := ParseRef(s)
	return r, ok && r.Canonical()
}

// RefProblem says why a reference with a tag or a digest isn't a canonical pin, or "" if it is one.
func RefProblem(r Ref) string {
	switch {
	case r.Digest != "" && r.Tag != "":
		return "both a tag and a digest; pin <repo>@sha256:<digest> and put the tag in the comment line"
	case r.Digest == "":
		return "a tag without a digest; pin <repo>@sha256:<digest>"
	case !r.FullPath():
		return "docker.io needs the full path, docker.io/library/<name> for an official image"
	}
	return ""
}

// Comment kinds.
const (
	Released    = "released"
	Built       = "built"
	Unpublished = "not published yet"
)

// Comment is an image comment line.
type Comment struct {
	Indent int
	Repo   string
	Tag    string
	Kind   string
	Date   string
	Commit string
}

var (
	releasedRE    = regexp.MustCompile(`^# (\S+):(\S+) released (\S+)$`)
	builtRE       = regexp.MustCompile(`^# (\S+):(\S+) built (\S+) from ([0-9a-f]{40})$`)
	unpublishedRE = regexp.MustCompile(`^# (\S+): not published yet$`)
)

// ParseComment reads an image comment line, with any indentation: "# <repo>:<tag> released <YYYY-MM-DD>",
// "# <repo>:<tag> built <YYYY-MM-DD> from <40 hex>" or "# <repo>: not published yet".
func ParseComment(line string) (Comment, bool) {
	text := strings.TrimLeft(line, " ")
	c := Comment{Indent: len(line) - len(text)}
	if m := releasedRE.FindStringSubmatch(text); m != nil {
		c.Repo, c.Tag, c.Kind, c.Date = m[1], m[2], Released, m[3]
	} else if m := builtRE.FindStringSubmatch(text); m != nil {
		c.Repo, c.Tag, c.Kind, c.Date, c.Commit = m[1], m[2], Built, m[3], m[4]
	} else if m := unpublishedRE.FindStringSubmatch(text); m != nil {
		c.Repo, c.Kind = m[1], Unpublished
		return c, ValidRepo(c.Repo)
	} else {
		return Comment{}, false
	}
	return c, ValidRepo(c.Repo) && tagRE.MatchString(c.Tag) && age.Valid(c.Date)
}

// LooksLikeComment reports whether a comment line seems meant as an image comment line: "# " and a <host>/.
func LooksLikeComment(line string) bool {
	text := strings.TrimLeft(line, " \t")
	return strings.HasPrefix(text, "# ") && HostPrefix(text[2:])
}

// The comment line forms a pin needs, for details.
const (
	ReleasedForm = `"# <repo>:<tag> released <YYYY-MM-DD>"`
	BuiltForm    = `"# <repo>:<tag> built <YYYY-MM-DD> from <commit>"`
)

// CommentProblem says why a comment line found directly above a pin doesn't date it, or "" if it does.
func CommentProblem(r Ref, c Comment) string {
	switch {
	case c.Kind == Unpublished:
		return `"not published yet" above a pin`
	case c.Repo != r.Repo:
		return fmt.Sprintf("the comment line above names %s, not %s", c.Repo, r.Repo)
	case c.Kind == Built && !Own(r.Repo):
		return `"built" is only for ` + OwnPrefix + `* images, so it can't skip the age`
	}
	return ""
}

// NewOccurrence returns the occurrence of a canonical pin dated by its comment line. A released pin has an age;
// a built one, the project's own, has none. The facts check that the digest is an index for linux/amd64 and
// linux/arm64 and, for a released pin, that no platform config was created after the comment date.
func NewOccurrence(path string, line int, r Ref, c Comment) pin.Occurrence {
	p := r.Pin()
	released := c.Kind == Released
	o := pin.Occurrence{
		Kind: pin.Image, Pin: p, Path: path, Line: line,
		Value: c.Kind + " " + c.Date, ValueName: "comment", Rule: "image-comment",
		Dated: released,
	}
	if released {
		o.Date = c.Date
	}
	o.Facts = func(src meta.Source) pin.Result {
		f, err := src.Image(p)
		if err != nil {
			return pin.Result{Rule: "metadata", Detail: err.Error()}
		}
		if !f.Index {
			return pin.Result{Rule: "image-digest", Detail: "not a multi-arch index"}
		}
		amd, arm := false, false
		for _, pl := range f.Platforms {
			amd = amd || pl == "linux/amd64"
			arm = arm || pl == "linux/arm64"
		}
		if !amd || !arm {
			listed := "no platform"
			if len(f.Platforms) > 0 {
				listed = strings.Join(f.Platforms, ", ")
			}
			return pin.Result{Rule: "image-digest", Detail: "the index lists " + listed + ", not both linux/amd64 and linux/arm64"}
		}
		if released && f.Created >= "2000-01-01" && f.Created > c.Date {
			return pin.Result{Rule: "image-comment", Detail: fmt.Sprintf("a platform config was created %s, after the comment date %s", f.Created, c.Date)}
		}
		return pin.Result{}
	}
	return o
}
