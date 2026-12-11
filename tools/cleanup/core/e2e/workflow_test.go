package e2e

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/engine"
)

// The workflow tests (docs/plans/cleanup-core.md 3.17) read .github/workflows/cleanup.yml as text, by indentation,
// and run its verify-unpack and disable steps with GitHub's bash invocation.

// workflowLines returns the lines of .github/workflows/cleanup.yml.
func workflowLines(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repo, ".github", "workflows", "cleanup.yml"))
	if err != nil {
		t.Fatal(err)
	}
	return splitLines(string(data))
}

// indentOf is the number of leading spaces of a line.
func indentOf(line string) int { return len(line) - len(strings.TrimLeft(line, " ")) }

// blank reports whether a line is empty or only a comment.
func blank(line string) bool {
	trimmed := strings.TrimSpace(line)
	return trimmed == "" || strings.HasPrefix(trimmed, "#")
}

// children returns the lines below lines[at] that are indented deeper than it, up to the first that isn't, skipping
// blank and comment lines.
func children(lines []string, at int) []string {
	var out []string
	for _, line := range lines[at+1:] {
		if blank(line) {
			continue
		}
		if indentOf(line) <= indentOf(lines[at]) {
			break
		}
		out = append(out, line)
	}
	return out
}

// keysAt returns the mapping keys of the lines at exactly this indentation, in order.
func keysAt(lines []string, indent int) []string {
	var keys []string
	for _, line := range lines {
		if indentOf(line) == indent {
			key, _, _ := strings.Cut(strings.TrimSpace(line), ":")
			keys = append(keys, key)
		}
	}
	return keys
}

// topLevel returns the index of the top-level line that is exactly key, failing unless there is exactly one.
func topLevel(t *testing.T, lines []string, key string) int {
	t.Helper()
	at := -1
	for i, line := range lines {
		if line == key {
			if at >= 0 {
				t.Fatalf("cleanup.yml has more than one top-level %q", key)
			}
			at = i
		}
	}
	if at < 0 {
		t.Fatalf("cleanup.yml has no top-level %q", key)
	}
	return at
}

// child returns the index of the line below lines[at], at exactly this indentation, whose key is key, or -1.
func child(lines []string, at, indent int, key string) int {
	for i := at + 1; i < len(lines); i++ {
		line := lines[i]
		if blank(line) {
			continue
		}
		if indentOf(line) <= indentOf(lines[at]) {
			break
		}
		if indentOf(line) == indent && strings.HasPrefix(strings.TrimSpace(line), key+":") {
			return i
		}
	}
	return -1
}

// markedBlock returns the lines strictly between the comment lines "# <name>: begin" and "# <name>: end", with the
// begin line's indentation removed, as a script.
func markedBlock(t *testing.T, lines []string, name string) string {
	t.Helper()
	begin, end := -1, -1
	for i, line := range lines {
		switch strings.TrimSpace(line) {
		case "# " + name + ": begin":
			if begin >= 0 {
				t.Fatalf("cleanup.yml has two %q begin markers", name)
			}
			begin = i
		case "# " + name + ": end":
			if end >= 0 {
				t.Fatalf("cleanup.yml has two %q end markers", name)
			}
			end = i
		}
	}
	if begin < 0 || end <= begin+1 {
		t.Fatalf("cleanup.yml has no %q block between its markers", name)
	}
	prefix := lines[begin][:indentOf(lines[begin])]
	var script []string
	for _, line := range lines[begin+1 : end] {
		if strings.TrimSpace(line) == "" {
			script = append(script, "")
			continue
		}
		if !strings.HasPrefix(line, prefix) {
			t.Fatalf("a line of the %q block is indented less than its markers: %q", name, line)
		}
		script = append(script, strings.TrimPrefix(line, prefix))
	}
	return strings.Join(script, "\n") + "\n"
}

