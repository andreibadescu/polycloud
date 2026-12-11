// Package ghapi makes the first-of-day check (docs/plans/cleanup-core.md 3.9): the hourly job keeps no state, so it
// asks GitHub whether an earlier run of cleanup.yml on its branch already failed, and so emailed, since a condition
// started. Only failed runs count, because only they emailed.
//
// The job's token goes only to exactly https://api.github.com, or exactly http://127.0.0.1:<port> for the tests'
// fake, through this package's own client: no proxy, no redirect followed, a 30-second timeout and a 5 MiB answer
// limit per call. For any other URL no request is made at all. When the check can't be made, the run counts as first
// for every condition: an extra email is the safe side. Nothing of an answer is ever printed.
package ghapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/clock"
)

// The limits of each call.
const (
	Timeout = 30 * time.Second
	MaxBody = 5 << 20
)

// PublicAPI is GitHub's API, the only remote address the token goes to.
const PublicAPI = "https://api.github.com"

var (
	portRe  = regexp.MustCompile(`^[1-9][0-9]{0,4}$`)
	repoRe  = regexp.MustCompile(`^[A-Za-z0-9-]+/[A-Za-z0-9_.-]+$`)
	runIDRe = regexp.MustCompile(`^[1-9][0-9]{0,18}$`)
)

// Allowed reports whether the token may be sent to base: exactly https://api.github.com, or exactly
// http://127.0.0.1:<port> with a port from 1 to 65535 written without leading zeros. Not localhost, another address,
// a trailing slash, a path or user information.
func Allowed(base string) bool {
	if base == PublicAPI {
		return true
	}
	port, ok := strings.CutPrefix(base, "http://127.0.0.1:")
	if !ok || !portRe.MatchString(port) {
		return false
	}
	n, err := strconv.Atoi(port)
	return err == nil && n <= 65535
}

// Env is what run reads for the check: GITHUB_TOKEN, GITHUB_REPOSITORY, GITHUB_RUN_ID and GITHUB_API_URL.
type Env struct {
	Token, Repository, RunID, APIURL string
}

// Run is a workflow run as the check reads it.
type Run struct {
	ID         int64
	CreatedAt  time.Time
	Status     string
	Conclusion string
}

// First reports whether self is the first run for a condition that started at since: no other run listed completed
// with conclusion failure and was created at or after since and before self.
func First(self Run, runs []Run, since time.Time) bool {
	for _, r := range runs {
		if r.ID != self.ID && r.Status == "completed" && r.Conclusion == "failure" &&
			!r.CreatedAt.Before(since) && r.CreatedAt.Before(self.CreatedAt) {
			return false
		}
	}
	return true
}

// Call outcomes, as the report prints them.
const (
	OK      = "ok"
	Failed  = "failed"
	Skipped = "skipped: deadline"
)

// Call is one request the check made, or skipped for the run deadline.
type Call struct {
	What     string // run: this run; runs: the workflow's runs
	Outcome  string // OK, Failed or Skipped
	Duration time.Duration
}

// Answer is the check's result.
type Answer struct {
	Firsts  []bool // per condition, in the order given: whether this run is the first since its start
	Calls   []Call
	NotMade string // why no request was made, in fixed text; empty when one was
	Skipped bool   // a call was skipped for the run deadline
}

// Checker makes the check. Now is the run's clock; no call starts whose timeout would end after Deadline.
type Checker struct {
	Env      Env
	Now      func() time.Time
	Deadline time.Time
	Client   *http.Client // nil: NewClient()
}

var errRedirect = errors.New("redirect refused")

// NewClient returns the check's client: no proxy, and a redirect is an error, so the token never follows one.
func NewClient() *http.Client {
	return &http.Client{
		Transport:     &http.Transport{Proxy: nil},
		CheckRedirect: func(*http.Request, []*http.Request) error { return errRedirect },
	}
}

