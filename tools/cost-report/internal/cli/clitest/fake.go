// Package clitest holds the cost report's fake CLI runner and fake Cost Explorer, for tests only (cost-report plan
// 3.16). The fake answers from a table keyed by the exact argv, so the tests pin every flag; an argv not in the
// table fails the test. It sits outside testdata/ so go vet covers it, and isn't a cmd/<name> package, so make
// tools-build never builds it.
package clitest

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andreibadescu/polycloud/tools/cost-report/internal/cli"
)

// Tmp stands for any temporary path in an argv: a path under the fake's temporary root.
const Tmp = "<tmp>"

// Answer is what one call gives.
type Answer struct {
	Stdout string
	Stderr string
	Exit   int
	End    cli.Ending // a runner ending instead of an answer
	File   string     // for downloads: a fixture copied to the call's temporary path
	Gzip   bool       // File is compressed with gzip as it is copied
}

// Fake is a cli.Runner that answers from its table and records every call.
type Fake struct {
	t        testing.TB
	tmpRoot  string
	answers  map[string]Answer
	handlers []func(name string, args []string) (Answer, bool)
	calls    []string
}

// New returns a fake whose temporary paths are those under tmpRoot.
func New(t testing.TB, tmpRoot string) *Fake {
	return &Fake{t: t, tmpRoot: filepath.Clean(tmpRoot) + string(filepath.Separator), answers: map[string]Answer{}}
}

func key(name string, args []string) string {
	return name + " " + strings.Join(args, " ")
}

// On sets the answer to the call name args, written with Tmp for its temporary path. A later On for the same argv
// replaces the earlier answer.
func (f *Fake) On(a Answer, name string, args ...string) {
	f.answers[key(name, args)] = a
}

// Answer gives the answer set for the call name args, to edit in a variant.
func (f *Fake) Answer(name string, args ...string) (Answer, bool) {
	a, ok := f.answers[key(name, args)]
	return a, ok
}

// Drop removes the answer to the call name args, so the call fails the test.
func (f *Fake) Drop(name string, args ...string) {
	delete(f.answers, key(name, args))
}

// Handle adds a handler for calls the table doesn't hold. It returns false for calls it doesn't answer.
func (f *Fake) Handle(h func(name string, args []string) (Answer, bool)) {
	f.handlers = append(f.handlers, h)
}

// tableEntry is one call of a JSON table file.
type tableEntry struct {
	Call       []string        `json:"call"`
	Stdout     json.RawMessage `json:"stdout"`
	StdoutFile string          `json:"stdoutFile"`
	Stderr     string          `json:"stderr"`
	Exit       int             `json:"exit"`
	File       string          `json:"file"`
	Gzip       bool            `json:"gzip"`
}

// Load adds the calls of a JSON table file: a list of {call, stdout, stdoutFile, stderr, exit, file, gzip}. call is
// the CLI and its argv, where an argument "@file:<path>" stands for that file's text without its last newline, such
// as a golden query; stdout is a JSON value printed as written (a string is printed as its text), or stdoutFile a
// file printed as is; file is a download's fixture. Paths are relative to the table file.
func (f *Fake) Load(path string) {
	f.t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		f.t.Fatalf("clitest: %v", err)
	}
	var entries []tableEntry
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&entries); err != nil {
		f.t.Fatalf("clitest: %s: %v", path, err)
	}
	for i, e := range entries {
		if len(e.Call) == 0 {
			f.t.Fatalf("clitest: %s: entry %d has no call", path, i+1)
		}
		dir := filepath.Dir(path)
		call := append([]string(nil), e.Call...)
		for j, arg := range call {
			if name, ok := strings.CutPrefix(arg, "@file:"); ok {
				call[j] = strings.TrimSuffix(f.read(filepath.Join(dir, name)), "\n")
			}
		}
		a := Answer{Stderr: e.Stderr, Exit: e.Exit, Gzip: e.Gzip}
		if e.StdoutFile != "" {
			a.Stdout = f.read(filepath.Join(dir, e.StdoutFile))
		}
		if len(e.Stdout) > 0 {
			var s string
			if json.Unmarshal(e.Stdout, &s) == nil {
				a.Stdout = s
			} else {
				a.Stdout = string(e.Stdout)
			}
		}
		if e.File != "" {
			a.File = filepath.Join(dir, e.File)
		}
		f.On(a, call[0], call[1:]...)
	}
}

// read gives a fixture file's text.
func (f *Fake) read(path string) string {
	f.t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		f.t.Fatalf("clitest: %v", err)
	}
	return string(data)
}