// runStep runs a script as GitHub runs a run step with shell bash, with only the environment given, and returns its
// exit code and output.
func runStep(t *testing.T, script string, env []string) (int, string) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "step.sh")
	if err := os.WriteFile(file, []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", "--noprofile", "--norc", "-eo", "pipefail", file)
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return 0, string(out)
	case errors.As(err, &exit):
		return exit.ExitCode(), string(out)
	default:
		t.Fatalf("running the step: %v", err)
		return 0, ""
	}
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// TestVerifyUnpackStep: the run job's verify-and-unpack step unpacks an archive whose SHA-256 matches the build job's
// output, with its execute bits, and refuses a tampered archive, a digest that isn't 64 hexadecimal characters and an
// empty one, unpacking nothing and running nothing (D6).
func TestVerifyUnpackStep(t *testing.T) {
	script := markedBlock(t, workflowLines(t), "verify-unpack")

	// An archive built as archive.sh builds one, whose bin/cleanup would create the marker if anything ran it.
	src := t.TempDir()
	for _, f := range []struct {
		path, content string
		mode          os.FileMode
	}{
		{"bin/cleanup", "#!/bin/sh\ntouch \"$MARKER\"\n", 0o755},
		{"contracts/cost-policy.yaml", "version: 1\n", 0o644},
		{"infra/modules/naming/rules.yaml", "version: 1\n", 0o644},
	} {
		path := filepath.Join(src, filepath.FromSlash(f.path))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(f.content), f.mode); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, f.mode); err != nil {
			t.Fatal(err)
		}
	}
	tarball := filepath.Join(t.TempDir(), "cleanup.tar")
	out, err := exec.Command("tar", "--create", "--file="+tarball, "--directory="+src, "--sort=name", "--mtime=@0",
		"--owner=0", "--group=0", "--numeric-owner", "--format=gnu", "bin", "contracts", "infra").CombinedOutput()
	if err != nil {
		t.Fatalf("tar: %v\n%s", err, out)
	}
	archive, err := os.ReadFile(tarball)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(archive)
	digest := hex.EncodeToString(sum[:])
	tampered := append([]byte(nil), archive...)
	tampered[len(tampered)/3] ^= 0x01
	if sha256.Sum256(tampered) == sum {
		t.Fatal("the tampered archive has the same digest")
	}

	// verify runs the block with this archive and digest, and returns its exit code, output, RUNNER_TEMP and marker.
	verify := func(t *testing.T, data []byte, digest string) (int, string, string, string) {
		runnerTemp := t.TempDir()
		if err := os.Mkdir(filepath.Join(runnerTemp, "archive"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(runnerTemp, "archive", "cleanup.tar"), data, 0o644); err != nil {
			t.Fatal(err)
		}
		marker := filepath.Join(runnerTemp, "ran")
		code, out := runStep(t, script, []string{"PATH=" + os.Getenv("PATH"), "HOME=" + runnerTemp,
			"RUNNER_TEMP=" + runnerTemp, "ARCHIVE_SHA256=" + digest, "MARKER=" + marker})
		return code, out, runnerTemp, marker
	}

	t.Run("matching_digest", func(t *testing.T) {
		code, out, runnerTemp, marker := verify(t, archive, digest)
		if code != 0 {
			t.Fatalf("exit %d\n%s", code, out)
		}
		core := filepath.Join(runnerTemp, "cleanup", "bin", "cleanup")
		info, err := os.Stat(core)
		if err != nil {
			t.Fatalf("bin/cleanup wasn't unpacked: %v", err)
		}
		if info.Mode().Perm() != 0o755 {
			t.Errorf("bin/cleanup has mode %v, not 0755", info.Mode().Perm())
		}
		for _, rel := range []string{"contracts/cost-policy.yaml", "infra/modules/naming/rules.yaml"} {
			if !exists(filepath.Join(runnerTemp, "cleanup", filepath.FromSlash(rel))) {
				t.Errorf("%s wasn't unpacked", rel)
			}
		}
		if exists(marker) {
			t.Fatal("the step ran bin/cleanup")
		}
		// The positive control: the unpacked bin/cleanup runs, and running it creates the marker.
		cmd := exec.Command(core)
		cmd.Env = []string{"MARKER=" + marker}
		if out, err := cmd.CombinedOutput(); err != nil || !exists(marker) {
			t.Fatalf("the unpacked bin/cleanup didn't run and create the marker: %v\n%s", err, out)
		}
	})

	for _, c := range []struct {
		name   string
		data   []byte
		digest string
		reason string // what the step says, which shows the check that refused
	}{
		{"tampered_archive", tampered, digest, "doesn't match"},
		{"digest_63_characters", archive, digest[:63], "isn't 64 hex characters"},
		{"digest_not_hexadecimal", archive, "g" + digest[1:], "isn't 64 hex characters"},
		{"empty_digest", archive, "", "isn't 64 hex characters"},
	} {
		t.Run(c.name, func(t *testing.T) {
			code, out, runnerTemp, marker := verify(t, c.data, c.digest)
			if code == 0 || !strings.Contains(out, c.reason) {
				t.Errorf("exit %d, or no %q\n%s", code, c.reason, out)
			}
			if exists(filepath.Join(runnerTemp, "cleanup")) {
				t.Error("$RUNNER_TEMP/cleanup was created")
			}
			if exists(marker) {
				t.Error("bin/cleanup ran")
			}
		})
	}
}

