package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// stub writes an executable shell script named name in dir.
func stub(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func testExec() *Exec {
	return &Exec{MetadataTimeout: 10 * time.Second, LongTimeout: 10 * time.Second, StdoutCap: 1024}
}

// TestRunner checks the runner with stub CLIs in a temporary directory on a test PATH.
func TestRunner(t *testing.T) {
	dir := t.TempDir()
	// The stub prints its argv one per line, then says whether its standard input held anything, using only shell
	// built-ins. It exits with the code in its environment's STUB_EXIT, when set.
	stub(t, dir, "aws", `for a in "$@"; do printf '%s\n' "$a"; done
if read -r line; then echo stdin-not-empty; else echo stdin-empty; fi
printf 'pager=[%s]\n' "${AWS_PAGER-unset}"
echo "An error occurred (AccessDenied) when calling it" >&2
exit "${STUB_EXIT:-0}"`)
	stub(t, dir, "az", `i=0; while [ $i -lt 200 ]; do printf '0123456789'; i=$((i+1)); done`)
	stub(t, dir, "gcloud", `exec /bin/sleep 30`)
	stub(t, dir, "bq", `/bin/sleep 30; echo late`)
	t.Setenv("PATH", dir)
	t.Setenv("AWS_PAGER", "less")

	t.Run("argv as given, stdin empty, AWS_PAGER empty", func(t *testing.T) {
		args := []string{"s3api", "get-object", "--key", "a key with spaces; $(not run) 'quoted'", "*", ""}
		out, errOut, code, err := testExec().Run(context.Background(), "aws", args)
		if err != nil || code != 0 {
			t.Fatalf("code %d, err %v", code, err)
		}
		want := strings.Join(args, "\n") + "\nstdin-empty\npager=[]\n"
		if string(out) != want {
			t.Errorf("stdout\n%q\nwant\n%q", out, want)
		}
		if !strings.Contains(string(errOut), "AccessDenied") {
			t.Errorf("stderr %q", errOut)
		}
	})
	t.Run("exit code kept", func(t *testing.T) {
		t.Setenv("STUB_EXIT", "254")
		_, _, code, err := testExec().Run(context.Background(), "aws", []string{"sts", "get-caller-identity"})
		if err != nil || code != 254 {
			t.Errorf("code %d, err %v", code, err)
		}
	})
	t.Run("stdout over its cap", func(t *testing.T) {
		out, _, _, err := testExec().Run(context.Background(), "az", []string{"account", "show"})
		if !errors.Is(err, EndOutputOverCap) || out != nil {
			t.Errorf("err %v, %d bytes", err, len(out))
		}
	})
	t.Run("timeout", func(t *testing.T) {
		for _, c := range []struct {
			name string
			args []string
		}{
			{"gcloud", []string{"projects", "list"}},
			{"bq", []string{"--format=json", "query", "SELECT 1"}},
		} {
			e := testExec()
			e.MetadataTimeout, e.LongTimeout = time.Second, time.Second
			start := time.Now()
			_, _, _, err := e.Run(context.Background(), c.name, c.args)
			if !errors.Is(err, EndTimeout) {
				t.Errorf("%s: err %v", c.name, err)
			}
			if d := time.Since(start); d > 10*time.Second {
				t.Errorf("%s: took %v", c.name, d)
			}
		}
	})
	t.Run("missing CLI", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		if _, _, _, err := testExec().Run(context.Background(), "aws", nil); !errors.Is(err, EndCLIMissing) {
			t.Errorf("err %v", err)
		}
	})
	t.Run("only the four CLIs", func(t *testing.T) {
		stub(t, dir, "sh2", "echo ran")
		if _, _, _, err := testExec().Run(context.Background(), "sh2", nil); !errors.Is(err, EndCLIMissing) {
			t.Errorf("err %v", err)
		}
	})
}

func TestLong(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want bool
	}{
		{"aws", []string{"s3api", "get-object", "--bucket", "b"}, true},
		{"aws", []string{"s3api", "get-bucket-tagging", "--key", "get-object"}, false},
		{"az", []string{"storage", "blob", "download", "--name", "n"}, true},
		{"az", []string{"storage", "blob", "list", "--prefix", "download"}, false},
		{"bq", []string{"--format=json", "--headless", "--quiet", "--project_id=p", "query", "--use_legacy_sql=false"}, true},
		{"bq", []string{"--format=json", "--project_id=p", "ls", "query"}, false},
		{"gcloud", []string{"projects", "list"}, false},
	}
	for _, c := range cases {
		if got := long(c.name, c.args); got != c.want {
			t.Errorf("%s %v: %v", c.name, c.args, got)
		}
	}
}

// fixed is a runner with one answer.
type fixed struct {
	stdout, stderr string
	code           int
	err            error
}

func (f fixed) Run(context.Context, string, []string) ([]byte, []byte, int, error) {
	return []byte(f.stdout), []byte(f.stderr), f.code, f.err
}

func TestCall(t *testing.T) {
	ctx := context.Background()
	out, err := Call(ctx, fixed{stdout: "{}"}, "aws sts get-caller-identity", "aws")
	if err != nil || string(out) != "{}" {
		t.Errorf("success: %q %v", out, err)
	}
	_, err = Call(ctx, fixed{stderr: "\naws: [ERROR]: An error occurred (NoSuchKey) when calling the GetObject operation: The key s3://b/k", code: 254},
		"aws s3api get-object", "aws")
	var f *Failure
	if !errors.As(err, &f) || err.Error() != "aws s3api get-object failed, code NoSuchKey" || !f.StderrHas("(NoSuchKey)") {
		t.Errorf("failure: %v", err)
	}
	if strings.Contains(err.Error(), "s3://") {
		t.Error("a failure printed its stderr")
	}
	_, err = Call(ctx, fixed{err: EndTimeout}, "bq query", "bq")
	if err == nil || err.Error() != "bq query failed, timeout" {
		t.Errorf("ending: %v", err)
	}
	_, err = Call(ctx, fixed{err: errors.New("exec: some library text")}, "az account show", "az")
	if err == nil || err.Error() != "az account show failed, cli-missing" {
		t.Errorf("other error: %v", err)
	}
}
