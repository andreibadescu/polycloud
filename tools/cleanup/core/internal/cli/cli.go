// Package cli is the cleanup core's command line (docs/plans/cleanup-core.md 3.3): flags, environment and exit codes.
// A usage or setup error is one line on stderr, `cleanup: <error>`, built only from fixed texts, flag names, paths
// relative to --root, line and column numbers, the YAML reader's error kinds and the profile's error strings, found
// before any adapter call, and exit 2. A flag's value or an environment value is never printed.
package cli

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/adapter"
	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/clock"
	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/contracts"
	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/engine"
	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/ghapi"
)

// exitUsage is the exit code of a usage or setup error.
const exitUsage = 2

// commands are the commands and their flags; true for a flag that takes a value.
var commands = map[string]map[string]bool{
	"run":             {"--root": true, "--dry-run": false, "--clouds": true, "--clock": true, "--fail-test": false},
	"destroy":         {"--root": true, "--clouds": true, "--dry-run": false},
	"leftover":        {"--root": true, "--clouds": true, "--session": true, "--all": false, "--out": true},
	"stack":           {"--root": true, "--cloud": true, "--instance": true},
	"check-inventory": {"--root": true},
}

// instanceRe is INSTANCE (naming-tags plan 3.5): <site>-<stack>.
var instanceRe = regexp.MustCompile(`^(az|aws|gcp|gh|bm|mac)[0-4]-[a-z][a-z0-9]*(-[a-z0-9]+)*$`)

// usageError is a usage error's fixed text.
type usageError string

func (e usageError) Error() string { return string(e) }

// invocation is a parsed and checked command line.
type invocation struct {
	command  string
	root     string
	run      engine.RunOptions
	outputs  string // run: $GITHUB_OUTPUT, an existing regular file, or "" when unset
	destroy  engine.DestroyOptions
	leftover engine.LeftoverOptions
	cloud    string // stack --cloud
	instance string // stack --instance
}

// parseFlags splits the arguments into a command and its flags: each flag at most once, in any order, a value flag
// followed by its value, and no positional arguments.
func parseFlags(args []string) (string, map[string]string, error) {
	if len(args) == 0 {
		return "", nil, usageError("usage: cleanup <run|destroy|leftover|stack|check-inventory> --root R [flags]")
	}
	spec, ok := commands[args[0]]
	if !ok {
		return "", nil, usageError("unknown command")
	}
	values := map[string]string{}
	for i := 1; i < len(args); i++ {
		name := args[i]
		takesValue, ok := spec[name]
		if !ok {
			return "", nil, usageError("unknown flag or argument")
		}
		if _, dup := values[name]; dup {
			return "", nil, usageError(name + " given more than once")
		}
		if !takesValue {
			values[name] = ""
			continue
		}
		if i+1 >= len(args) {
			return "", nil, usageError(name + " needs a value")
		}
		values[name] = args[i+1]
		i++
	}
	return args[0], values, nil
}

// parseClouds reads a list of clouds: cloud codes joined by commas, no spaces, no duplicates, at least one. It
// returns them sorted.
func parseClouds(s string) ([]string, bool) {
	if s == "" {
		return nil, false
	}
	parts := strings.Split(s, ",")
	seen := map[string]bool{}
	for _, p := range parts {
		if !adapter.ValidCloud(p) || seen[p] {
			return nil, false
		}
		seen[p] = true
	}
	sort.Strings(parts)
	return parts, true
}

// parse checks everything that doesn't need the setup files. getenv reads the environment run reads.
func parse(args []string, getenv func(string) string) (*invocation, error) {
	command, values, err := parseFlags(args)
	if err != nil {
		return nil, err
	}
	has := func(name string) bool { _, ok := values[name]; return ok }
	inv := &invocation{command: command, root: values["--root"]}
	if !has("--root") {
		return nil, usageError("--root is required")
	}
	if info, err := os.Stat(inv.root); !filepath.IsAbs(inv.root) || err != nil || !info.IsDir() {
		return nil, usageError("--root is not an absolute directory")
	}
	switch command {
	case "run":
		if err := parseRun(inv, values, has, getenv); err != nil {
			return nil, err
		}
	case "destroy":
		clouds, ok := parseClouds(values["--clouds"])
		if !ok {
			return nil, usageError("--clouds is missing, empty or not a list of cloud codes")
		}
		inv.destroy = engine.DestroyOptions{Clouds: clouds, DryRun: has("--dry-run")}
	case "leftover":
		if has("--session") == has("--all") {
			return nil, usageError("leftover takes exactly one of --session and --all")
		}
		clouds, ok := parseClouds(values["--clouds"])
		if !ok {
			return nil, usageError("--clouds is missing, empty or not a list of cloud codes")
		}
		if !has("--out") || values["--out"] == "" {
			return nil, usageError("--out is required")
		}
		inv.leftover = engine.LeftoverOptions{Clouds: clouds, Session: values["--session"], All: has("--all"),
			Out: values["--out"]}
	case "stack":
		inv.cloud, inv.instance = values["--cloud"], values["--instance"]
		if !adapter.ValidCloud(inv.cloud) {
			return nil, usageError("--cloud is missing or not a cloud code")
		}
		if !instanceRe.MatchString(inv.instance) {
			return nil, usageError("--instance is missing or not an instance name")
		}
	}
	return inv, nil
}