// step is one step of a job in cleanup.yml: its first line, id and timeout-minutes (-1 if it has none).
type step struct {
	line    string
	id      string
	timeout int
}

// job is one job of cleanup.yml: its id, timeout-minutes (-1 if it has none) and steps.
type job struct {
	id      string
	timeout int
	steps   []step
}

// jobs reads the jobs of cleanup.yml by indentation: job ids at 2 spaces, job keys at 4, steps at 6 (each starting
// with "- ") and step keys at 8. It fails if the file doesn't keep that layout.
func jobs(t *testing.T, lines []string) []job {
	t.Helper()
	at := topLevel(t, lines, "jobs:")
	var out []job
	for i := at + 1; i < len(lines); i++ {
		line := lines[i]
		if blank(line) {
			continue
		}
		if indentOf(line) == 0 {
			break
		}
		if indentOf(line) != 2 {
			continue
		}
		id, rest, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok || rest != "" {
			t.Fatalf("cleanup.yml: %q at 2 spaces under jobs isn't a job id", line)
		}
		j := job{id: id, timeout: -1}
		if k := child(lines, i, 4, "timeout-minutes"); k >= 0 {
			j.timeout = minutes(t, lines[k])
		}
		s := child(lines, i, 4, "steps")
		if s < 0 {
			t.Fatalf("cleanup.yml: job %s has no steps at 4 spaces", id)
		}
		for _, sl := range stepBlocks(t, lines, s) {
			st := step{line: strings.TrimSpace(sl[0]), timeout: -1}
			// The step's first key shares the "- " line; read it as if it were at 8 spaces like the others.
			for _, l := range append([]string{"        " + strings.TrimPrefix(sl[0], "      - ")}, sl[1:]...) {
				if indentOf(l) != 8 {
					continue
				}
				key, value, _ := strings.Cut(strings.TrimSpace(l), ":")
				switch key {
				case "timeout-minutes":
					st.timeout = minutes(t, l)
				case "id":
					st.id = strings.TrimSpace(value)
				}
			}
			j.steps = append(j.steps, st)
		}
		if len(j.steps) == 0 {
			t.Fatalf("cleanup.yml: job %s has no steps at 6 spaces", id)
		}
		out = append(out, j)
	}
	if len(out) == 0 {
		t.Fatal("cleanup.yml has no job ids at 2 spaces under jobs")
	}
	return out
}

// stepBlocks splits the block under a steps line into steps, each starting with its "      - " line.
func stepBlocks(t *testing.T, lines []string, at int) [][]string {
	t.Helper()
	var out [][]string
	for _, line := range children(lines, at) {
		switch {
		case strings.HasPrefix(line, "      - "):
			out = append(out, []string{line})
		case indentOf(line) <= 6:
			t.Fatalf("cleanup.yml: %q under steps isn't at 6 spaces with \"- \" or deeper", line)
		case len(out) == 0:
			t.Fatalf("cleanup.yml: %q comes before the first step", line)
		default:
			out[len(out)-1] = append(out[len(out)-1], line)
		}
	}
	return out
}

// minutes reads the value of a timeout-minutes line.
func minutes(t *testing.T, line string) int {
	t.Helper()
	_, value, _ := strings.Cut(line, ":")
	n, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || n <= 0 {
		t.Fatalf("cleanup.yml: %q isn't a positive number of minutes", strings.TrimSpace(line))
	}
	return n
}

