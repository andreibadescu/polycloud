package live

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/andreibadescu/polycloud/tools/pin-check/internal/age"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/meta"
)

const (
	// indexSamples is how many index entries date the first-seen boundary, of which at least minSamples must look
	// up.
	indexSamples = 9
	minSamples   = 5
)

// Go gives a module version's facts from the Go proxy and checksum database. It is young when the checksum
// database first saw it at or after T, 00:00 UTC of today minus 6 days (its record number at or above the
// boundary), or when its .info date isn't 7 days old. A version first seen at or after T is dated T's day, the
// earliest it can be, so its age fails.
func (s *Source) Go(module, version string) (meta.Go, error) {
	return memo(s, "go "+module+"@"+version, func() (meta.Go, error) {
		record, sums, err := s.lookup(module, version)
		if err != nil {
			return meta.Go{}, err
		}
		released, err := s.info(module, version)
		if err != nil {
			return meta.Go{}, err
		}
		boundary, err := s.goBoundary()
		if err != nil {
			return meta.Go{}, err
		}
		if record >= boundary {
			released = max(released, s.since().Format("2006-01-02"))
		}
		return meta.Go{Released: released, GoSum: sums}, nil
	})
}

// since is T: 00:00 UTC of today minus 6 days.
func (s *Source) since() time.Time {
	t, _ := age.Parse(s.today)
	return t.AddDate(0, 0, -(age.Days - 1))
}

// escapePath case-encodes a module path or version for the proxy and the checksum database.
func escapePath(p string) string {
	var b strings.Builder
	for _, r := range p {
		if 'A' <= r && r <= 'Z' {
			b.WriteByte('!')
			b.WriteRune(r + 'a' - 'A')
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// lookup gives a module version's record number in the checksum database and its go.sum lines. A refused lookup
// means the version isn't public.
func (s *Source) lookup(module, version string) (int64, []string, error) {
	type rec struct {
		n    int64
		sums []string
	}
	r, err := memo(s, "lookup "+module+"@"+version, func() (rec, error) {
		u := "https://sum.golang.org/lookup/" + escapePath(module) + "@" + escapePath(version)
		resp, err := s.c.Get(u, nil)
		if err != nil {
			return rec{}, err
		}
		if resp.Status == http.StatusNotFound || resp.Status == http.StatusGone {
			return rec{}, fmt.Errorf("%s@%s isn't in Go's checksum database: not public", module, version)
		}
		if resp.Status != http.StatusOK {
			return rec{}, fmt.Errorf("GET %s: HTTP %d", u, resp.Status)
		}
		n, sums, ok := parseLookup(resp.Body, module, version)
		if !ok {
			return rec{}, fmt.Errorf("GET %s: malformed lookup answer", u)
		}
		return rec{n: n, sums: sums}, nil
	})
	return r.n, r.sums, err
}

// parseLookup reads a lookup answer: the record number, then the go.sum lines of that version, then a blank line.
func parseLookup(body []byte, module, version string) (int64, []string, bool) {
	sc := bufio.NewScanner(bytes.NewReader(body))
	if !sc.Scan() {
		return 0, nil, false
	}
	n, err := strconv.ParseInt(sc.Text(), 10, 64)
	if err != nil || n < 0 {
		return 0, nil, false
	}
	var sums []string
	for sc.Scan() && sc.Text() != "" {
		f := strings.Fields(sc.Text())
		if len(f) != 3 || f[0] != module || (f[1] != version && f[1] != version+"/go.mod") || !strings.HasPrefix(f[2], "h1:") {
			return 0, nil, false
		}
		sums = append(sums, strings.Join(f, " "))
	}
	return n, sums, len(sums) > 0
}

// info gives the date of a module version's .info Time on the proxy.
func (s *Source) info(module, version string) (string, error) {
	return memo(s, "info "+module+"@"+version, func() (string, error) {
		u := "https://proxy.golang.org/" + escapePath(module) + "/@v/" + escapePath(version) + ".info"
		var i struct {
			Version string `json:"Version"`
			Time    string `json:"Time"`
		}
		if err := s.getJSON(u, nil, module+"@"+version+" isn't on proxy.golang.org: not public", &i); err != nil {
			return "", err
		}
		if i.Version != version {
			return "", fmt.Errorf("GET %s: another version in the answer", u)
		}
		return dateOf(u, "Time", i.Time)
	})
}

// goBoundary is the record number from which a version counts as first seen at or after T, computed once per run:
// the lower median of the record numbers of 9 entries spread over one index page from T.
func (s *Source) goBoundary() (int64, error) {
	if !s.boundarySet {
		s.boundarySet = true
		s.boundary, s.boundaryErr = s.computeBoundary()
		if s.boundaryErr != nil {
			s.boundaryErr = errors.New("Go's first-seen boundary: " + s.boundaryErr.Error())
		}
	}
	return s.boundary, s.boundaryErr
}

func (s *Source) computeBoundary() (int64, error) {
	t := s.since()
	u := "https://index.golang.org/index?since=" + url.QueryEscape(t.Format(time.RFC3339)) + "&limit=2000"
	r, err := s.c.Get(u, nil)
	if err != nil {
		return 0, err
	}
	if r.Status != http.StatusOK {
		return 0, fmt.Errorf("GET %s: HTTP %d", u, r.Status)
	}
	type entry struct {
		Path    string `json:"Path"`
		Version string `json:"Version"`
	}
	var entries []entry
	for _, line := range strings.Split(string(r.Body), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var e entry
		if err := json.Unmarshal([]byte(line), &e); err != nil || e.Path == "" || e.Version == "" {
			return 0, fmt.Errorf("GET %s: malformed index entry", u)
		}
		entries = append(entries, e)
	}
	n := len(entries)
	if n < indexSamples {
		return 0, fmt.Errorf("the index gave %d entries since %s, fewer than %d", n, t.Format(time.RFC3339), indexSamples)
	}
	var records []int64
	for i := 0; i < indexSamples; i++ {
		e := entries[i*(n-1)/(indexSamples-1)]
		if rec, _, err := s.lookup(e.Path, e.Version); err == nil {
			records = append(records, rec)
		}
	}
	if len(records) < minSamples {
		return 0, fmt.Errorf("%d of %d sample lookups succeeded, fewer than %d", len(records), indexSamples, minSamples)
	}
	sort.Slice(records, func(i, j int) bool { return records[i] < records[j] })
	return records[(len(records)-1)/2], nil
}
