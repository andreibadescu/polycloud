package ghapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

var now = time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)

func at(hhmm string) time.Time {
	t, err := time.Parse("2006-01-02T15:04", "2026-12-15T"+hhmm)
	if err != nil {
		panic(err)
	}
	return t
}

// set changes the fake's answers.
func (f *fake) set(change func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change()
}

// fake is a recording GitHub API on 127.0.0.1: it serves this run and the workflow's runs, and records every
// request with whether it carried Authorization.
type fake struct {
	srv      *httptest.Server
	mu       sync.Mutex
	self     map[string]any
	runs     []map[string]any
	status   int
	location string
	requests []string // path?query, then " auth" when Authorization was sent
}

func newFake(t *testing.T) *fake {
	f := &fake{self: map[string]any{"id": 1000, "created_at": "2026-12-15T12:00:00Z", "head_branch": "main",
		"status": "in_progress", "conclusion": nil}}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fake) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	rec := r.URL.RequestURI()
	if r.Header.Get("Authorization") != "" {
		rec += " auth"
	}
	f.requests = append(f.requests, rec)
	switch {
	case f.location != "":
		http.Redirect(w, r, f.location, http.StatusFound)
	case f.status != 0:
		w.WriteHeader(f.status)
	case r.URL.Path == "/repos/owner/polycloud/actions/runs/1000":
		json.NewEncoder(w).Encode(f.self)
	case r.URL.Path == "/repos/owner/polycloud/actions/workflows/cleanup.yml/runs":
		json.NewEncoder(w).Encode(map[string]any{"total_count": len(f.runs), "workflow_runs": f.runs})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (f *fake) recorded() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.requests...)
}

func (f *fake) checker(apiURL string) *Checker {
	return &Checker{Env: Env{Token: "dummy-token", Repository: "owner/polycloud", RunID: "1000", APIURL: apiURL},
		Now: func() time.Time { return now }, Deadline: now.Add(time.Hour)}
}

func run(id int64, created, status, conclusion string) map[string]any {
	return map[string]any{"id": id, "created_at": "2026-12-15T" + created + ":00Z", "status": status,
		"conclusion": conclusion, "head_branch": "main"}
}

// TestFirstOfDay: only an earlier run that ended failure, created at or after a condition's start and before this
// run, makes this run not the first for that condition; each condition has its own start (3.9).
func TestFirstOfDay(t *testing.T) {
	self := Run{ID: 1000, CreatedAt: at("12:00")}
	for _, tc := range []struct {
		name  string
		runs  []Run
		since time.Time
		first bool
	}{
		{"no_runs", nil, at("00:00"), true},
		{"cancelled", []Run{{1, at("09:00"), "completed", "cancelled"}}, at("00:00"), true},
		{"success", []Run{{1, at("09:00"), "completed", "success"}}, at("00:00"), true},
		{"queued", []Run{{1, at("09:00"), "queued", ""}}, at("00:00"), true},
		{"failure", []Run{{1, at("09:00"), "completed", "failure"}}, at("00:00"), false},
		{"failure_at_since", []Run{{1, at("09:00"), "completed", "failure"}}, at("09:00"), false},
		{"failure_before_since", []Run{{1, at("08:59"), "completed", "failure"}}, at("09:00"), true},
		{"failure_after_this_run", []Run{{1, at("12:01"), "completed", "failure"}}, at("00:00"), true},
		{"this_run_itself", []Run{{1000, at("11:00"), "completed", "failure"}}, at("00:00"), true},
	} {
		if got := First(self, tc.runs, tc.since); got != tc.first {
			t.Errorf("%s: first %v, want %v", tc.name, got, tc.first)
		}
	}

	t.Run("each_condition_its_own_since", func(t *testing.T) {
		f := newFake(t)
		f.runs = []map[string]any{run(1, "07:00", "completed", "failure"), run(2, "10:00", "completed", "cancelled"),
			run(3, "11:00", "queued", "")}
		ans := f.checker(f.srv.URL).Check(context.Background(), []time.Time{at("06:00"), at("08:00"), at("00:00")})
		if len(ans.Firsts) != 3 || ans.Firsts[0] || !ans.Firsts[1] || ans.Firsts[2] || ans.NotMade != "" || ans.Skipped {
			t.Errorf("%+v", ans)
		}
		got := f.recorded()
		want := []string{"/repos/owner/polycloud/actions/runs/1000 auth",
			"/repos/owner/polycloud/actions/workflows/cleanup.yml/runs?branch=main&created=%3E%3D2026-12-15T00%3A00%3A00Z&per_page=100 auth"}
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("requests\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		if len(ans.Calls) != 2 || ans.Calls[0] != (Call{"run", OK, 0}) || ans.Calls[1] != (Call{"runs", OK, 0}) {
			t.Errorf("calls %+v", ans.Calls)
		}
	})

	t.Run("cannot_check_counts_as_first", func(t *testing.T) {
		f := newFake(t)
		f.set(func() {
			f.runs = []map[string]any{run(1, "07:00", "completed", "failure")}
			f.status = http.StatusInternalServerError
		})
		ans := f.checker(f.srv.URL).Check(context.Background(), []time.Time{at("00:00")})
		if !ans.Firsts[0] || len(ans.Calls) != 1 || ans.Calls[0].Outcome != Failed {
			t.Errorf("500: %+v", ans)
		}
		f.set(func() { f.status, f.self["created_at"] = 0, "yesterday" })
		if ans = f.checker(f.srv.URL).Check(context.Background(), []time.Time{at("00:00")}); !ans.Firsts[0] ||
			ans.Calls[0].Outcome != Failed {
			t.Errorf("bad created_at: %+v", ans)
		}
		f.set(func() {
			f.self["created_at"] = "2026-12-15T12:00:00Z"
			f.runs = []map[string]any{run(1, "07:00", "completed", "failure"), {"id": 2, "created_at": nil}}
		})
		if ans = f.checker(f.srv.URL).Check(context.Background(), []time.Time{at("00:00")}); !ans.Firsts[0] ||
			len(ans.Calls) != 2 || ans.Calls[1].Outcome != Failed {
			t.Errorf("bad listed run: %+v", ans)
		}
		f.set(func() {
			f.runs = []map[string]any{run(1, "07:00", "completed", "failure"), {"id": 2, "created_at": strings.Repeat("x", MaxBody)}}
		})
		if ans = f.checker(f.srv.URL).Check(context.Background(), []time.Time{at("00:00")}); !ans.Firsts[0] ||
			len(ans.Calls) != 2 || ans.Calls[1].Outcome != Failed {
			t.Errorf("answer over 5 MiB: %+v", ans)
		}
	})

	t.Run("deadline_skips_and_counts_as_first", func(t *testing.T) {
		f := newFake(t)
		f.runs = []map[string]any{run(1, "07:00", "completed", "failure")}
		c := f.checker(f.srv.URL)
		c.Deadline = now.Add(Timeout - time.Second)
		ans := c.Check(context.Background(), []time.Time{at("00:00")})
		if !ans.Firsts[0] || !ans.Skipped || len(ans.Calls) != 1 || ans.Calls[0].Outcome != Skipped ||
			len(f.recorded()) != 0 {
			t.Errorf("%+v, requests %q", ans, f.recorded())
		}
	})

	t.Run("not_made", func(t *testing.T) {
		f := newFake(t)
		for _, tc := range []struct {
			env  Env
			want string
		}{
			{Env{Repository: "owner/polycloud", RunID: "1000", APIURL: f.srv.URL}, "no token"},
			{Env{Token: "t", RunID: "1000", APIURL: f.srv.URL}, "repository or run ID missing or malformed"},
			{Env{Token: "t", Repository: "owner/..", RunID: "1000", APIURL: f.srv.URL}, "repository or run ID missing or malformed"},
			{Env{Token: "t", Repository: "owner/polycloud/x", RunID: "1000", APIURL: f.srv.URL}, "repository or run ID missing or malformed"},
			{Env{Token: "t", Repository: "owner/polycloud", RunID: "10/../1", APIURL: f.srv.URL}, "repository or run ID missing or malformed"},
			{Env{Token: "t", Repository: "owner/polycloud", RunID: "1000"}, "API URL not allowed"},
		} {
			c := f.checker("")
			c.Env = tc.env
			if ans := c.Check(context.Background(), []time.Time{at("00:00")}); ans.NotMade != tc.want || !ans.Firsts[0] ||
				len(ans.Calls) != 0 {
				t.Errorf("%+v: %+v", tc.env, ans)
			}
		}
		if len(f.recorded()) != 0 {
			t.Errorf("requests %q", f.recorded())
		}
	})
}