type apiRun struct {
	ID         int64  `json:"id"`
	CreatedAt  string `json:"created_at"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	HeadBranch string `json:"head_branch"`
}

type apiRuns struct {
	WorkflowRuns []apiRun `json:"workflow_runs"`
}

func (r apiRun) run() (Run, bool) {
	at, ok := clock.ParseTS(r.CreatedAt)
	return Run{ID: r.ID, CreatedAt: at, Status: r.Status, Conclusion: r.Conclusion}, ok
}

// Check asks GitHub once, for every condition at once, whether this run is the first since each start: GET
// /repos/{repo}/actions/runs/{run_id} for this run's created_at and head_branch, then GET
// /repos/{repo}/actions/workflows/cleanup.yml/runs with branch, created=>=<the earliest start> and per_page=100.
// Whenever the check can't be made, every condition counts as first.
func (c *Checker) Check(ctx context.Context, sinces []time.Time) Answer {
	ans := Answer{Firsts: make([]bool, len(sinces))}
	for i := range ans.Firsts {
		ans.Firsts[i] = true
	}
	if len(sinces) == 0 {
		return ans
	}
	switch {
	case c.Env.Token == "":
		ans.NotMade = "no token"
		return ans
	case !Allowed(c.Env.APIURL):
		ans.NotMade = "API URL not allowed"
		return ans
	case !validRepository(c.Env.Repository) || !runIDRe.MatchString(c.Env.RunID):
		ans.NotMade = "repository or run ID missing or malformed"
		return ans
	}
	base := "/repos/" + c.Env.Repository + "/actions"
	var self apiRun
	if !c.get(ctx, &ans, "run", base+"/runs/"+c.Env.RunID, nil, &self) {
		return ans
	}
	me, ok := self.run()
	if !ok || self.HeadBranch == "" {
		ans.Calls[len(ans.Calls)-1].Outcome = Failed
		return ans
	}
	earliest := sinces[0]
	for _, s := range sinces[1:] {
		if s.Before(earliest) {
			earliest = s
		}
	}
	query := url.Values{"branch": {self.HeadBranch}, "created": {">=" + clock.TS(earliest)}, "per_page": {"100"}}
	var list apiRuns
	if !c.get(ctx, &ans, "runs", base+"/workflows/cleanup.yml/runs", query, &list) {
		return ans
	}
	runs := make([]Run, len(list.WorkflowRuns))
	for i, r := range list.WorkflowRuns {
		if runs[i], ok = r.run(); !ok {
			ans.Calls[len(ans.Calls)-1].Outcome = Failed
			return ans
		}
	}
	for i, since := range sinces {
		ans.Firsts[i] = First(me, runs, since)
	}
	return ans
}

func validRepository(s string) bool {
	name := s[strings.IndexByte(s, '/')+1:]
	return repoRe.MatchString(s) && name != "." && name != ".."
}

// get makes one call, unless its timeout would end after the deadline, and records it. It returns whether the answer
// was 200 and decoded into into.
func (c *Checker) get(ctx context.Context, ans *Answer, what, path string, query url.Values, into any) bool {
	start := c.Now()
	if start.Add(Timeout).After(c.Deadline) {
		ans.Calls = append(ans.Calls, Call{What: what, Outcome: Skipped})
		ans.Skipped = true
		return false
	}
	ok := c.do(ctx, path, query, into)
	outcome := Failed
	if ok {
		outcome = OK
	}
	ans.Calls = append(ans.Calls, Call{What: what, Outcome: outcome, Duration: c.Now().Sub(start)})
	return ok
}

func (c *Checker) do(ctx context.Context, path string, query url.Values, into any) bool {
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	u := c.Env.APIURL + path
	if query != nil {
		u += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return false
	}
	req.Header.Set("Authorization", "Bearer "+c.Env.Token)
	req.Header.Set("Accept", "application/vnd.github+json")
	client := c.Client
	if client == nil {
		client = NewClient()
	}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxBody+1))
	if err != nil || len(body) > MaxBody {
		return false
	}
	return json.Unmarshal(body, into) == nil
}
