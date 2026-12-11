// Package meta gives pin-check its release facts (plan 3.12): in recorded mode from a JSON file, and in live mode
// from the servers that recorded each release. Every source answers the same questions, keyed by pin.
package meta

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"

	"github.com/andreibadescu/polycloud/tools/pin-check/internal/age"
)

// Action holds an action's release facts: the tag the source resolves to the pinned commit ("" if the tag asked
// for doesn't resolve to it), and the release date.
type Action struct {
	Tag      string
	Released string
}

// Image holds an image digest's facts: whether it is a multi-arch index, its platforms as os/architecture, and the
// newest created date of its platform configs ("" if none).
type Image struct {
	Index     bool
	Platforms []string
	Created   string
}

// Tool holds the published date of a pins.yaml tool's GitHub release.
type Tool struct {
	Published string
}

// Go holds a Go module version's release date and its go.sum lines (none if unknown).
type Go struct {
	Released string
	GoSum    []string
}

// Release holds the release date of Terraform or of a provider version.
type Release struct {
	Released string
}

// Package names the software an advisory covers.
type Package struct {
	Ecosystem string
	Name      string
}

// Advisory holds a GitHub advisory's facts.
type Advisory struct {
	Severity  string
	Withdrawn bool
	Packages  []Package
}

// Source answers the release facts. An error fails the pin's metadata check with the error as its detail.
type Source interface {
	Action(owner, repo, sha, tag string) (Action, error)
	Image(pin string) (Image, error)
	Tool(pin, owner, repo, tag string) (Tool, error)
	Go(module, version string) (Go, error)
	Terraform(version string) (Release, error)
	Provider(pin string) (Release, error)
	Advisory(id string) (Advisory, error)
}

// ErrNotRecorded is the error for a pin the recorded metadata lacks.
var ErrNotRecorded = errors.New("not in the recorded metadata")

type recAction struct {
	Tag      string `json:"tag"`
	Released string `json:"released"`
}

type recImage struct {
	Platforms []string `json:"platforms"`
	Created   string   `json:"created"`
}

type recTool struct {
	Published string `json:"published"`
}

type recGo struct {
	Released string   `json:"released"`
	GoSum    []string `json:"gosum"`
}

type recRelease struct {
	Released string `json:"released"`
}

type recPackage struct {
	Ecosystem string `json:"ecosystem"`
	Name      string `json:"name"`
}

type recAdvisory struct {
	Severity  string       `json:"severity"`
	Withdrawn bool         `json:"withdrawn"`
	Packages  []recPackage `json:"packages"`
}

// Recorded is the recorded mode's source, read from one JSON file.
type Recorded struct {
	Actions    map[string]recAction   `json:"actions"`
	Images     map[string]recImage    `json:"images"`
	Tools      map[string]recTool     `json:"tools"`
	GoModules  map[string]recGo       `json:"go"`
	Terraforms map[string]recRelease  `json:"terraform"`
	Providers  map[string]recRelease  `json:"providers"`
	Advisories map[string]recAdvisory `json:"advisories"`
}

var (
	platformRE = regexp.MustCompile(`^[a-z0-9]+/[a-z0-9_]+$`)
	severities = map[string]bool{"critical": true, "high": true, "medium": true, "low": true, "unknown": true}
)

// LoadRecorded reads a metadata file strictly: an unknown field, a second JSON value or a malformed fact is an
// error.
func LoadRecorded(path string) (*Recorded, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseRecorded(data)
}

// ParseRecorded decodes recorded metadata strictly, as LoadRecorded does.
func ParseRecorded(data []byte) (*Recorded, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	r := &Recorded{}
	if err := dec.Decode(r); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("more than one JSON value")
	}
	return r, r.validate()
}

