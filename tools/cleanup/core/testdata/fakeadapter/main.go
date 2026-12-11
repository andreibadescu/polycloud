// Command fakeadapter is the cleanup core's fake adapter for tests (docs/plans/cleanup-core.md 3.15). It is built as
// cleanup-<cloud>, and its cloud is its executable's name without cleanup-. It uses the standard library only and
// imports nothing from the core, so it is an independent implementation of the adapter contract
// (contracts/inventory-record.schema.json), which the tests then exercise.
//
// It keeps its state in $FAKE_CLEANUP_DIR/<cloud>.json, logs its calls to <cloud>.calls and the names (never the
// values) of a fixed list of environment variables to <cloud>.env. Its test switches make it fail, break the
// protocol, hang, flood or leave helper processes behind. Every sleep ends after 2 minutes, and the tests kill the
// PID a hold copy writes to <cloud>.hold, so nothing outlives a test for long.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// sleepFor bounds every sleep and flood.
const sleepFor = 2 * time.Minute

// envNames are the variables whose presence each subcommand records, names only.
var envNames = []string{
	"GITHUB_TOKEN", "GH_TOKEN", "GITHUB_OUTPUT", "GITHUB_ENV", "GITHUB_PATH", "GITHUB_STATE",
	"GITHUB_STEP_SUMMARY", "ACTIONS_ID_TOKEN_REQUEST_URL", "ACTIONS_ID_TOKEN_REQUEST_TOKEN",
}

// state is the fake cloud. Records are whole record documents, printed as stored, so a test can store a
// schema-invalid one.
type state struct {
	Records       []json.RawMessage `json:"records"`
	Refuse        map[string]string `json:"refuse,omitempty"`
	Pending       []string          `json:"pending,omitempty"`
	Finishing     []string          `json:"finishing,omitempty"`
	Stuck         []string          `json:"stuck,omitempty"`
	SelfSteps     []string          `json:"self_steps,omitempty"`
	FailStep      string            `json:"fail_step,omitempty"`
	InventoryFail bool              `json:"inventory_fail,omitempty"`
	NoEnd         bool              `json:"no_end,omitempty"`
	BadLine       string            `json:"bad_line,omitempty"`
	Stderr        []string          `json:"stderr,omitempty"`
	Hang          map[string]string `json:"hang,omitempty"`
	LeaveChild    string            `json:"leave_child,omitempty"`
	BigLine       string            `json:"big_line,omitempty"`
	Flood         string            `json:"flood,omitempty"`
}

type fake struct {
	cloud, dir, sub, mode string
	st                    state
	out                   *bufio.Writer
}

func main() {
	if len(os.Args) < 2 {
		os.Exit(2)
	}
	f := &fake{
		cloud: strings.TrimPrefix(filepath.Base(os.Args[0]), "cleanup-"),
		dir:   os.Getenv("FAKE_CLEANUP_DIR"),
		sub:   os.Args[1],
		out:   bufio.NewWriter(os.Stdout),
	}
	if f.sub == "hold" {
		f.hold()
		return
	}
	f.recordEnv()
	for i := 2; i+1 < len(os.Args); i++ {
		if os.Args[i] == "--mode" {
			f.mode = os.Args[i+1]
		}
	}
	f.load()
	for _, l := range f.st.Stderr {
		fmt.Fprintln(os.Stderr, l)
	}
	var code int
	switch f.sub {
	case "inventory":
		code = f.inventory()
	case "delete":
		code = f.delete()
	case "self-remove":
		code = f.selfRemove()
	default:
		code = 2
	}
	f.out.Flush()
	if f.st.LeaveChild == f.sub {
		f.startCopy(true)
	}
	os.Exit(code)
}

func (f *fake) path(ext string) string { return filepath.Join(f.dir, f.cloud+ext) }