// Run answers one call. Each argument under the temporary root is matched as Tmp, and a download's fixture is
// copied to it.
func (f *Fake) Run(_ context.Context, name string, args []string) ([]byte, []byte, int, error) {
	f.t.Helper()
	shown := make([]string, len(args))
	var paths []string
	for i, a := range args {
		shown[i] = a
		if strings.HasPrefix(a, f.tmpRoot) {
			shown[i] = Tmp
			paths = append(paths, a)
		}
	}
	k := key(name, shown)
	f.calls = append(f.calls, k)
	a, ok := f.answers[k]
	for _, h := range f.handlers {
		if ok {
			break
		}
		a, ok = h(name, shown)
	}
	if !ok {
		f.t.Errorf("clitest: a call not in the table: %s", k)
		return nil, nil, 1, nil
	}
	if a.End != "" {
		return nil, nil, -1, a.End
	}
	if a.File != "" {
		if len(paths) != 1 {
			f.t.Fatalf("clitest: %s: a download needs exactly one temporary path", k)
		}
		f.copy(a.File, paths[0], a.Gzip)
	}
	return []byte(a.Stdout), []byte(a.Stderr), a.Exit, nil
}

func (f *Fake) copy(from, to string, gz bool) {
	f.t.Helper()
	data, err := os.ReadFile(from)
	if err != nil {
		f.t.Fatalf("clitest: %v", err)
	}
	if gz {
		var b bytes.Buffer
		w := gzip.NewWriter(&b)
		if _, err := w.Write(data); err != nil {
			f.t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			f.t.Fatal(err)
		}
		data = b.Bytes()
	}
	if err := os.WriteFile(to, data, 0o600); err != nil {
		f.t.Fatalf("clitest: %v", err)
	}
}

// Calls lists every call so far, each as the CLI and its argv joined by spaces, with Tmp for temporary paths.
func (f *Fake) Calls() []string {
	return append([]string(nil), f.calls...)
}

// Count counts the calls so far that start with prefix, such as "aws ce ".
func (f *Fake) Count(prefix string) int {
	n := 0
	for _, c := range f.calls {
		if strings.HasPrefix(c, prefix) {
			n++
		}
	}
	return n
}

// Reset forgets the calls so far, as between two runs.
func (f *Fake) Reset() {
	f.calls = nil
}

// CLIError is a failed AWS call's stderr in the CLI's form, holding a fixture account's ARN, so a test can check
// that no stderr ever reaches an output.
func CLIError(code, operation string) string {
	return "\naws: [ERROR]: An error occurred (" + code + ") when calling the " + operation +
		" operation: User: arn:aws:sts::111122223333:assumed-role/pc-aws0-costread/fixture-session is not authorized\n"
}

// TagKeys are the seven mandatory tag keys, in rules.yaml's order.
var TagKeys = []string{"project", "session", "site", "tenant", "package", "stack", "expires"}

// KeyState is a tag key's state in the fake Cost Explorer.
type KeyState int

// A key hasn't appeared, is inactive or is active.
const (
	Missing KeyState = iota
	Inactive
	Active
)

// The Cost Explorer operations the fake answers, by their CLI names.
const (
	OpListTags = "list-cost-allocation-tags"
	OpUpdate   = "update-cost-allocation-tags-status"
	OpHistory  = "list-cost-allocation-tag-backfill-history"
	OpStart    = "start-cost-allocation-tag-backfill"
)

var apiNames = map[string]string{
	OpListTags: "ListCostAllocationTags",
	OpUpdate:   "UpdateCostAllocationTagsStatus",
	OpHistory:  "ListCostAllocationTagBackfillHistory",
	OpStart:    "StartCostAllocationTagBackfill",
}

// CostExplorer is a fake Cost Explorer: the seven keys' states and the backfill requests. It answers the four
// operations in the API's response shape, which the CLI prints as is, applies updates and requests, and counts the
// calls it answers.
type CostExplorer struct {
	Keys        map[string]KeyState
	LastUpdated map[string]string // each key's LastUpdatedDate, as written; empty leaves it out
	// Backfills are the backfill requests, oldest first, each a map of field to value as written; a missing field
	// is left out.
	Backfills []map[string]string
	// Now stamps updates and new backfill requests.
	Now string
	// Fail answers an operation with this error code on stderr instead.
	Fail map[string]string
	// UpdateErrors are the Errors entries the update answers with, applying nothing, when set.
	UpdateErrors []map[string]string
	// NextToken adds a NextToken to the history answer.
	NextToken bool
	requests  int
}

// NewCostExplorer returns a fake whose seven keys all have state s, stamped with LastUpdatedDate updated.
func NewCostExplorer(s KeyState, updated, now string) *CostExplorer {
	c := &CostExplorer{Keys: map[string]KeyState{}, LastUpdated: map[string]string{}, Now: now, Fail: map[string]string{}}
	for _, k := range TagKeys {
		c.Keys[k] = s
		if s != Missing {
			c.LastUpdated[k] = updated
		}
	}
	return c
}

