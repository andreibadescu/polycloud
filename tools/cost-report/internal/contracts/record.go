package contracts

import (
	"os"
	"regexp"
	"time"

	"github.com/andreibadescu/polycloud/tools/cost-report/internal/yamlsub"
)

// Record is the session's run record: the fields the cost report reads (plan 3.4). Full validation against
// contracts/run.schema.json is session-lifecycle's, before the deploy container starts.
type Record struct {
	ID        string
	StartedAt time.Time
	EndedAt   time.Time // zero when the record has no ended_at
	HasEnded  bool
	ExpiresAt time.Time
	Clouds    []string // aws, azure, gcp, in the record's order
	Sites     []string
}

// End sources: where the session's end comes from.
const (
	EndFromEndedAt   = "ended_at"
	EndFromExpiresAt = "expires_at"
)

// End returns the session's end, ended_at or, for a record without it, expires_at, and which one it is.
func (r *Record) End() (time.Time, string) {
	if r.HasEnded {
		return r.EndedAt, EndFromEndedAt
	}
	return r.ExpiresAt, EndFromExpiresAt
}

// HasCloud reports whether the record's clouds hold provider.
func (r *Record) HasCloud(provider string) bool {
	for _, c := range r.Clouds {
		if c == provider {
			return true
		}
	}
	return false
}

// The schema's patterns (contracts/run.schema.json, naming-tags plan 3.5).
var (
	timestampRe = regexp.MustCompile(`^20[0-9]{2}-(0[1-9]|1[0-2])-(0[1-9]|[12][0-9]|3[01])T([01][0-9]|2[0-3]):[0-5][0-9]:[0-5][0-9]Z$`)
	minuteRe    = regexp.MustCompile(`^20[0-9]{2}-(0[1-9]|1[0-2])-(0[1-9]|[12][0-9]|3[01])T([01][0-9]|2[0-3]):[0-5][0-9]:00Z$`)
	siteRe      = regexp.MustCompile(`^(az|aws|gcp|gh|bm|mac)[0-4]$`)
)

// ReadRecord reads the run record at path, which errors name as given. sessionID is rules.yaml's
// patterns.session_id. A path that is a symbolic link is refused.
func ReadRecord(path string, sessionID *regexp.Regexp) (*Record, error) {
	r := reader{file: path}
	if fi, err := os.Lstat(path); err != nil {
		return nil, &Error{File: path, Problem: "can't be read"}
	} else if fi.Mode()&os.ModeSymlink != 0 {
		return nil, &Error{File: path, Problem: "is a symbolic link"}
	} else if !fi.Mode().IsRegular() {
		return nil, &Error{File: path, Problem: "not a regular file"}
	}
	root, err := parseFile(path, path)
	if err != nil {
		return nil, err
	}
	rec := &Record{}
	if rec.ID, err = r.str(root, "id", "id"); err != nil {
		return nil, err
	}
	if !sessionID.MatchString(rec.ID) {
		return nil, r.fail(root.KeyLine("id"), "id", "not a session ID")
	}
	kind, err := r.str(root, "kind", "kind")
	if err != nil {
		return nil, err
	}
	if kind != "session" {
		return nil, r.fail(root.KeyLine("kind"), "kind", "not session")
	}
	if rec.StartedAt, err = r.time(root, "started_at", timestampRe); err != nil {
		return nil, err
	}
	if root.Get("ended_at") != nil {
		if rec.EndedAt, err = r.time(root, "ended_at", timestampRe); err != nil {
			return nil, err
		}
		if !rec.EndedAt.After(rec.StartedAt) {
			return nil, r.fail(root.KeyLine("ended_at"), "ended_at", "not later than started_at")
		}
		rec.HasEnded = true
	}
	if rec.ExpiresAt, err = r.time(root, "expires_at", minuteRe); err != nil {
		return nil, err
	}
	if !rec.ExpiresAt.After(rec.StartedAt) {
		return nil, r.fail(root.KeyLine("expires_at"), "expires_at", "not later than started_at")
	}
	if rec.Clouds, err = r.list(root, "clouds", func(s string) bool { return s == AWS || s == Azure || s == GCP },
		"not aws, azure or gcp"); err != nil {
		return nil, err
	}
	if rec.Sites, err = r.list(root, "sites", siteRe.MatchString, "not a site code"); err != nil {
		return nil, err
	}
	return rec, nil
}

// time reads a required timestamp that matches re and is a real date and time.
func (r reader) time(parent *yamlsub.Node, key string, re *regexp.Regexp) (time.Time, error) {
	v, err := r.str(parent, key, key)
	if err != nil {
		return time.Time{}, err
	}
	if !re.MatchString(v) {
		return time.Time{}, r.fail(parent.KeyLine(key), key, "not a timestamp in the schema's form")
	}
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return time.Time{}, r.fail(parent.KeyLine(key), key, "not a real date and time")
	}
	return t.UTC(), nil
}

// list reads an optional sequence of unique strings, each accepted by ok.
func (r reader) list(parent *yamlsub.Node, key string, ok func(string) bool, problem string) ([]string, error) {
	n := parent.Get(key)
	if n == nil {
		return nil, nil
	}
	if n.Kind != yamlsub.Seq {
		return nil, r.fail(n.Line, key, kindName(n)+", not a sequence")
	}
	var out []string
	seen := map[string]bool{}
	for _, item := range n.Items {
		if item.Kind != yamlsub.Str {
			return nil, r.fail(item.Line, key, kindName(item)+", not a string")
		}
		if !ok(item.Text) {
			return nil, r.fail(item.Line, key, problem)
		}
		if seen[item.Text] {
			return nil, r.fail(item.Line, key, "repeated")
		}
		seen[item.Text] = true
		out = append(out, item.Text)
	}
	return out, nil
}