func (f *fake) appendLine(ext, line string) {
	file, err := os.OpenFile(f.path(ext), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
	if err != nil {
		os.Exit(3)
	}
	fmt.Fprintln(file, line)
	file.Close()
}

// recordEnv appends `<subcommand> <name>` for each variable of envNames present in the environment.
func (f *fake) recordEnv() {
	for _, name := range envNames {
		if _, ok := os.LookupEnv(name); ok {
			f.appendLine(".env", f.sub+" "+name)
		}
	}
}

func (f *fake) load() {
	data, err := os.ReadFile(f.path(".json"))
	if os.IsNotExist(err) {
		return
	}
	if err != nil || json.Unmarshal(data, &f.st) != nil {
		os.Exit(3)
	}
}

func (f *fake) save() {
	data, err := json.Marshal(f.st)
	if err != nil || os.WriteFile(f.path(".json"), data, 0o644) != nil {
		os.Exit(3)
	}
}

func (f *fake) println(v any) {
	data, _ := json.Marshal(v)
	f.out.Write(append(data, '\n'))
}

// first prints one line unbuffered, before a hang.
func (f *fake) first(line []byte) {
	f.out.Flush()
	os.Stdout.Write(append(append([]byte(nil), line...), '\n'))
}

// hangNow ends the subcommand without finishing, as the state's hang says for it: sleep, or start a copy of itself
// that holds stdin, stdout and stderr (in the process group, or in a new session), then sleep.
func (f *fake) hangNow(how string) {
	f.out.Flush()
	switch how {
	case "child":
		f.startCopy(false)
	case "detached":
		f.startCopy(true)
	}
	time.Sleep(sleepFor)
	os.Exit(1)
}

// startCopy starts `cleanup-<cloud> hold`, which inherits stdin, stdout and stderr; with detached, in a new session,
// outside the process group.
func (f *fake) startCopy(detached bool) {
	self, err := os.Executable()
	if err != nil {
		os.Exit(3)
	}
	cmd := exec.Command(self, "hold")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if detached {
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	}
	if err := cmd.Start(); err != nil {
		os.Exit(3)
	}
}

// hold writes its PID, logs no call and sleeps.
func (f *fake) hold() {
	if err := os.WriteFile(f.path(".hold"), []byte(strconv.Itoa(os.Getpid())+"\n"), 0o644); err != nil {
		os.Exit(3)
	}
	time.Sleep(sleepFor)
}

type ident struct {
	ID   string      `json:"id"`
	Step json.Number `json:"step"`
}

func idOf(raw json.RawMessage) (ident, bool) {
	var i ident
	err := json.Unmarshal(raw, &i)
	return i, err == nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func without(list []string, s string) []string {
	var out []string
	for _, x := range list {
		if x != s {
			out = append(out, x)
		}
	}
	return out
}

// removeRecords drops the records for which drop holds.
func (f *fake) removeRecords(drop func(ident) bool) {
	var kept []json.RawMessage
	for _, raw := range f.st.Records {
		if i, ok := idOf(raw); ok && drop(i) {
			continue
		}
		kept = append(kept, raw)
	}
	f.st.Records = kept
}

// bigLine, when the state's big_line names this subcommand, prints one line of 1 MiB and 1 byte, then floods.
func (f *fake) bigLine() {
	if f.st.BigLine == f.sub {
		f.out.Write(bytes.Repeat([]byte("x"), 1<<20+1))
		f.out.WriteByte('\n')
		f.flood()
	}
}

// flood prints valid records with no end until it is killed, or for at most sleepFor.
func (f *fake) flood() {
	stop := time.Now().Add(sleepFor)
	for n := 0; time.Now().Before(stop); n++ {
		f.println(map[string]any{
			"version": 1, "kind": "record", "id": "flood-" + strconv.Itoa(n), "type": "fake:vm",
			"region": "global", "scope": "session", "name": "flood", "step": 1,
			"marking": map[string]any{"source": "none"},
		})
		if f.out.Flush() != nil {
			os.Exit(1)
		}
	}
	os.Exit(1)
}

func (f *fake) inventory() int {
	f.appendLine(".calls", "inventory "+f.mode)
	hang := f.st.Hang["inventory"]
	if hang == "detached_unread" {
		f.startCopy(true)
		time.Sleep(sleepFor)
		return 1
	}
	if len(f.st.Finishing) > 0 {
		finishing := f.st.Finishing
		f.removeRecords(func(i ident) bool { return contains(finishing, i.ID) })
		f.st.Finishing = nil
		f.save()
	}
	if f.st.InventoryFail {
		return 1
	}
	f.bigLine()
	if f.st.BadLine != "" {
		f.out.WriteString(f.st.BadLine + "\n")
	}
	if f.st.Flood == f.sub {
		f.flood()
	}
	for i, raw := range f.st.Records {
		if i == 0 && (hang == "self" || hang == "child" || hang == "detached") {
			f.first(raw)
			f.hangNow(hang)
		}
		f.out.Write(append(append([]byte(nil), raw...), '\n'))
	}
	if hang == "self" || hang == "child" || hang == "detached" {
		f.hangNow(hang)
	}
	if !f.st.NoEnd {
		f.println(map[string]any{"version": 1, "kind": "end", "count": len(f.st.Records)})
	}
	return 0
}

type request struct {
	ID   string      `json:"id"`
	Step json.Number `json:"step"`
}

func (f *fake) delete() int {
	hang := f.st.Hang["delete"]
	if hang == "detached_unread" {
		f.startCopy(true)
		time.Sleep(sleepFor)
		return 1
	}
	var reqs []request
	in := bufio.NewReader(os.Stdin)
	for {
		line, err := in.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) > 0 {
			var r request
			if json.Unmarshal(line, &r) != nil {
				return 1
			}
			reqs = append(reqs, r)
			f.appendLine(".calls", "delete "+f.mode+" "+r.Step.String()+" "+r.ID)
		}
		if err != nil {
			break
		}
	}
	f.bigLine()
	if f.st.Flood == f.sub {
		f.flood()
	}
	for i, r := range reqs {
		result := map[string]any{"version": 1, "kind": "result", "id": r.ID}
		switch {
		case f.st.Refuse[r.ID] != "":
			result["outcome"], result["code"] = "error", f.st.Refuse[r.ID]
		case contains(f.st.Pending, r.ID):
			result["outcome"] = "pending"
			f.setDeleting(r.ID)
			f.st.Pending = without(f.st.Pending, r.ID)
			f.st.Finishing = append(f.st.Finishing, r.ID)
		case contains(f.st.Stuck, r.ID):
			result["outcome"] = "pending"
			f.setDeleting(r.ID)
		default:
			result["outcome"] = "deleted"
			id := r.ID
			f.removeRecords(func(i ident) bool { return i.ID == id })
		}
		if i == 0 && (hang == "self" || hang == "child" || hang == "detached") {
			data, _ := json.Marshal(result)
			f.first(data)
			f.hangNow(hang)
		}
		f.println(result)
	}
	f.save()
	f.println(map[string]any{"version": 1, "kind": "end", "count": len(reqs)})
	return 0
}

// setDeleting marks a record deleting: true.
func (f *fake) setDeleting(id string) {
	for n, raw := range f.st.Records {
		if i, ok := idOf(raw); !ok || i.ID != id {
			continue
		}
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		var m map[string]any
		if dec.Decode(&m) != nil {
			return
		}
		m["deleting"] = true
		data, err := json.Marshal(m)
		if err != nil {
			return
		}
		f.st.Records[n] = data
	}
}

func (f *fake) selfRemove() int {
	f.appendLine(".calls", "self-remove")
	hang := f.st.Hang["self-remove"]
	if hang == "detached_unread" {
		f.startCopy(true)
		time.Sleep(sleepFor)
		return 1
	}
	f.bigLine()
	if f.st.Flood == f.sub {
		f.flood()
	}
	failed := false
	for i, name := range f.st.SelfSteps {
		step := map[string]any{"version": 1, "kind": "step", "name": name, "outcome": "ok"}
		if name == f.st.FailStep {
			step["outcome"], step["code"] = "error", "FakeFailure"
			failed = true
		}
		if i == 0 && (hang == "self" || hang == "child" || hang == "detached") {
			data, _ := json.Marshal(step)
			f.first(data)
			f.hangNow(hang)
		}
		f.println(step)
	}
	if !failed {
		f.removeRecords(func(i ident) bool { return i.Step.String() == "6" || i.Step.String() == "7" })
		f.save()
	}
	f.println(map[string]any{"version": 1, "kind": "end", "count": len(f.st.SelfSteps)})
	if failed {
		return 1
	}
	return 0
}
