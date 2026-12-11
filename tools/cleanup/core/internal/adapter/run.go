package adapter

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"

	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/schema"
)

// Options are the call limits. The command line always uses Defaults; tests set shorter ones.
type Options struct {
	InventoryTimeout, DeleteTimeout, SelfRemoveTimeout time.Duration
	WaitDelay                                          time.Duration // how long Wait waits for pipes after an exit
	MaxOutput                                          int64         // bytes of stdout per call
	MaxLine                                            int           // bytes per line, without its LF
}

// Defaults are the limits of docs/plans/cleanup-core.md section 4.
func Defaults() Options {
	return Options{
		InventoryTimeout:  10 * time.Minute,
		DeleteTimeout:     10 * time.Minute,
		SelfRemoveTimeout: 5 * time.Minute,
		WaitDelay:         10 * time.Second,
		MaxOutput:         64 << 20,
		MaxLine:           1 << 20,
	}
}

// Limit is a call's limit: its timeout plus the WaitDelay. Every call returns within it.
func (o Options) Limit(timeout time.Duration) time.Duration { return timeout + o.WaitDelay }

// Call outcomes.
const (
	OK      = "ok"
	Failed  = "failed"
	Timeout = "timeout"
)

// Call is how a call ended.
type Call struct {
	Outcome     string // OK, Failed or Timeout
	Reason      string // why it didn't end OK, in fixed text
	StderrLines int    // stderr is read and discarded; only its line count is kept
}

// Inventory is an inventory call's end, with its records only when it ended OK.
type Inventory struct {
	Call
	Records []Record
}

// Deletion is a delete call's end, with the results read, which stand however the call ended.
type Deletion struct {
	Call
	Results map[string]Result
}

// SelfRemoval is a self-remove call's end, with the steps read.
type SelfRemoval struct {
	Call
	Steps []Step
}

// Process is the adapter executable of one cloud.
type Process struct {
	Path   string         // dir/cleanup-<cloud>, from Find
	Root   string         // --root, passed on
	Schema *schema.Schema // contracts/inventory-record.schema.json
	Opts   Options
}

// Inventory runs `inventory --root R --mode <mode>`.
func (p *Process) Inventory(ctx context.Context, mode string) Inventory {
	parser := NewInventoryParser(p.Schema)
	call := p.run(ctx, p.Opts.InventoryTimeout, nil, parser.Line, parser.EOF, "inventory", "--root", p.Root, "--mode", mode)
	inv := Inventory{Call: call}
	if call.Outcome == OK {
		inv.Records = parser.Records()
	}
	return inv
}

type deleteMessage struct {
	Version int    `json:"version"`
	Kind    string `json:"kind"`
	ID      string `json:"id"`
	Type    string `json:"type"`
	Region  string `json:"region"`
	Step    int    `json:"step"`
}

// Delete runs `delete --root R --mode <mode>` with the requests on stdin.
func (p *Process) Delete(ctx context.Context, mode string, reqs []Request) Deletion {
	var batch bytes.Buffer
	for _, r := range reqs {
		data, _ := json.Marshal(deleteMessage{1, "delete", r.ID, r.Type, r.Region, r.Step})
		batch.Write(append(data, '\n'))
	}
	parser := newDeleteParser(p.Schema, reqs)
	call := p.run(ctx, p.Opts.DeleteTimeout, batch.Bytes(), parser.line, parser.eof, "delete", "--root", p.Root, "--mode", mode)
	return Deletion{Call: call, Results: parser.results}
}

// SelfRemove runs `self-remove --root R`.
func (p *Process) SelfRemove(ctx context.Context) SelfRemoval {
	parser := &selfRemoveParser{schema: p.Schema}
	call := p.run(ctx, p.Opts.SelfRemoveTimeout, nil, parser.line, parser.eof, "self-remove", "--root", p.Root)
	return SelfRemoval{Call: call, Steps: parser.steps}
}

var errStopped = errors.New("the core stopped reading")

// run runs the adapter once (3.4): in a fresh empty working directory, removed afterwards; with the scrubbed
// environment; in its own process group, which the timeout's Cancel kills; with stdin the null device or an
// in-memory reader holding the whole batch; stdout an io.Pipe read here line by line, and stderr a line counter.
// When it stops reading before EOF it closes its end of the pipe and kills the group at once, so exec is never left
// blocked on an unread pipe. After every call it kills the group once more.
func (p *Process) run(parent context.Context, timeout time.Duration, stdin []byte,
	line func(int, []byte) []Problem, eof func(int) []Problem, args ...string) Call {
	wd, err := os.MkdirTemp("", "cleanup-adapter-")
	if err != nil {
		return Call{Outcome: Failed, Reason: "no working directory"}
	}
	defer os.RemoveAll(wd)
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, p.Path, args...)
	cmd.Dir = wd
	cmd.Env = Environment(os.Environ())
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		killGroup(cmd.Process.Pid)
		return nil
	}
	cmd.WaitDelay = p.Opts.WaitDelay
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	pr, pw := io.Pipe()
	stderr := &lineCounter{}
	cmd.Stdout, cmd.Stderr = pw, stderr
	if err := cmd.Start(); err != nil {
		pw.Close()
		return Call{Outcome: Failed, Reason: "did not start"}
	}
	pid := cmd.Process.Pid
	waited := make(chan error, 1)
	go func() {
		err := cmd.Wait()
		pw.Close()
		waited <- err
	}()

	var problem *Problem
	n, limit, stopped := Scan(pr, p.Opts.MaxLine, p.Opts.MaxOutput, func(n int, data []byte) bool {
		if problems := line(n, data); len(problems) > 0 {
			problem = &problems[0]
			return false
		}
		return true
	})
	if limit != nil {
		problem = limit
	}
	// Read once reading ends: a timeout kills the group, so the output ends after it, and a line the kill cut short
	// is still a timeout, not the protocol error the parser finds in it. A stop the core made for a real problem
	// comes before the deadline.
	timedOut := errors.Is(ctx.Err(), context.DeadlineExceeded) && parent.Err() == nil
	if stopped {
		pr.CloseWithError(errStopped)
		killGroup(pid)
	} else if problems := eof(n + 1); len(problems) > 0 {
		problem = &problems[0]
	}
	waitErr := <-waited
	killGroup(pid)

	call := Call{Outcome: Failed, StderrLines: stderr.lines()}
	switch {
	case timedOut:
		call.Outcome, call.Reason = Timeout, "timeout"
	case stopped:
		call.Reason = problem.String()
	case waitErr == nil && problem == nil:
		call.Outcome = OK
	case errors.Is(waitErr, exec.ErrWaitDelay):
		call.Reason = "output left open"
	case waitErr != nil:
		call.Reason = "exit status"
	default:
		call.Reason = problem.String()
	}
	return call
}

// killGroup sends SIGKILL to the process group pid leads. A group that is gone already is no error.
func killGroup(pid int) {
	if pid > 0 {
		_ = syscall.Kill(-pid, syscall.SIGKILL)
	}
}

// lineCounter counts the lines written to it and discards them, accepting every write without blocking.
type lineCounter struct {
	mu      sync.Mutex
	n       int
	partial bool
}

func (c *lineCounter) Write(b []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, x := range b {
		if x == '\n' {
			c.n++
			c.partial = false
		} else {
			c.partial = true
		}
	}
	return len(b), nil
}

func (c *lineCounter) lines() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.partial {
		return c.n + 1
	}
	return c.n
}