// TestWorkflowInvariants reads cleanup.yml as text: pinned actions, one artefact kept a day, the token's write scopes
// once each, no secrets, no pull_request or push trigger, no expression inside a run block, only the schedule and the
// fail_test dispatch, the concurrency group, and every job's and step's timeout (D6, D9, D12).
func TestWorkflowInvariants(t *testing.T) {
	lines := workflowLines(t)
	text := strings.Join(lines, "\n")

	t.Run("actions_pinned", func(t *testing.T) {
		uses := regexp.MustCompile(`^ *(- )?uses:`)
		pinned := regexp.MustCompile(`^ *(- )?uses: [A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+@[0-9a-f]{40}  # v[0-9]+(\.[0-9]+)*$`)
		n := 0
		for _, line := range lines {
			if uses.MatchString(line) {
				n++
				if !pinned.MatchString(line) {
					t.Errorf("not pinned by full commit SHA with its version comment: %q", strings.TrimSpace(line))
				}
			}
		}
		if n == 0 {
			t.Error("no uses: line found")
		}
	})

	t.Run("one_artefact_kept_one_day", func(t *testing.T) {
		if n := strings.Count(text, "upload-artifact"); n != 1 {
			t.Fatalf("upload-artifact appears %d times, not once", n)
		}
		for i, line := range lines {
			if !strings.Contains(line, "upload-artifact") {
				continue
			}
			found := false
			for _, l := range children(lines, i) {
				if strings.TrimSpace(l) == "retention-days: 1" {
					found = true
				}
			}
			if !strings.HasPrefix(line, "      - ") || !found {
				t.Errorf("the upload-artifact step has no retention-days: 1")
			}
		}
	})

	t.Run("token_scopes", func(t *testing.T) {
		for _, s := range []string{"id-token: write", "actions: write"} {
			if n := strings.Count(text, s); n != 1 {
				t.Errorf("%q appears %d times, not once", s, n)
			}
		}
	})

	t.Run("no_secrets_or_untrusted_triggers", func(t *testing.T) {
		for _, s := range []string{"secrets.", "pull_request", "push:"} {
			if strings.Contains(text, s) {
				t.Errorf("cleanup.yml holds %q", s)
			}
		}
	})

	t.Run("no_expression_in_run", func(t *testing.T) {
		run := regexp.MustCompile(`^ *(- )?run:(.*)$`)
		blocks := 0
		for i, line := range lines {
			m := run.FindStringSubmatch(line)
			// Step keys are at 6 spaces or deeper; at 2 are the run job's id and defaults' run, which aren't scripts.
			if m == nil || indentOf(line) < 6 {
				continue
			}
			blocks++
			if strings.Contains(m[2], "${{") {
				t.Errorf("an expression inside a run line: %q", strings.TrimSpace(line))
			}
			// The block's lines are those indented deeper than the run key itself.
			key := indentOf(line) + len(m[1])
			for _, l := range lines[i+1:] {
				if strings.TrimSpace(l) != "" && indentOf(l) <= key {
					break
				}
				if strings.Contains(l, "${{") {
					t.Errorf("an expression inside a run block: %q", strings.TrimSpace(l))
				}
			}
		}
		if blocks == 0 {
			t.Error("no run: found")
		}
	})

	t.Run("triggers", func(t *testing.T) {
		on := topLevel(t, lines, "on:")
		if got := keysAt(children(lines, on), 2); strings.Join(got, ",") != "schedule,workflow_dispatch" {
			t.Fatalf("on: holds %v at 2 spaces, not exactly schedule and workflow_dispatch", got)
		}
		schedule := child(lines, on, 2, "schedule")
		if got := children(lines, schedule); len(got) != 1 || strings.TrimSpace(got[0]) != "- cron: '17 * * * *'" {
			t.Errorf("schedule holds %q, not exactly one - cron: '17 * * * *'", got)
		}
		dispatch := child(lines, on, 2, "workflow_dispatch")
		if got := keysAt(children(lines, dispatch), 4); strings.Join(got, ",") != "inputs" {
			t.Fatalf("workflow_dispatch holds %v, not only inputs", got)
		}
		inputs := child(lines, dispatch, 4, "inputs")
		if got := keysAt(children(lines, inputs), 6); strings.Join(got, ",") != "fail_test" {
			t.Errorf("inputs holds %v, not only fail_test", got)
		}
	})

	t.Run("concurrency", func(t *testing.T) {
		got := children(lines, topLevel(t, lines, "concurrency:"))
		want := map[string]bool{"  group: cleanup": true, "  cancel-in-progress: false": true}
		if len(got) != len(want) {
			t.Fatalf("concurrency holds %q, not exactly group: cleanup and cancel-in-progress: false", got)
		}
		for _, l := range got {
			if !want[l] {
				t.Errorf("concurrency holds %q, not exactly group: cleanup and cancel-in-progress: false", got)
			}
		}
	})

	t.Run("timeouts", func(t *testing.T) {
		limit := int(engine.RunDeadline/time.Minute) + 5
		found := map[string]bool{}
		for _, j := range jobs(t, lines) {
			if j.timeout < 0 {
				t.Errorf("job %s has no timeout-minutes", j.id)
				continue
			}
			sum, exclusive := 0, 0
			for _, s := range j.steps {
				if s.timeout < 0 {
					t.Errorf("job %s: step %q has no timeout-minutes", j.id, s.line)
					continue
				}
				switch s.id {
				case "cleanup", "failtest":
					// Their if: conditions exclude each other, so only one of them runs.
					found[s.id] = true
					if s.timeout != limit {
						t.Errorf("step %s has timeout-minutes %d, not the run deadline plus 5, %d", s.id, s.timeout, limit)
					}
					exclusive = max(exclusive, s.timeout)
				default:
					sum += s.timeout
				}
			}
			if sum+exclusive > j.timeout-3 {
				t.Errorf("job %s: its steps' timeouts add up to %d, more than its own %d minus 3", j.id,
					sum+exclusive, j.timeout)
			}
		}
		if !found["cleanup"] || !found["failtest"] {
			t.Errorf("the steps cleanup and failtest weren't both found: %v", found)
		}
	})
}

