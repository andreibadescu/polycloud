package cloud

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/andreibadescu/polycloud/tools/cost-report/internal/cli"
	"github.com/andreibadescu/polycloud/tools/cost-report/internal/contracts"
	"github.com/andreibadescu/polycloud/tools/cost-report/internal/cost"
)

// activate-tags (plan 3.13) and aws-tags.json.

// TagsFile is the tag record's name, next to the session's run record.
const TagsFile = "aws-tags.json"

// maxTagsFile bounds the tag record a reader accepts.
const maxTagsFile = 64 << 10

// The keys' result.
const (
	keysPassed  = "passed"
	keysPending = "pending"
)

// TagsResult is activate-tags' outcome: its exit code, its stdout lines and its stderr messages.
type TagsResult struct {
	Exit   int
	Lines  []string
	Errors []string
}

// ceCall runs one Cost Explorer call, in us-east-1, counting it.
func ceCall(ctx context.Context, env Env, n *int, op string, args ...string) ([]byte, error) {
	*n++
	return awsCall(ctx, env, []string{"ce", op}, append(args, "--region", awsRegion)...)
}

// tagsJSON is aws-tags.json, version 1. It holds only the seven key names, closed words and timestamps.
type tagsJSON struct {
	Version     int          `json:"version"`
	WrittenAt   string       `json:"written_at"`
	Keys        tagsKeysJSON `json:"keys"`
	ActivatedAt *string      `json:"activated_at"`
	EffectiveBy *string      `json:"effective_by"`
	Backfill    backfillJSON `json:"backfill"`
}

type tagsKeysJSON struct {
	Active   []string `json:"active"`
	Inactive []string `json:"inactive"`
	Missing  []string `json:"missing"`
}

type backfillJSON struct {
	State          string  `json:"state"`
	From           *string `json:"from"`
	RequestedAt    *string `json:"requested_at"`
	CompletedAt    *string `json:"completed_at"`
	NextRequestAt  *string `json:"next_request_at"`
	PreviousFailed bool    `json:"previous_failed"`
}

// stamp prints a time, or null for a zero one.
func stamp(t time.Time) *string {
	if t.IsZero() {
		return nil
	}
	s := cost.FormatTime(t)
	return &s
}

// backfill is step 5's outcome.
type backfill struct {
	state                                  string
	from, requestedAt, completedAt, nextAt time.Time
	previousFailed                         bool
	err                                    error // the failure of a backfill call or answer, for state error
}