// Requests counts the Cost Explorer calls answered since the last ResetRequests.
func (c *CostExplorer) Requests() int { return c.requests }

// ResetRequests starts a new run's count.
func (c *CostExplorer) ResetRequests() { c.requests = 0 }

// Install adds the fake to f, answering aws ce calls in the exact forms of plan 3.13.
func (c *CostExplorer) Install(f *Fake) {
	f.Handle(c.answer)
}

var ceTail = []string{"--region", "us-east-1", "--output", "json", "--no-cli-pager"}

func (c *CostExplorer) answer(name string, args []string) (Answer, bool) {
	if name != "aws" || len(args) < 2+len(ceTail) || args[0] != "ce" {
		return Answer{}, false
	}
	op := args[1]
	mid, tail := args[2:len(args)-len(ceTail)], args[len(args)-len(ceTail):]
	if strings.Join(tail, " ") != strings.Join(ceTail, " ") {
		return Answer{}, false
	}
	var out any
	switch op {
	case OpListTags:
		if strings.Join(mid, " ") != "--tag-keys "+strings.Join(TagKeys, " ")+" --type UserDefined --no-paginate" {
			return Answer{}, false
		}
		out = c.listTags()
	case OpUpdate:
		if _, ok := updateKeys(mid); !ok {
			return Answer{}, false
		}
		out = c.updateAnswer()
	case OpHistory:
		if strings.Join(mid, " ") != "--max-results 1000 --no-paginate" {
			return Answer{}, false
		}
		h := map[string]any{"BackfillRequests": c.Backfills}
		if c.Backfills == nil {
			h["BackfillRequests"] = []map[string]string{}
		}
		if c.NextToken {
			h["NextToken"] = "fixture-next-token"
		}
		out = h
	case OpStart:
		if len(mid) != 2 || mid[0] != "--backfill-from" {
			return Answer{}, false
		}
		out = c.start(mid[1])
	default:
		return Answer{}, false
	}
	c.requests++
	if code := c.Fail[op]; code != "" {
		return Answer{Stderr: CLIError(code, apiNames[op]), Exit: 254}, true
	}
	if op == OpUpdate && c.UpdateErrors == nil {
		keys, _ := updateKeys(mid)
		for _, k := range keys {
			c.Keys[k] = Active
			c.LastUpdated[k] = c.Now
		}
	}
	if op == OpStart {
		c.Backfills = append(c.Backfills, out.(map[string]any)["BackfillRequest"].(map[string]string))
	}
	data, err := json.MarshalIndent(out, "", "    ")
	if err != nil {
		panic(err)
	}
	return Answer{Stdout: string(data) + "\n"}, true
}

func (c *CostExplorer) listTags() any {
	tags := []map[string]string{
		// Entries for other keys or types, which activate-tags ignores.
		{"TagKey": "Name", "Type": "UserDefined", "Status": "Inactive"},
		{"TagKey": "session", "Type": "AWSGenerated", "Status": "Inactive"},
	}
	for _, k := range TagKeys {
		s := c.Keys[k]
		if s == Missing {
			continue
		}
		e := map[string]string{"TagKey": k, "Type": "UserDefined", "Status": "Inactive"}
		if s == Active {
			e["Status"] = "Active"
		}
		if u := c.LastUpdated[k]; u != "" {
			e["LastUpdatedDate"] = u
		}
		tags = append(tags, e)
	}
	return map[string]any{"CostAllocationTags": tags}
}

// updateKeys reads the update's entries: --cost-allocation-tags-status TagKey=<k>,Status=Active ..., 1 to 20 of them.
func updateKeys(mid []string) ([]string, bool) {
	if len(mid) < 2 || len(mid) > 21 || mid[0] != "--cost-allocation-tags-status" {
		return nil, false
	}
	var keys []string
	for _, e := range mid[1:] {
		k, ok := strings.CutPrefix(e, "TagKey=")
		if !ok {
			return nil, false
		}
		k, ok = strings.CutSuffix(k, ",Status=Active")
		if !ok || k == "" {
			return nil, false
		}
		keys = append(keys, k)
	}
	return keys, true
}

func (c *CostExplorer) updateAnswer() any {
	errs := c.UpdateErrors
	if errs == nil {
		errs = []map[string]string{}
	}
	return map[string]any{"Errors": errs}
}

func (c *CostExplorer) start(from string) any {
	return map[string]any{"BackfillRequest": map[string]string{
		"BackfillFrom":   from,
		"RequestedAt":    c.Now,
		"BackfillStatus": "PROCESSING",
		"LastUpdatedAt":  c.Now,
	}}
}