// TestDisableStep runs the disable job's step with a fake gh that answers from a list and logs its calls, and a fake
// sleep that only logs: it exits 0 at the first PUT that succeeds or the first state disabled_manually, and 1 after
// five failed attempts, 20 seconds apart (D2, D11).
func TestDisableStep(t *testing.T) {
	script := markedBlock(t, workflowLines(t), "disable")
	for _, line := range strings.Split(script, "\n") {
		if strings.Contains(line, "gh api") && !strings.Contains(line, "timeout 30 gh api") {
			t.Errorf("a gh call without timeout 30: %q", strings.TrimSpace(line))
		}
	}

	fakes := t.TempDir()
	for name, content := range map[string]string{
		// Each answer line is an exit code, then optionally a space and one line of output.
		"gh": `#!/bin/sh
echo "gh $*" >> "$FAKE_GH_DIR/log"
n=$(cat "$FAKE_GH_DIR/count" 2>/dev/null || echo 0)
n=$((n + 1))
echo "$n" > "$FAKE_GH_DIR/count"
answer=$(sed -n "${n}p" "$FAKE_GH_DIR/answers")
[ -n "$answer" ] || { echo "fake gh: no answer $n" >&2; exit 99; }
case $answer in
  *" "*) printf '%s\n' "${answer#* }" ;;
esac
exit "${answer%% *}"
`,
		"sleep": `#!/bin/sh
echo "sleep $*" >> "$FAKE_GH_DIR/log"
`,
	} {
		if err := os.WriteFile(filepath.Join(fakes, name), []byte(content), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	const (
		put   = "gh api --method PUT repos/owner/polycloud/actions/workflows/cleanup.yml/disable"
		state = "gh api repos/owner/polycloud/actions/workflows/cleanup.yml --jq .state"
		sleep = "sleep 20"
	)
	for _, c := range []struct {
		name    string
		answers []string
		code    int
		log     []string
	}{
		{"first_put_succeeds", []string{"0"}, 0, []string{put}},
		{"third_put_succeeds", []string{"1", "0 active", "1", "0 active", "0"}, 0,
			[]string{put, state, sleep, put, state, sleep, put}},
		{"put_fails_state_disabled_manually", []string{"1", "0 disabled_manually"}, 0, []string{put, state}},
		{"every_put_fails", []string{"1", "0 active", "1", "0 active", "1", "0 active", "1", "0 active", "1",
			"0 active"}, 1, []string{put, state, sleep, put, state, sleep, put, state, sleep, put, state, sleep, put,
			state}},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			answers := strings.Join(c.answers, "\n") + "\n"
			if err := os.WriteFile(filepath.Join(dir, "answers"), []byte(answers), 0o644); err != nil {
				t.Fatal(err)
			}
			code, out := runStep(t, script, []string{"PATH=" + fakes + ":" + os.Getenv("PATH"), "HOME=" + dir,
				"FAKE_GH_DIR=" + dir, "GITHUB_REPOSITORY=owner/polycloud", "GH_TOKEN=not-a-token"})
			data, err := os.ReadFile(filepath.Join(dir, "log"))
			if err != nil {
				t.Fatal(err)
			}
			log := splitLines(string(data))
			if code != c.code || strings.Join(log, "\n") != strings.Join(c.log, "\n") {
				t.Errorf("exit %d, want %d\ncalls:\n%s\nwant:\n%s\noutput:\n%s", code, c.code,
					strings.Join(log, "\n"), strings.Join(c.log, "\n"), out)
			}
		})
	}
}