// ActivateTags runs activate-tags (plan 3.13) for the session of the record at recordPath: the identity check and
// the record, one status call, an update while a returned key is inactive, the backfill when the session needs it,
// then aws-tags.json next to the record and two stdout lines. sessionID is rules.yaml's patterns.session_id
// pattern, through shared.
func ActivateTags(ctx context.Context, env Env, acct contracts.AWSAccount, recordPath string, shared *contracts.Shared) TagsResult {
	var res TagsResult
	fail := func(exit int, err error) TagsResult {
		res.Exit = exit
		res.Lines = append(res.Lines, "activate-tags aws: error, "+err.Error())
		res.Errors = append(res.Errors, "activate-tags aws: "+err.Error())
		return res
	}
	// Step 1.
	if err := CheckAWSIdentity(ctx, env, acct); err != nil {
		return fail(cost.ExitError, err)
	}
	rec, err := contracts.ReadRecord(recordPath, shared.SessionID)
	if err != nil {
		return fail(cost.ExitError, err)
	}

	// Step 2: one status call.
	requests := 0
	out, err := ceCall(ctx, env, &requests, "list-cost-allocation-tags", append(append([]string{"--tag-keys"},
		contracts.TagKeys...), "--type", "UserDefined", "--no-paginate")...)
	if err != nil {
		return fail(cost.ExitError, err)
	}
	var list struct {
		CostAllocationTags []struct {
			TagKey, Type, Status string
			LastUpdatedDate      *string
		}
	}
	if err := decode(out, &list, "aws ce list-cost-allocation-tags answer"); err != nil {
		return fail(cost.ExitError, err)
	}
	status := map[string]string{}
	updated := map[string]*string{}
	for _, t := range list.CostAllocationTags {
		if t.Type != "UserDefined" || !isTagKey(t.TagKey) {
			continue
		}
		if _, seen := status[t.TagKey]; !seen {
			status[t.TagKey], updated[t.TagKey] = t.Status, t.LastUpdatedDate
		}
	}
	var active, inactive, missing []string
	for _, k := range contracts.TagKeys {
		switch status[k] {
		case "Active":
			active = append(active, k)
		case "":
			missing = append(missing, k)
		default:
			inactive = append(inactive, k)
		}
	}

	// Step 3: one update, only while a returned key is inactive.
	activated := len(inactive)
	if activated > 0 {
		args := []string{"--cost-allocation-tags-status"}
		for _, k := range inactive {
			args = append(args, "TagKey="+k+",Status=Active")
		}
		out, err := ceCall(ctx, env, &requests, "update-cost-allocation-tags-status", args...)
		if err != nil {
			return fail(cost.ExitError, err)
		}
		var u struct {
			Errors []struct{ TagKey, Code string }
		}
		if err := decode(out, &u, "aws ce update-cost-allocation-tags-status answer"); err != nil {
			return fail(cost.ExitError, err)
		}
		if len(u.Errors) > 0 {
			parts := make([]string, 0, len(u.Errors))
			for _, e := range u.Errors {
				key, code := "another key", cli.Unrecognised
				if isTagKey(e.TagKey) {
					key = e.TagKey
				}
				if cli.ValidCode(e.Code) {
					code = e.Code
				}
				parts = append(parts, key+" "+code)
			}
			res.Exit = cost.ExitFailed
			res.Lines = append(res.Lines, fmt.Sprintf("activate-tags aws: failed, %d update errors: %s", len(u.Errors),
				strings.Join(parts, ", ")))
			return res
		}
		active = append(active, inactive...)
		sort.Slice(active, func(a, b int) bool { return keyIndex(active[a]) < keyIndex(active[b]) })
		inactive = nil
	}

	// Step 4: the keys' result.
	keys, exit := keysPassed, cost.ExitPassed
	if len(missing) > 0 {
		keys, exit = keysPending, cost.ExitPending
	}
	line := fmt.Sprintf("activate-tags aws: %s, %d active, %d inactive, %d missing", keys, len(active), len(inactive), len(missing))
	if activated > 0 {
		line += fmt.Sprintf(", %d activated in this run", activated)
	}
	if len(missing) > 0 {
		line += ", missing " + strings.Join(missing, " ")
	}
	res.Lines = append(res.Lines, line)
	res.Exit = exit

	// Step 5: the backfill.
	var activatedAt time.Time
	var bf backfill
	switch {
	case len(missing) > 0:
		bf.state = cost.BackfillDeferred
	case activated > 0:
		activatedAt = env.Now
	default:
		for _, k := range contracts.TagKeys {
			u := updated[k]
			t, ok := time.Time{}, false
			if u != nil {
				t, ok = cost.ParseCostExplorerTime(*u)
			}
			if !ok {
				activatedAt = time.Time{}
				bf = backfill{state: cost.BackfillError,
					err: failf("aws ce list-cost-allocation-tags answer, key %s, field LastUpdatedDate: not a Cost Explorer timestamp", k)}
				break
			}
			if t.After(activatedAt) {
				activatedAt = t
			}
		}
	}
	var effectiveBy time.Time
	if !activatedAt.IsZero() && bf.state != cost.BackfillError {
		day := activatedAt.Truncate(24 * time.Hour)
		effectiveBy = day.Add(48 * time.Hour)
		switch {
		case activated > 0:
			bf.state = cost.BackfillDeferred
		case !rec.StartedAt.Before(effectiveBy):
			bf.state = cost.BackfillNotNeeded
		case env.Now.Before(effectiveBy):
			bf.state = cost.BackfillDeferred
		default:
			bf = runBackfill(ctx, env, &requests, rec.StartedAt, effectiveBy)
		}
	}
	// Step 6: aws-tags.json, written even when the backfill failed.
	file := tagsJSON{
		Version:     1,
		WrittenAt:   cost.FormatTime(env.Now),
		Keys:        tagsKeysJSON{Active: nonNil(active), Inactive: nonNil(inactive), Missing: nonNil(missing)},
		ActivatedAt: stamp(activatedAt),
		EffectiveBy: stamp(effectiveBy),
		Backfill: backfillJSON{State: bf.state, From: stamp(bf.from), RequestedAt: stamp(bf.requestedAt),
			CompletedAt: stamp(bf.completedAt), NextRequestAt: stamp(bf.nextAt), PreviousFailed: bf.previousFailed},
	}
	if err := writeTags(filepath.Dir(recordPath), file); err != nil {
		res.Errors = append(res.Errors, "activate-tags aws: "+err.Error())
		res.Exit = cost.ExitError
	}

	// Step 7: the backfill's line.
	res.Lines = append(res.Lines, backfillLine(bf, effectiveBy, requests))
	if bf.err != nil {
		res.Errors = append(res.Errors, "activate-tags aws backfill: "+bf.err.Error())
		res.Exit = cost.ExitError
	}
	return res
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func isTagKey(k string) bool {
	return keyIndex(k) >= 0
}

func keyIndex(k string) int {
	for i, t := range contracts.TagKeys {
		if t == k {
			return i
		}
	}
	return -1
}

// backfillLine is step 7's second line.
func backfillLine(bf backfill, effectiveBy time.Time, requests int) string {
	s := "activate-tags aws backfill: " + bf.state
	switch bf.state {
	case cost.BackfillDeferred:
		if !effectiveBy.IsZero() {
			s += " until " + cost.FormatTime(effectiveBy)
		}
	case cost.BackfillWaiting:
		if bf.previousFailed {
			s += ", previous failed"
		}
		s += ", next request after " + cost.FormatTime(bf.nextAt)
	case cost.BackfillRequested:
		s += " from " + bf.from.Format("2006-01-02")
		if bf.previousFailed {
			s += ", previous failed"
		}
	case cost.BackfillCompleted:
		s += " from " + bf.from.Format("2006-01-02") + " at " + cost.FormatTime(bf.completedAt)
	case cost.BackfillError:
		return s + ", " + bf.err.Error()
	}
	word := "requests"
	if requests == 1 {
		word = "request"
	}
	return fmt.Sprintf("%s, %d Cost Explorer %s in this run", s, requests, word)
}

// backfillRequest is one entry of the backfill history, as checked.
type backfillRequest struct {
	from, requestedAt, completedAt time.Time
	status                         string
}

// The backfill statuses AWS writes.
const (
	bfSucceeded  = "SUCCEEDED"
	bfProcessing = "PROCESSING"
	bfFailed     = "FAILED"
)

// runBackfill is step 5 from the history call on: the session started before effectiveBy, and the run's time is
// at or after it.
func runBackfill(ctx context.Context, env Env, requests *int, startedAt, effectiveBy time.Time) backfill {
	errorOf := func(err error) backfill { return backfill{state: cost.BackfillError, err: err} }
	out, err := ceCall(ctx, env, requests, "list-cost-allocation-tag-backfill-history", "--max-results", "1000", "--no-paginate")
	if err != nil {
		return errorOf(err)
	}
	history, err := readHistory(out)
	if err != nil {
		return errorOf(err)
	}
	monthStart := time.Date(startedAt.Year(), startedAt.Month(), 1, 0, 0, 0, 0, time.UTC)
	covers := func(r backfillRequest) bool {
		return !r.requestedAt.Before(effectiveBy) && !r.from.After(monthStart)
	}
	var newestCovering, newestUseful, newest *backfillRequest
	for i := range history {
		r := &history[i]
		if newest == nil || r.requestedAt.After(newest.requestedAt) {
			newest = r
		}
		if !covers(*r) {
			continue
		}
		if newestCovering == nil || r.requestedAt.After(newestCovering.requestedAt) {
			newestCovering = r
		}
		if (r.status == bfSucceeded || r.status == bfProcessing) &&
			(newestUseful == nil || r.requestedAt.After(newestUseful.requestedAt)) {
			newestUseful = r
		}
	}
	// Rule 1: a covering request that succeeded or is in progress.
	if r := newestUseful; r != nil {
		if r.status == bfSucceeded {
			return backfill{state: cost.BackfillCompleted, from: r.from, requestedAt: r.requestedAt, completedAt: r.completedAt}
		}
		return backfill{state: cost.BackfillRequested, from: r.from, requestedAt: r.requestedAt}
	}
	previousFailed := newestCovering != nil && newestCovering.status == bfFailed
	// Rule 2: AWS allows one request every 24 hours.
	if newest != nil && env.Now.Sub(newest.requestedAt) < 24*time.Hour {
		return backfill{state: cost.BackfillWaiting, nextAt: newest.requestedAt.Add(24 * time.Hour), previousFailed: previousFailed}
	}
	// Rule 3: one backfill request, for the month of started_at.
	out, err = ceCall(ctx, env, requests, "start-cost-allocation-tag-backfill", "--backfill-from", cost.FormatTime(monthStart))
	if err != nil {
		var f *cli.Failure
		if errors.As(err, &f) && !f.Ended && f.StderrHas("(BackfillLimitExceededException)") {
			return backfill{state: cost.BackfillWaiting, nextAt: env.Now.Add(24 * time.Hour), previousFailed: previousFailed}
		}
		return errorOf(err)
	}
	var started struct {
		BackfillRequest struct{ RequestedAt *string }
	}
	if err := decode(out, &started, "aws ce start-cost-allocation-tag-backfill answer"); err != nil {
		return errorOf(err)
	}
	requestedAt := env.Now
	if s := started.BackfillRequest.RequestedAt; s != nil {
		t, ok := cost.ParseCostExplorerTime(*s)
		if !ok {
			return errorOf(failf("aws ce start-cost-allocation-tag-backfill answer, field BackfillRequest.RequestedAt: not a Cost Explorer timestamp"))
		}
		requestedAt = t
	}
	return backfill{state: cost.BackfillRequested, from: monthStart, requestedAt: requestedAt, previousFailed: previousFailed}
}

// readHistory reads and checks the history answer (plan 3.13 step 5): no NextToken; every entry with RequestedAt,
// BackfillFrom and a known BackfillStatus, CompletedAt on a SUCCEEDED one, and every time present well formed.
func readHistory(out []byte) ([]backfillRequest, error) {
	const what = "aws ce list-cost-allocation-tag-backfill-history answer"
	var h struct {
		BackfillRequests []map[string]*string
		NextToken        *string
	}
	if err := decode(out, &h, what); err != nil {
		return nil, err
	}
	if h.NextToken != nil {
		return nil, failf("%s: a NextToken, so the history is incomplete", what)
	}
	var list []backfillRequest
	for i, e := range h.BackfillRequests {
		entry := fmt.Sprintf("%s, entry %d of %d", what, i+1, len(h.BackfillRequests))
		times := map[string]time.Time{}
		for _, f := range []string{"RequestedAt", "BackfillFrom", "CompletedAt", "LastUpdatedAt"} {
			v, present := e[f]
			if !present {
				continue
			}
			if v == nil {
				return nil, failf("%s, field %s: not a Cost Explorer timestamp", entry, f)
			}
			t, ok := cost.ParseCostExplorerTime(*v)
			if !ok {
				return nil, failf("%s, field %s: not a Cost Explorer timestamp", entry, f)
			}
			times[f] = t
		}
		for _, f := range []string{"RequestedAt", "BackfillFrom"} {
			if _, ok := times[f]; !ok {
				return nil, failf("%s, field %s: missing", entry, f)
			}
		}
		st := e["BackfillStatus"]
		if st == nil {
			return nil, failf("%s, field BackfillStatus: missing", entry)
		}
		r := backfillRequest{from: times["BackfillFrom"], requestedAt: times["RequestedAt"], status: *st}
		switch r.status {
		case bfSucceeded:
			c, ok := times["CompletedAt"]
			if !ok {
				return nil, failf("%s, field CompletedAt: missing on a SUCCEEDED request", entry)
			}
			r.completedAt = c
		case bfProcessing, bfFailed:
		default:
			return nil, failf("%s, field BackfillStatus: not SUCCEEDED, PROCESSING or FAILED", entry)
		}
		list = append(list, r)
	}
	return list, nil
}

// writeTags writes aws-tags.json in dir: a temporary name in that directory, then renamed over the old file.
func writeTags(dir string, file tagsJSON) error {
	data, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return failf("%s: can't be written", TagsFile)
	}
	return WriteFile(dir, TagsFile, append(data, '\n'))
}

