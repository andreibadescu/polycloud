// Package cli runs the cloud CLIs the cost report reads with (cost-report plan 3.16): aws, az, bq and gcloud, found
// on PATH and run as argv lists, never through a shell, with empty stdin, a timeout and a cap on stdout. A failed
// call is described by its CLI and subcommand and an error code taken from its stderr, which is kept in memory only
// and never printed.
package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"
)

// Runner runs one CLI call. err is one of the runner's own endings, or nil when the CLI ran to its end, whatever
// its exit code.
type Runner interface {
	Run(ctx context.Context, name string, args []string) (stdout []byte, stderr []byte, exitCode int, err error)
}

// Ending is a call the runner ended itself. A call the runner ended has no stderr in a known form, so the ending
// prints as a fixed word in place of a stderr code.
type Ending string

func (e Ending) Error() string { return string(e) }

// The runner's own endings.
const (
	// EndTimeout: the runner killed the call at its time limit, the usual sign of a network problem.
	EndTimeout Ending = "timeout"
	// EndOutputOverCap: stdout passed its cap, the sign of a wrong table or export.
	EndOutputOverCap Ending = "output-over-cap"
	// EndCLIMissing: the CLI isn't on PATH, or couldn't be started.
	EndCLIMissing Ending = "cli-missing"
)

// The limits of a call (plan 3.16, section 4).
const (
	MetadataTimeout = 120 * time.Second
	LongTimeout     = 600 * time.Second
	StdoutCap       = 64 << 20
	// stderrKept is how much of stderr is kept to read a code from; the rest is dropped.
	stderrKept = 1 << 20
	// waitDelay bounds the wait for the call's output once it has been killed or has exited.
	waitDelay = 2 * time.Second
)

// clis are the only CLIs the runner runs.
var clis = map[string]bool{"aws": true, "az": true, "bq": true, "gcloud": true}

// Exec runs the CLIs found on PATH. The timeouts and the cap are fields, so tests can shorten them.
type Exec struct {
	MetadataTimeout time.Duration // metadata calls
	LongTimeout     time.Duration // downloads and queries
	StdoutCap       int
}

// NewExec returns a runner with the plan's limits.
func NewExec() *Exec {
	return &Exec{MetadataTimeout: MetadataTimeout, LongTimeout: LongTimeout, StdoutCap: StdoutCap}
}

// long reports whether a call is a download or a query, which get the longer timeout: aws s3api get-object, az
// storage blob download and bq query (bq's global flags come before its subcommand).
func long(name string, args []string) bool {
	switch name {
	case "aws":
		return len(args) >= 2 && args[0] == "s3api" && args[1] == "get-object"
	case "az":
		return len(args) >= 3 && args[0] == "storage" && args[1] == "blob" && args[2] == "download"
	case "bq":
		for _, a := range args {
			if len(a) == 0 || a[0] != '-' {
				return a == "query"
			}
		}
	}
	return false
}

// Run runs name with args: standard input empty, the environment inherited plus an empty AWS_PAGER, stdout capped
// and stderr kept in memory only. On its time limit or when stdout passes its cap, the call's whole process group is
// killed.
func (e *Exec) Run(ctx context.Context, name string, args []string) ([]byte, []byte, int, error) {
	if !clis[name] {
		return nil, nil, -1, EndCLIMissing
	}
	path, err := exec.LookPath(name)
	if err != nil {
		return nil, nil, -1, EndCLIMissing
	}
	timeout := e.MetadataTimeout
	if long(name, args) {
		timeout = e.LongTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Env = append(os.Environ(), "AWS_PAGER=")
	stdout := &capped{limit: e.StdoutCap, cancel: cancel}
	stderr := &capped{limit: stderrKept, drop: true}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = waitDelay

	runErr := cmd.Run()
	switch {
	case stdout.isOver():
		return nil, nil, -1, EndOutputOverCap
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return nil, nil, -1, EndTimeout
	}
	if runErr != nil {
		var exitErr *exec.ExitError
		if !errors.As(runErr, &exitErr) {
			return nil, nil, -1, EndCLIMissing
		}
		return stdout.bytes(), stderr.bytes(), exitErr.ExitCode(), nil
	}
	return stdout.bytes(), stderr.bytes(), 0, nil
}

var errOverCap = errors.New("over its cap")

// capped holds a call's output up to limit bytes. Past it, stdout ends the call (cancel) and stderr drops the rest.
type capped struct {
	mu     sync.Mutex
	buf    bytes.Buffer
	limit  int
	drop   bool
	over   bool
	cancel func()
}

func (c *capped) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.buf.Len()+len(p) <= c.limit {
		return c.buf.Write(p)
	}
	if c.drop {
		c.buf.Write(p[:c.limit-c.buf.Len()])
		return len(p), nil
	}
	if !c.over {
		c.over = true
		c.cancel()
	}
	return 0, errOverCap
}

func (c *capped) isOver() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.over
}

func (c *capped) bytes() []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	return bytes.Clone(c.buf.Bytes())
}

// Failure is a failed call: the CLI exited with a code other than 0, or the runner ended it. It prints as the CLI
// and subcommand with the error code, such as "az storage blob list failed, code AuthorizationPermissionMismatch",
// or with the runner's ending, such as "aws s3api get-object failed, timeout". Its stderr is never printed.
type Failure struct {
	Command string // the CLI and its subcommand, a fixed text
	Code    string // the error code from stderr, unrecognised, or the runner's ending
	Ended   bool   // the runner ended the call
	stderr  []byte
}

func (f *Failure) Error() string {
	if f.Ended {
		return f.Command + " failed, " + f.Code
	}
	return f.Command + " failed, code " + f.Code
}

// StderrHas reports whether the failed call's stderr holds s, such as "(NoSuchKey)".
func (f *Failure) StderrHas(s string) bool {
	return bytes.Contains(f.stderr, []byte(s))
}

// Call runs the CLI name with args and returns its stdout when it exits 0, or a *Failure. command is the CLI and
// its subcommand as printed, a fixed text that never holds a value read from a cloud.
func Call(ctx context.Context, r Runner, command, name string, args ...string) ([]byte, error) {
	stdout, stderr, code, err := r.Run(ctx, name, args)
	if err != nil {
		var end Ending
		if !errors.As(err, &end) {
			end = EndCLIMissing
		}
		return nil, &Failure{Command: command, Code: string(end), Ended: true}
	}
	if code != 0 {
		return nil, &Failure{Command: command, Code: Code(name, stderr), stderr: stderr}
	}
	return stdout, nil
}