// parseRun reads run's flags and environment: --clouds and --clock stand in for LAB_ACTIVE_CLOUDS and
// LAB_LAST_SESSION_AT, and only in a dry run. LAB_ACTIVE_CLOUDS empty or unset means no clouds; any other value that
// isn't a list is malformed, which run reports and fails on without touching any cloud. $GITHUB_OUTPUT, when set
// (not empty), must be an existing regular file, checked before any adapter call (3.11); the first-of-day check
// reads GITHUB_TOKEN, GITHUB_REPOSITORY, GITHUB_RUN_ID and GITHUB_API_URL (3.9).
func parseRun(inv *invocation, values map[string]string, has func(string) bool, getenv func(string) string) error {
	o := engine.RunOptions{DryRun: has("--dry-run"), FailTest: has("--fail-test")}
	if (has("--clouds") || has("--clock")) && !o.DryRun {
		return usageError("--clouds and --clock need --dry-run")
	}
	if has("--clouds") {
		clouds, ok := parseClouds(values["--clouds"])
		if !ok {
			return usageError("--clouds is empty or not a list of cloud codes")
		}
		o.Clouds = clouds
	} else if list := getenv("LAB_ACTIVE_CLOUDS"); list != "" {
		clouds, ok := parseClouds(list)
		o.Clouds, o.Malformed = clouds, !ok
	}
	o.Clock = getenv("LAB_LAST_SESSION_AT")
	if has("--clock") {
		switch value := values["--clock"]; {
		case value == "missing":
			o.Clock = ""
		case validTS(value):
			o.Clock = value
		default:
			return usageError("--clock is not a TS or missing")
		}
	}
	if path := getenv("GITHUB_OUTPUT"); path != "" {
		if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
			return usageError("GITHUB_OUTPUT is not an existing regular file")
		}
		inv.outputs = path
	}
	o.GitHub = ghapi.Env{Token: getenv("GITHUB_TOKEN"), Repository: getenv("GITHUB_REPOSITORY"),
		RunID: getenv("GITHUB_RUN_ID"), APIURL: getenv("GITHUB_API_URL")}
	inv.run = o
	return nil
}

// validTS reports whether s is a TS that is a real date and time.
func validTS(s string) bool {
	_, ok := clock.ParseTS(s)
	return ok
}

// checkWithSetup checks what needs the setup files: leftover's --session matches patterns.session_id of rules.yaml
// and holds a real date, and --out is in an existing directory.
func (inv *invocation) checkWithSetup(s *contracts.Setup) error {
	if inv.command != "leftover" {
		return nil
	}
	if !inv.leftover.All && !s.Marking.SessionID(inv.leftover.Session) {
		return usageError("--session is not a session ID with a real date")
	}
	if info, err := os.Stat(filepath.Dir(inv.leftover.Out)); err != nil || !info.IsDir() {
		return usageError("--out is not in an existing directory")
	}
	return nil
}

// Main runs the command line and returns the exit code. Run's deadline counts from here, the core's start.
func Main(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	started := time.Now().UTC()
	inv, err := parse(args, os.Getenv)
	if err != nil {
		return fail(stderr, err)
	}
	setup, err := contracts.LoadSetup(inv.root)
	if err != nil {
		return fail(stderr, err)
	}
	if err := inv.checkWithSetup(setup); err != nil {
		return fail(stderr, err)
	}
	// Without its own directory the core finds no adapter, and every listed cloud fails (3.13 row 1).
	dir, err := adapter.CoreDir()
	if err != nil {
		dir = ""
	}
	e := &engine.Engine{
		Setup:    setup,
		Adapters: engine.Processes{Dir: dir, Root: inv.root, Schema: setup.RecordSchema, Opts: adapter.Defaults()},
		Now:      func() time.Time { return time.Now().UTC() },
		Out:      stdout,
		Limits:   adapter.Defaults(),
		Deadline: started.Add(engine.RunDeadline),
	}
	if inv.outputs != "" {
		e.Outputs = outputFile(inv.outputs)
	}
	ctx := context.Background()
	switch inv.command {
	case "run":
		return e.Run(ctx, inv.run)
	case "destroy":
		return e.Destroy(ctx, inv.destroy)
	case "leftover":
		return e.Leftover(ctx, inv.leftover)
	case "stack":
		return e.Stack(ctx, inv.cloud, inv.instance)
	default:
		return e.CheckInventory(stdin)
	}
}

// outputFile appends to $GITHUB_OUTPUT, opening it for each write, never creating it.
type outputFile string

func (f outputFile) Write(b []byte) (int, error) {
	file, err := os.OpenFile(string(f), os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		return 0, err
	}
	n, err := file.Write(b)
	if cerr := file.Close(); err == nil {
		err = cerr
	}
	return n, err
}

// fail prints a usage or setup error. Both kinds are built from fixed texts and the parts the contracts package
// allows, never a value.
func fail(stderr io.Writer, err error) int {
	io.WriteString(stderr, "cleanup: "+err.Error()+"\n")
	return exitUsage
}