// WriteFile writes name in dir through a temporary file in the same directory, renamed over the old one. On any
// failure the temporary file is removed and the old file stays.
func WriteFile(dir, name string, data []byte) error {
	tmp, err := os.CreateTemp(dir, "."+name+"-*")
	if err != nil {
		return failf("%s: can't be written", name)
	}
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if werr == nil && cerr == nil {
		werr = os.Chmod(tmp.Name(), 0o644)
	}
	if werr == nil && cerr == nil {
		werr = os.Rename(tmp.Name(), filepath.Join(dir, name))
	}
	if werr != nil || cerr != nil {
		os.Remove(tmp.Name())
		return failf("%s: can't be written", name)
	}
	return nil
}

// ReadTagState reads aws-tags.json in dir, the record's directory, for report and after-end (plan 3.8). It returns
// nil when the file is missing or unreadable, which AWS's label shows as no-tag-record.
func ReadTagState(dir string) *cost.TagState {
	path := filepath.Join(dir, TagsFile)
	fi, err := os.Lstat(path)
	if err != nil || !fi.Mode().IsRegular() {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxTagsFile+1))
	if err != nil || len(data) > maxTagsFile {
		return nil
	}
	var file tagsJSON
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(&file) != nil || dec.More() || file.Version != 1 {
		return nil
	}
	seen := map[string]bool{}
	for _, list := range [][]string{file.Keys.Active, file.Keys.Inactive, file.Keys.Missing} {
		for _, k := range list {
			if !isTagKey(k) || seen[k] {
				return nil
			}
			seen[k] = true
		}
	}
	s := &cost.TagState{Read: true, KeysActive: len(file.Keys.Active) == len(contracts.TagKeys),
		Backfill: file.Backfill.State, PreviousFailed: file.Backfill.PreviousFailed}
	switch s.Backfill {
	case cost.BackfillNotNeeded, cost.BackfillDeferred, cost.BackfillWaiting, cost.BackfillRequested,
		cost.BackfillCompleted, cost.BackfillError:
	default:
		return nil
	}
	written := file.WrittenAt
	for _, t := range []struct {
		v   *string
		out *time.Time
	}{
		{&written, new(time.Time)},
		{file.ActivatedAt, new(time.Time)},
		{file.EffectiveBy, &s.EffectiveBy},
		{file.Backfill.From, new(time.Time)},
		{file.Backfill.RequestedAt, new(time.Time)},
		{file.Backfill.CompletedAt, &s.CompletedAt},
		{file.Backfill.NextRequestAt, &s.NextRequestAt},
	} {
		if t.v == nil {
			continue
		}
		v, err := time.Parse(cost.TimeLayout, *t.v)
		if err != nil {
			return nil
		}
		*t.out = v.UTC()
	}
	if s.Backfill == cost.BackfillCompleted && s.CompletedAt.IsZero() ||
		s.Backfill == cost.BackfillWaiting && s.NextRequestAt.IsZero() {
		return nil
	}
	return s
}
