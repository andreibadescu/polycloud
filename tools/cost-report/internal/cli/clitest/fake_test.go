package clitest

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andreibadescu/polycloud/tools/cost-report/internal/cli"
)

// recorder catches a fake's test failures, so a test can check that an unknown call fails.
type recorder struct {
	testing.TB
	failed bool
}

func (r *recorder) Errorf(string, ...any) { r.failed = true }
func (r *recorder) Helper()               {}

func TestFake(t *testing.T) {
	root := t.TempDir()
	fixture := filepath.Join(t.TempDir(), "data.csv")
	if err := os.WriteFile(fixture, []byte("a,b\n1,2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f := New(t, root)
	f.On(Answer{Stdout: `{"ok":true}`}, "aws", "sts", "get-caller-identity")
	f.On(Answer{File: fixture, Gzip: true}, "aws", "s3api", "get-object", "--key", "k", Tmp)
	f.On(Answer{Stderr: "boom", Exit: 254}, "aws", "s3api", "get-bucket-tagging")
	f.On(Answer{End: cli.EndTimeout}, "bq", "query")

	out, _, code, err := f.Run(context.Background(), "aws", []string{"sts", "get-caller-identity"})
	if string(out) != `{"ok":true}` || code != 0 || err != nil {
		t.Errorf("answer: %q %d %v", out, code, err)
	}
	dest := filepath.Join(root, "x", "file.csv.gz")
	if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := f.Run(context.Background(), "aws", []string{"s3api", "get-object", "--key", "k", dest}); err != nil {
		t.Fatal(err)
	}
	gz, err := os.Open(dest)
	if err != nil {
		t.Fatal(err)
	}
	defer gz.Close()
	z, err := gzip.NewReader(gz)
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := io.ReadAll(z); string(data) != "a,b\n1,2\n" {
		t.Errorf("download: %q", data)
	}
	if _, errOut, code, _ := f.Run(context.Background(), "aws", []string{"s3api", "get-bucket-tagging"}); code != 254 || string(errOut) != "boom" {
		t.Errorf("failure: %d %q", code, errOut)
	}
	if _, _, _, err := f.Run(context.Background(), "bq", []string{"query"}); err != cli.EndTimeout {
		t.Errorf("ending: %v", err)
	}
	want := []string{"aws sts get-caller-identity", "aws s3api get-object --key k <tmp>", "aws s3api get-bucket-tagging", "bq query"}
	if got := f.Calls(); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("calls %q", got)
	}
	if f.Count("aws s3api ") != 2 {
		t.Errorf("count %d", f.Count("aws s3api "))
	}

	r := &recorder{TB: t}
	unknown := New(r, root)
	unknown.Run(context.Background(), "aws", []string{"sts", "get-caller-identity", "--extra"})
	if !r.failed {
		t.Error("a call not in the table didn't fail the test")
	}
}

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	for name, text := range map[string]string{
		"q.sql":    "SELECT 1\n",
		"out.json": `[{"n":"1"}]`,
		"table.json": `[
  {"call": ["bq", "query", "@file:q.sql"], "stdoutFile": "out.json"},
  {"call": ["gcloud", "config", "get"], "stdout": "\"a@b\"\n"},
  {"call": ["aws", "sts"], "stdout": {"Account": "1"}, "stderr": "e", "exit": 3}
]`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	f := New(t, t.TempDir())
	f.Load(filepath.Join(dir, "table.json"))
	if out, _, _, _ := f.Run(context.Background(), "bq", []string{"query", "SELECT 1"}); string(out) != `[{"n":"1"}]` {
		t.Errorf("stdoutFile and @file: %q", out)
	}
	if out, _, _, _ := f.Run(context.Background(), "gcloud", []string{"config", "get"}); string(out) != "\"a@b\"\n" {
		t.Errorf("string stdout: %q", out)
	}
	out, errOut, code, _ := f.Run(context.Background(), "aws", []string{"sts"})
	if string(out) != `{"Account": "1"}` || string(errOut) != "e" || code != 3 {
		t.Errorf("JSON stdout: %q %q %d", out, errOut, code)
	}
}

func TestCostExplorer(t *testing.T) {
	f := New(t, t.TempDir())
	ce := NewCostExplorer(Inactive, "2026-12-01T00:00:00Z", "2026-12-17T06:30:00Z")
	ce.Keys["expires"] = Missing
	ce.Install(f)
	run := func(args ...string) map[string]any {
		t.Helper()
		out, errOut, code, err := f.Run(context.Background(), "aws", append(args, ceTail...))
		if err != nil || code != 0 {
			t.Fatalf("%v: %d %v %s", args, code, err, errOut)
		}
		var v map[string]any
		if err := json.Unmarshal(out, &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	list := run("ce", OpListTags, "--tag-keys", "project", "session", "site", "tenant", "package", "stack", "expires",
		"--type", "UserDefined", "--no-paginate")
	tags := list["CostAllocationTags"].([]any)
	if len(tags) != 2+6 {
		t.Errorf("%d tags", len(tags))
	}
	run("ce", OpUpdate, "--cost-allocation-tags-status", "TagKey=project,Status=Active", "TagKey=site,Status=Active")
	if ce.Keys["project"] != Active || ce.Keys["site"] != Active || ce.Keys["session"] != Inactive ||
		ce.LastUpdated["project"] != "2026-12-17T06:30:00Z" {
		t.Errorf("update not applied: %v %v", ce.Keys, ce.LastUpdated)
	}
	run("ce", OpStart, "--backfill-from", "2026-12-01T00:00:00Z")
	h := run("ce", OpHistory, "--max-results", "1000", "--no-paginate")
	reqs := h["BackfillRequests"].([]any)
	if len(reqs) != 1 || reqs[0].(map[string]any)["BackfillFrom"] != "2026-12-01T00:00:00Z" {
		t.Errorf("history %v", h)
	}
	if ce.Requests() != 4 {
		t.Errorf("%d requests", ce.Requests())
	}
	ce.Fail[OpStart] = "BackfillLimitExceededException"
	_, errOut, code, _ := f.Run(context.Background(), "aws", append([]string{"ce", OpStart, "--backfill-from", "2026-12-01T00:00:00Z"}, ceTail...))
	if code != 254 || !bytes.Contains(errOut, []byte("(BackfillLimitExceededException) when calling the StartCostAllocationTagBackfill")) ||
		len(ce.Backfills) != 1 {
		t.Errorf("failure: %d %q %d", code, errOut, len(ce.Backfills))
	}
	ce.ResetRequests()
	if ce.Requests() != 0 {
		t.Error("reset")
	}

	r := &recorder{TB: t}
	strict := New(r, t.TempDir())
	ce.Install(strict)
	strict.Run(context.Background(), "aws", append([]string{"ce", OpListTags, "--tag-keys", "project"}, ceTail...))
	if !r.failed {
		t.Error("a status call in another form was answered")
	}
}
