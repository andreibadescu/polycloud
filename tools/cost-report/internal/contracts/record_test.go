package contracts

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeFile(t *testing.T, name, text string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

const sessionRecord = "version: 1\n" +
	"id: s-20261215-01\n" +
	"kind: session\n" +
	"started_at: \"2026-12-15T18:00:00Z\"\n" +
	"ended_at: \"2026-12-15T22:41:07Z\"\n" +
	"expires_at: \"2026-12-16T02:00:00Z\"\n" +
	"clouds:\n" +
	"  - aws\n" +
	"sites:\n" +
	"  - aws1\n"

func TestRecord(t *testing.T) {
	t.Run("without ended_at", func(t *testing.T) {
		rec, err := ReadRecord(writeFile(t, "run.yaml", strings.Replace(sessionRecord, "ended_at: \"2026-12-15T22:41:07Z\"\n", "", 1)), sessionIDRe)
		if err != nil {
			t.Fatal(err)
		}
		end, source := rec.End()
		if rec.HasEnded || source != EndFromExpiresAt || !end.Equal(time.Date(2026, 12, 16, 2, 0, 0, 0, time.UTC)) {
			t.Errorf("got end %v from %s", end, source)
		}
	})
	t.Run("without clouds", func(t *testing.T) {
		rec, err := ReadRecord(writeFile(t, "run.yaml", strings.Replace(sessionRecord, "clouds:\n  - aws\n", "", 1)), sessionIDRe)
		if err != nil || len(rec.Clouds) != 0 {
			t.Fatalf("got %+v %v", rec, err)
		}
	})
	cases := []struct {
		name, old, new string
		line           int
		field, problem string
	}{
		{"without expires_at", "expires_at: \"2026-12-16T02:00:00Z\"\n", "", 1, "expires_at", "missing"},
		{"expires_at with seconds", "02:00:00Z\"", "02:00:01Z\"", 6, "expires_at", "not a timestamp in the schema's form"},
		{"expires_at unquoted", "expires_at: \"2026-12-16T02:00:00Z\"", "expires_at: 2026-12-16T02:00:00Z", 6, "", "a plain scalar YAML could read as another type"},
		{"started_at with an offset", "18:00:00Z\"", "18:00:00+01:00\"", 4, "started_at", "not a timestamp in the schema's form"},
		{"started_at not a real date", "2026-12-15T18:00:00Z", "2026-02-30T18:00:00Z", 4, "started_at", "not a real date and time"},
		{"ended_at before started_at", "2026-12-15T22:41:07Z", "2026-12-15T17:00:00Z", 5, "ended_at", "not later than started_at"},
		{"expires_at before started_at", "2026-12-16T02:00:00Z", "2026-12-15T17:00:00Z", 6, "expires_at", "not later than started_at"},
		{"id of a run", "id: s-20261215-01", "id: r-20261215-01", 2, "id", "not a session ID"},
		{"kind close", "kind: session", "kind: close", 3, "kind", "not session"},
		{"unknown cloud", "  - aws\nsites", "  - oracle\nsites", 8, "clouds", "not aws, azure or gcp"},
		{"repeated cloud", "  - aws\nsites", "  - aws\n  - aws\nsites", 9, "clouds", "repeated"},
		{"bad site", "  - aws1\n", "  - aws9\n", 10, "sites", "not a site code"},
		{"clouds a scalar", "clouds:\n  - aws\n", "clouds: aws\n", 7, "clouds", "a string, not a sequence"},
		{"id a boolean", "id: s-20261215-01", "id: true", 2, "id", "a boolean, not a string"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			text := strings.Replace(sessionRecord, c.old, c.new, 1)
			if text == sessionRecord {
				t.Fatal("the edit changed nothing")
			}
			path := writeFile(t, "run.yaml", text)
			_, err := ReadRecord(path, sessionIDRe)
			var e *Error
			if !errors.As(err, &e) {
				t.Fatalf("got %v, want an *Error", err)
			}
			if e.File != path || e.Line != c.line || e.Field != c.field || e.Problem != c.problem {
				t.Errorf("got %q, want line %d, field %q: %s", err, c.line, c.field, c.problem)
			}
		})
	}
	t.Run("symbolic link", func(t *testing.T) {
		target := writeFile(t, "run.yaml", sessionRecord)
		link := filepath.Join(t.TempDir(), "link.yaml")
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadRecord(link, sessionIDRe); err == nil || err.Error() != link+": is a symbolic link" {
			t.Errorf("got %v", err)
		}
	})
}
