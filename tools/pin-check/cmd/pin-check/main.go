// Command pin-check proves REPO-4 across the repository: every pin in its exact form, consistent, and released at
// least 7 days ago, except an entry of contracts/pin-exceptions.yaml that cites a critical advisory.
//
//	pin-check [-root <dir>] [-metadata <file>] [-expect <file>]
//
// With -metadata it reads the release facts from that JSON file (recorded mode); without it, from the servers that
// recorded each release (live mode). With -expect it exits 0 only if the printed violation and exception lines
// equal the file's lines, as sorted lists. Exit status: 0 with no violation, 1 with any, an -expect mismatch or a
// network stop, 2 for a usage error, an unreadable root or a malformed metadata or expect file.
//
// In CI only, PIN_CHECK_GITHUB_TOKEN holds the job's GitHub token. pin-check reads it once, removes it from its
// environment, sends it to api.github.com alone, and replaces its value with *** in everything it prints.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/andreibadescu/polycloud/tools/pin-check/internal/age"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/check"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/live"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/meta"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/report"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/scan"
)

// tokenEnv names the variable that holds the CI job's GitHub token.
const tokenEnv = "PIN_CHECK_GITHUB_TOKEN"

// env is what a run takes from outside its arguments: the clock, and in tests the live source's stand-ins for the
// network.
type env struct {
	now  func() time.Time
	live live.Options
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, env{now: time.Now}))
}

func run(args []string, stdout, stderr io.Writer, e env) int {
	token := os.Getenv(tokenEnv)
	os.Unsetenv(tokenEnv)
	stdout, stderr = redact(stdout, token), redact(stderr, token)
	if strings.IndexFunc(token, func(r rune) bool { return r <= ' ' || r > '~' }) >= 0 {
		fmt.Fprintln(stderr, "pin-check: "+tokenEnv+" holds a character no token holds")
		return 2
	}

	fl := flag.NewFlagSet("pin-check", flag.ContinueOnError)
	fl.SetOutput(stderr)
	root := fl.String("root", ".", "the repository root")
	metadata := fl.String("metadata", "", "recorded release facts (JSON); without it, live mode")
	expect := fl.String("expect", "", "the expected violation and exception lines")
	if err := fl.Parse(args); err != nil {
		return 2
	}
	if fl.NArg() > 0 {
		fmt.Fprintln(stderr, "usage: pin-check [-root <dir>] [-metadata <file>] [-expect <file>]")
		return 2
	}
	today := age.Today(e.now())

	var src meta.Source
	var lv *live.Source
	mode := "recorded"
	if *metadata == "" {
		o := e.live
		o.Token = token
		lv = live.New(o, today)
		src, mode = lv, "live"
	} else {
		rec, err := meta.LoadRecorded(*metadata)
		if err != nil {
			fmt.Fprintf(stderr, "pin-check: malformed metadata file %s: %v\n", *metadata, err)
			return 2
		}
		src = rec
	}

	var want []string
	if *expect != "" {
		data, err := os.ReadFile(*expect)
		if err != nil {
			fmt.Fprintf(stderr, "pin-check: %v\n", err)
			return 2
		}
		want = scan.SplitLines(string(data))
	}

	res, err := check.Run(*root, src, today)
	if err != nil {
		fmt.Fprintf(stderr, "pin-check: unreadable root: %v\n", err)
		return 2
	}
	got := res.Report.Lines()
	for _, l := range got {
		fmt.Fprintln(stdout, l)
	}
	n := res.Report.Violations()
	down, connected, failed := false, 0, 0
	if lv != nil {
		down, connected, failed = lv.Network()
	}
	switch {
	case down && connected == 0:
		fmt.Fprintf(stdout, "pin-check: network unreachable: no lookup connected (%s)\n", mode)
	case down:
		fmt.Fprintf(stdout, "pin-check: network lost: %d lookups had connected, then %d in a row failed (%s)\n", connected, failed, mode)
	case n == 0:
		fmt.Fprintf(stdout, "pin-check: ok: %s (%s)\n", res.Counts, mode)
	default:
		fmt.Fprintf(stdout, "pin-check: %d violations (%s)\n", n, mode)
	}

	if *expect == "" {
		if n > 0 || down {
			return 1
		}
		return 0
	}
	missing, extra := report.Diff(got, want)
	if len(missing) == 0 && len(extra) == 0 && !down {
		fmt.Fprintf(stdout, "pin-check: expect ok: %s\n", *root)
		return 0
	}
	fmt.Fprintf(stdout, "pin-check: expect FAILED: %s\n", *root)
	for _, l := range missing {
		fmt.Fprintln(stdout, "missing: "+l)
	}
	for _, l := range extra {
		fmt.Fprintln(stdout, "extra: "+l)
	}
	return 1
}

// redactor replaces a secret's value with *** in everything written through it.
type redactor struct {
	w      io.Writer
	secret []byte
}

func (r redactor) Write(p []byte) (int, error) {
	if _, err := r.w.Write(bytes.ReplaceAll(p, r.secret, []byte("***"))); err != nil {
		return 0, err
	}
	return len(p), nil
}

// redact returns w with every occurrence of secret replaced by ***, or w itself when there is no secret.
func redact(w io.Writer, secret string) io.Writer {
	if secret == "" {
		return w
	}
	return redactor{w: w, secret: []byte(secret)}
}
