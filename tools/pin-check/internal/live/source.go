package live

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/andreibadescu/polycloud/tools/pin-check/internal/age"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/meta"
)

// githubAPIVersion is the REST API version every GitHub API request asks for.
const githubAPIVersion = "2026-03-10"

var (
	nameRE = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
	shaRE  = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

// Source is live mode's source of release facts. Lookups are deduplicated per run and made one at a time.
type Source struct {
	c     *Client
	today string
	cache map[string]cached

	boundarySet bool
	boundary    int64
	boundaryErr error
}

type cached struct {
	v   any
	err error
}

// New returns the live source for a run on the UTC date today (YYYY-MM-DD).
func New(o Options, today string) *Source {
	return &Source{c: NewClient(o), today: today, cache: map[string]cached{}}
}

// Network reports whether lookups stopped because they failed to connect, how many had connected before, and how
// many failed in a row (plan 3.3).
func (s *Source) Network() (down bool, connected, failed int) {
	return s.c.Network()
}

// memo runs f once per key and run, failures included.
func memo[T any](s *Source, key string, f func() (T, error)) (T, error) {
	if c, ok := s.cache[key]; ok {
		v, _ := c.v.(T)
		return v, c.err
	}
	v, err := f()
	s.cache[key] = cached{v: v, err: err}
	return v, err
}

// getJSON fetches a JSON document: 404 and 410 give notFound when it is set, any other status but 200 fails.
func (s *Source) getJSON(u string, header http.Header, notFound string, v any) error {
	r, err := s.c.Get(u, header)
	if err != nil {
		return err
	}
	if notFound != "" && (r.Status == http.StatusNotFound || r.Status == http.StatusGone) {
		return errors.New(notFound)
	}
	if r.Status != http.StatusOK {
		return fmt.Errorf("GET %s: HTTP %d", u, r.Status)
	}
	if err := json.Unmarshal(r.Body, v); err != nil {
		return fmt.Errorf("GET %s: malformed JSON", u)
	}
	return nil
}

func githubHeader() http.Header {
	h := http.Header{}
	h.Set("Accept", "application/vnd.github+json")
	h.Set("X-GitHub-Api-Version", githubAPIVersion)
	return h
}

// dateOf gives the UTC date of a timestamp a server returned.
func dateOf(u, field, ts string) (string, error) {
	d, ok := age.DateOf(ts)
	if !ok {
		return "", fmt.Errorf("GET %s: %s isn't a timestamp", u, field)
	}
	return d, nil
}

func checkRepo(owner, repo string) error {
	if !nameRE.MatchString(owner) || !nameRE.MatchString(repo) {
		return fmt.Errorf("%s/%s isn't a GitHub repository name", owner, repo)
	}
	return nil
}

// Action resolves the tag in the action's own repository: only a tag that peels to the pinned commit counts. The
// date is the later of the GitHub release's published_at and the commit's committer date.
func (s *Source) Action(owner, repo, sha, tag string) (meta.Action, error) {
	return memo(s, "action "+owner+"/"+repo+"@"+sha+" "+tag, func() (meta.Action, error) {
		if err := checkRepo(owner, repo); err != nil {
			return meta.Action{}, err
		}
		tags, err := s.refs(owner, repo)
		if err != nil {
			return meta.Action{}, err
		}
		if tags[tag] != sha {
			return meta.Action{}, nil
		}
		published, err := s.release(owner, repo, tag)
		if err != nil {
			return meta.Action{}, err
		}
		committed, err := s.commitDate(owner, repo, sha)
		if err != nil {
			return meta.Action{}, err
		}
		return meta.Action{Tag: tag, Released: max(published, committed)}, nil
	})
}

// refs reads a repository's tags from its ref advertisement, each peeled to its commit if annotated.
func (s *Source) refs(owner, repo string) (map[string]string, error) {
	return memo(s, "refs "+owner+"/"+repo, func() (map[string]string, error) {
		u := "https://github.com/" + owner + "/" + repo + ".git/info/refs?service=git-upload-pack"
		r, err := s.c.Get(u, nil)
		if err != nil {
			return nil, err
		}
		if r.Status == http.StatusNotFound {
			return nil, fmt.Errorf("GET %s: HTTP 404, no such repository", u)
		}
		if r.Status != http.StatusOK {
			return nil, fmt.Errorf("GET %s: HTTP %d", u, r.Status)
		}
		ct, _, _ := strings.Cut(r.Header.Get("Content-Type"), ";")
		if strings.TrimSpace(ct) != "application/x-git-upload-pack-advertisement" {
			return nil, fmt.Errorf("GET %s: not a ref advertisement", u)
		}
		tags, ok := parseRefs(r.Body)
		if !ok {
			return nil, fmt.Errorf("GET %s: malformed ref advertisement", u)
		}
		return tags, nil
	})
}

// parseRefs reads a smart HTTP ref advertisement in pkt-line form: tag to commit, a tag's ^{} line overriding it.
func parseRefs(body []byte) (map[string]string, bool) {
	tags, peeled := map[string]string{}, map[string]string{}
	for rest := body; len(rest) > 0; {
		if len(rest) < 4 {
			return nil, false
		}
		n, err := strconv.ParseUint(string(rest[:4]), 16, 16)
		if err != nil {
			return nil, false
		}
		if n == 0 {
			rest = rest[4:]
			continue
		}
		if n < 4 || int(n) > len(rest) {
			return nil, false
		}
		line := strings.TrimSuffix(string(rest[4:n]), "\n")
		rest = rest[n:]
		if strings.HasPrefix(line, "# service=") {
			continue
		}
		line, _, _ = strings.Cut(line, "\x00")
		sha, name, ok := strings.Cut(line, " ")
		if !ok || !shaRE.MatchString(sha) {
			return nil, false
		}
		tag, isTag := strings.CutPrefix(name, "refs/tags/")
		if !isTag {
			continue
		}
		if t, ok := strings.CutSuffix(tag, "^{}"); ok {
			peeled[t] = sha
		} else {
			tags[tag] = sha
		}
	}
	for t, sha := range peeled {
		if _, ok := tags[t]; ok {
			tags[t] = sha
		}
	}
	return tags, true
}

// release gives the published_at date of the GitHub release of a tag.
func (s *Source) release(owner, repo, tag string) (string, error) {
	return memo(s, "release "+owner+"/"+repo+" "+tag, func() (string, error) {
		u := "https://api.github.com/repos/" + owner + "/" + repo + "/releases/tags/" + url.PathEscape(tag)
		var rel struct {
			TagName     string  `json:"tag_name"`
			PublishedAt *string `json:"published_at"`
		}
		if err := s.getJSON(u, githubHeader(), "no GitHub release for tag "+tag+" in "+owner+"/"+repo, &rel); err != nil {
			return "", err
		}
		if rel.TagName != tag || rel.PublishedAt == nil {
			return "", fmt.Errorf("GET %s: not a published release of tag %s", u, tag)
		}
		return dateOf(u, "published_at", *rel.PublishedAt)
	})
}

// commitDate gives a commit's committer date.
func (s *Source) commitDate(owner, repo, sha string) (string, error) {
	return memo(s, "commit "+owner+"/"+repo+"@"+sha, func() (string, error) {
		u := "https://api.github.com/repos/" + owner + "/" + repo + "/git/commits/" + sha
		var c struct {
			SHA       string `json:"sha"`
			Committer struct {
				Date string `json:"date"`
			} `json:"committer"`
		}
		if err := s.getJSON(u, githubHeader(), "", &c); err != nil {
			return "", err
		}
		if c.SHA != sha {
			return "", fmt.Errorf("GET %s: another commit in the answer", u)
		}
		return dateOf(u, "committer.date", c.Committer.Date)
	})
}

// Tool gives the published_at date of the GitHub release a pins.yaml source names.
func (s *Source) Tool(pin, owner, repo, tag string) (meta.Tool, error) {
	if err := checkRepo(owner, repo); err != nil {
		return meta.Tool{}, err
	}
	d, err := s.release(owner, repo, tag)
	if err != nil {
		return meta.Tool{}, err
	}
	return meta.Tool{Published: d}, nil
}

// Terraform gives the release date of a Terraform version from HashiCorp's release record.
func (s *Source) Terraform(version string) (meta.Release, error) {
	return memo(s, "terraform "+version, func() (meta.Release, error) {
		u := "https://api.releases.hashicorp.com/v1/releases/terraform/" + url.PathEscape(version)
		var rel struct {
			Version string `json:"version"`
			Created string `json:"timestamp_created"`
		}
		if err := s.getJSON(u, nil, "no HashiCorp release of terraform "+version, &rel); err != nil {
			return meta.Release{}, err
		}
		if rel.Version != version {
			return meta.Release{}, fmt.Errorf("GET %s: another version in the answer", u)
		}
		d, err := dateOf(u, "timestamp_created", rel.Created)
		return meta.Release{Released: d}, err
	})
}

// Provider gives a provider version's published_at date from the public Terraform registry.
func (s *Source) Provider(pin string) (meta.Release, error) {
	return memo(s, "provider "+pin, func() (meta.Release, error) {
		address, version, _ := strings.Cut(pin, "@")
		parts := strings.Split(address, "/")
		if len(parts) != 3 || parts[0] != "registry.terraform.io" {
			return meta.Release{}, fmt.Errorf("provider registry not supported: %s", parts[0])
		}
		u := "https://registry.terraform.io/v1/providers/" + url.PathEscape(parts[1]) + "/" + url.PathEscape(parts[2]) + "/" + url.PathEscape(version)
		var rel struct {
			Version     string `json:"version"`
			PublishedAt string `json:"published_at"`
		}
		if err := s.getJSON(u, nil, "no version "+version+" of "+address+" in the registry", &rel); err != nil {
			return meta.Release{}, err
		}
		if rel.Version != version {
			return meta.Release{}, fmt.Errorf("GET %s: another version in the answer", u)
		}
		d, err := dateOf(u, "published_at", rel.PublishedAt)
		return meta.Release{Released: d}, err
	})
}

var severities = map[string]bool{"critical": true, "high": true, "medium": true, "low": true, "unknown": true}

// Advisory gives a GitHub global advisory's severity, whether it is withdrawn, and the packages it names. An
// advisory missing from the global database fails.
func (s *Source) Advisory(id string) (meta.Advisory, error) {
	return memo(s, "advisory "+id, func() (meta.Advisory, error) {
		u := "https://api.github.com/advisories/" + url.PathEscape(id)
		var a struct {
			ID              string  `json:"ghsa_id"`
			Severity        string  `json:"severity"`
			WithdrawnAt     *string `json:"withdrawn_at"`
			Vulnerabilities []struct {
				Package *struct {
					Ecosystem string `json:"ecosystem"`
					Name      string `json:"name"`
				} `json:"package"`
			} `json:"vulnerabilities"`
		}
		if err := s.getJSON(u, githubHeader(), "not in GitHub's global advisory database", &a); err != nil {
			return meta.Advisory{}, err
		}
		if a.ID != id || !severities[a.Severity] {
			return meta.Advisory{}, fmt.Errorf("GET %s: not the advisory asked for, or an unknown severity", u)
		}
		out := meta.Advisory{Severity: a.Severity, Withdrawn: a.WithdrawnAt != nil && *a.WithdrawnAt != ""}
		for _, v := range a.Vulnerabilities {
			if v.Package != nil && v.Package.Ecosystem != "" && v.Package.Name != "" {
				out.Packages = append(out.Packages, meta.Package{Ecosystem: v.Package.Ecosystem, Name: v.Package.Name})
			}
		}
		return out, nil
	})
}