func (r *Recorded) validate() error {
	date := func(where, d string) error {
		if !age.Valid(d) {
			return fmt.Errorf("%s: %q is not a YYYY-MM-DD date", where, d)
		}
		return nil
	}
	for k, a := range r.Actions {
		if a.Tag == "" {
			return fmt.Errorf("actions %s: no tag", k)
		}
		if err := date("actions "+k, a.Released); err != nil {
			return err
		}
	}
	for k, i := range r.Images {
		for _, p := range i.Platforms {
			if !platformRE.MatchString(p) {
				return fmt.Errorf("images %s: platform %q is not os/architecture", k, p)
			}
		}
		if i.Created != "" {
			if err := date("images "+k, i.Created); err != nil {
				return err
			}
		}
	}
	for k, t := range r.Tools {
		if err := date("tools "+k, t.Published); err != nil {
			return err
		}
	}
	for k, g := range r.GoModules {
		if err := date("go "+k, g.Released); err != nil {
			return err
		}
	}
	for k, t := range r.Terraforms {
		if err := date("terraform "+k, t.Released); err != nil {
			return err
		}
	}
	for k, p := range r.Providers {
		if err := date("providers "+k, p.Released); err != nil {
			return err
		}
	}
	for k, a := range r.Advisories {
		if !severities[a.Severity] {
			return fmt.Errorf("advisories %s: severity %q", k, a.Severity)
		}
		for _, p := range a.Packages {
			if p.Ecosystem == "" || p.Name == "" {
				return fmt.Errorf("advisories %s: a package without ecosystem or name", k)
			}
		}
	}
	return nil
}

// Action returns the recorded facts of <owner>/<repo>@<sha>. The tag is the recorded one only if it is the tag
// asked for.
func (r *Recorded) Action(owner, repo, sha, tag string) (Action, error) {
	a, ok := r.Actions[owner+"/"+repo+"@"+sha]
	if !ok {
		return Action{}, ErrNotRecorded
	}
	out := Action{Released: a.Released}
	if a.Tag == tag {
		out.Tag = tag
	}
	return out, nil
}

// Image returns the recorded facts of an image pin. A recorded image is an index.
func (r *Recorded) Image(pin string) (Image, error) {
	i, ok := r.Images[pin]
	if !ok {
		return Image{}, ErrNotRecorded
	}
	return Image{Index: true, Platforms: append([]string(nil), i.Platforms...), Created: i.Created}, nil
}

// Tool returns the recorded published date of a tool pin.
func (r *Recorded) Tool(pin, owner, repo, tag string) (Tool, error) {
	t, ok := r.Tools[pin]
	if !ok {
		return Tool{}, ErrNotRecorded
	}
	return Tool(t), nil
}

// Go returns the recorded facts of a module version.
func (r *Recorded) Go(module, version string) (Go, error) {
	g, ok := r.GoModules[module+"@"+version]
	if !ok {
		return Go{}, ErrNotRecorded
	}
	return Go{Released: g.Released, GoSum: append([]string(nil), g.GoSum...)}, nil
}

// Terraform returns the recorded release date of a Terraform version.
func (r *Recorded) Terraform(version string) (Release, error) {
	t, ok := r.Terraforms["terraform@"+version]
	if !ok {
		return Release{}, ErrNotRecorded
	}
	return Release(t), nil
}

// Provider returns the recorded release date of a provider pin.
func (r *Recorded) Provider(pin string) (Release, error) {
	p, ok := r.Providers[pin]
	if !ok {
		return Release{}, ErrNotRecorded
	}
	return Release(p), nil
}

// Advisory returns the recorded facts of a GHSA.
func (r *Recorded) Advisory(id string) (Advisory, error) {
	a, ok := r.Advisories[id]
	if !ok {
		return Advisory{}, ErrNotRecorded
	}
	out := Advisory{Severity: a.Severity, Withdrawn: a.Withdrawn}
	for _, p := range a.Packages {
		out.Packages = append(out.Packages, Package(p))
	}
	return out, nil
}