// TestTokenDestination: the token goes only to exactly https://api.github.com or http://127.0.0.1:<port>; for every
// other URL no request is made at all, and a redirect is never followed (3.9, SEC-2).
func TestTokenDestination(t *testing.T) {
	if !Allowed(PublicAPI) || !Allowed("https://api.github.com") {
		t.Error("https://api.github.com refused")
	}
	f := newFake(t)
	if ans := f.checker(f.srv.URL).Check(context.Background(), []time.Time{at("00:00")}); ans.NotMade != "" ||
		len(f.recorded()) != 2 || !strings.HasSuffix(f.recorded()[0], " auth") {
		t.Errorf("the fake on 127.0.0.1: %+v, requests %q", ans, f.recorded())
	}
	port := strings.TrimPrefix(f.srv.URL, "http://127.0.0.1:")
	before := len(f.recorded())
	for _, u := range []string{
		"http://localhost:" + port,
		f.srv.URL + "/x",
		f.srv.URL + "/",
		"http://127.0.0.1:0",
		"http://127.0.0.1:65536",
		"http://127.0.0.1:0" + port,
		"http://[::1]:" + port,
		"https://api.github.com/",
		"http://api.github.com",
		"https://api.github.com.example.com",
		"https://user@api.github.com",
	} {
		if Allowed(u) {
			t.Errorf("%s allowed", u)
		}
		if ans := f.checker(u).Check(context.Background(), []time.Time{at("00:00")}); ans.NotMade != "API URL not allowed" ||
			!ans.Firsts[0] || len(ans.Calls) != 0 {
			t.Errorf("%s: %+v", u, ans)
		}
	}
	if got := f.recorded(); len(got) != before {
		t.Errorf("requests reached the fake: %q", got[before:])
	}

	t.Run("redirect_not_followed", func(t *testing.T) {
		from, to := newFake(t), newFake(t)
		from.location = to.srv.URL + "/repos/owner/polycloud/actions/runs/1000"
		ans := from.checker(from.srv.URL).Check(context.Background(), []time.Time{at("00:00")})
		if !ans.Firsts[0] || len(ans.Calls) != 1 || ans.Calls[0].Outcome != Failed || len(from.recorded()) != 1 ||
			len(to.recorded()) != 0 {
			t.Errorf("%+v, requests %q and %q", ans, from.recorded(), to.recorded())
		}
	})
}
