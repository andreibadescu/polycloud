package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func clock() time.Time { return time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC) }

func fixture(t *testing.T) (root, metadata string) {
	t.Helper()
	root = t.TempDir()
	wf := filepath.Join(root, ".github", "workflows")
	if err := os.MkdirAll(wf, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wf, "ci.yml"), []byte("jobs:\n  a:\n    steps:\n      - uses: actions/checkout@v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	metadata = filepath.Join(t.TempDir(), "metadata.json")
	if err := os.WriteFile(metadata, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root, metadata
}

func runArgs(args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := run(args, &out, &errOut, env{now: clock})
	return code, out.String(), errOut.String()
}

func TestExitStatus(t *testing.T) {
	root, md := fixture(t)
	line := ".github/workflows/ci.yml:4: action-sha: actions/checkout@v1: not pinned to a full commit SHA"
	code, out, _ := runArgs("-root", root, "-metadata", md)
	if code != 1 || out != line+"\npin-check: 1 violations (recorded)\n" {
		t.Errorf("violation: %d %q", code, out)
	}

	expect := filepath.Join(t.TempDir(), "expected.txt")
	os.WriteFile(expect, []byte(line+"\n"), 0o644)
	code, out, _ = runArgs("-root", root, "-metadata", md, "-expect", expect)
	if code != 0 || !strings.HasSuffix(out, "pin-check: expect ok: "+root+"\n") {
		t.Errorf("expect ok: %d %q", code, out)
	}

	os.WriteFile(expect, []byte("other line\n"), 0o644)
	code, out, _ = runArgs("-root", root, "-metadata", md, "-expect", expect)
	if code != 1 || !strings.Contains(out, "pin-check: expect FAILED: "+root+"\nmissing: other line\nextra: "+line+"\n") {
		t.Errorf("expect failed: %d %q", code, out)
	}

	os.WriteFile(expect, nil, 0o644)
	if code, _, _ = runArgs("-root", root, "-metadata", md, "-expect", expect); code != 1 {
		t.Errorf("empty expect file: %d", code)
	}

	clean := t.TempDir()
	code, out, _ = runArgs("-root", clean, "-metadata", md)
	if code != 0 || !strings.HasPrefix(out, "pin-check: ok: actions 0, images 0") || !strings.HasSuffix(out, "(recorded)\n") {
		t.Errorf("clean: %d %q", code, out)
	}
}

func TestUsageErrors(t *testing.T) {
	root, md := fixture(t)
	bad := filepath.Join(t.TempDir(), "bad.json")
	os.WriteFile(bad, []byte(`{"unknown": 1}`), 0o644)
	cases := [][]string{
		{"-root", root, "-metadata", md, "extra"},
		{"-no-such-flag"},
		{"-root", filepath.Join(root, "missing"), "-metadata", md},
		{"-root", root, "-metadata", bad},
		{"-root", root, "-metadata", md, "-expect", filepath.Join(root, "missing.txt")},
	}
	for _, c := range cases {
		if code, _, _ := runArgs(c...); code != 2 {
			t.Errorf("%q exited %d, not 2", c, code)
		}
	}
}
