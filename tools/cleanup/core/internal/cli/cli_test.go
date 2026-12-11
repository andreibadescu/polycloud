package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// TestUsageErrors: each malformed command line is a usage error whose text names the flag, never its value.
func TestUsageErrors(t *testing.T) {
	root := t.TempDir()
	env := func(string) string { return "" }
	for _, tc := range []struct {
		args []string
		want string
	}{
		{nil, "usage: cleanup <run|destroy|leftover|stack|check-inventory> --root R [flags]"},
		{[]string{"destroy-everything"}, "unknown command"},
		{[]string{"run", "--root", root, "extra"}, "unknown flag or argument"},
		{[]string{"run", "--root=" + root}, "unknown flag or argument"},
		{[]string{"run", "--root", root, "--session", "s-20261215-01"}, "unknown flag or argument"},
		{[]string{"run", "--root", root, "--root", root}, "--root given more than once"},
		{[]string{"run", "--root"}, "--root needs a value"},
		{[]string{"run"}, "--root is required"},
		{[]string{"run", "--root", "relative/dir"}, "--root is not an absolute directory"},
		{[]string{"run", "--root", root + "/missing"}, "--root is not an absolute directory"},
		{[]string{"run", "--root", root, "--clouds", "fakea"}, "--clouds and --clock need --dry-run"},
		{[]string{"run", "--root", root, "--clock", "missing"}, "--clouds and --clock need --dry-run"},
		{[]string{"run", "--root", root, "--fail-test", "--clouds", "fakea"}, "--clouds and --clock need --dry-run"},
		{[]string{"run", "--root", root, "--dry-run", "--clouds", ""}, "--clouds is empty or not a list of cloud codes"},
		{[]string{"run", "--root", root, "--dry-run", "--clouds", "fakea,fakea"}, "--clouds is empty or not a list of cloud codes"},
		{[]string{"run", "--root", root, "--dry-run", "--clouds", "fakea, fakeb"}, "--clouds is empty or not a list of cloud codes"},
		{[]string{"run", "--root", root, "--dry-run", "--clouds", "../x"}, "--clouds is empty or not a list of cloud codes"},
		{[]string{"run", "--root", root, "--dry-run", "--clock", "2026-02-30T00:00:00Z"}, "--clock is not a TS or missing"},
		{[]string{"run", "--root", root, "--dry-run", "--clock", "yesterday"}, "--clock is not a TS or missing"},
		{[]string{"destroy", "--root", root}, "--clouds is missing, empty or not a list of cloud codes"},
		{[]string{"destroy", "--root", root, "--clouds", ""}, "--clouds is missing, empty or not a list of cloud codes"},
		{[]string{"destroy", "--root", root, "--clouds", "fakea,../x"}, "--clouds is missing, empty or not a list of cloud codes"},
		{[]string{"destroy", "--root", root, "--clouds", "fakea", "--clock", "missing"}, "unknown flag or argument"},
		{[]string{"destroy", "--root", root, "--clouds", "fakea", "--fail-test"}, "unknown flag or argument"},
		{[]string{"destroy", "--root", root, "--clouds", "fakea", "--dry-run", "--dry-run"}, "--dry-run given more than once"},
		{[]string{"leftover", "--root", root, "--clouds", "fakea", "--out", "f"}, "leftover takes exactly one of --session and --all"},
		{[]string{"leftover", "--root", root, "--clouds", "fakea", "--out", "f", "--all", "--session", "x"}, "leftover takes exactly one of --session and --all"},
		{[]string{"leftover", "--root", root, "--all", "--out", "f"}, "--clouds is missing, empty or not a list of cloud codes"},
		{[]string{"leftover", "--root", root, "--all", "--out", "f", "--clouds", ""}, "--clouds is missing, empty or not a list of cloud codes"},
		{[]string{"leftover", "--root", root, "--all", "--clouds", "fakea"}, "--out is required"},
		{[]string{"leftover", "--root", root, "--all", "--clouds", "fakea", "--out", ""}, "--out is required"},
		{[]string{"stack", "--root", root, "--cloud", "../x", "--instance", "aws1-net"}, "--cloud is missing or not a cloud code"},
		{[]string{"stack", "--root", root, "--instance", "aws1-net"}, "--cloud is missing or not a cloud code"},
		{[]string{"stack", "--root", root, "--cloud", "aws", "--instance", "aws1 net"}, "--instance is missing or not an instance name"},
		{[]string{"stack", "--root", root, "--cloud", "aws", "--instance", "xyz9-net"}, "--instance is missing or not an instance name"},
		{[]string{"check-inventory", "--root", root, "--clouds", "fakea"}, "unknown flag or argument"},
	} {
		_, err := parse(tc.args, env)
		if err == nil || err.Error() != tc.want {
			t.Errorf("%q: error %v, want %q", tc.args, err, tc.want)
		}
	}
}

func TestParseRun(t *testing.T) {
	root := t.TempDir()
	env := map[string]string{"LAB_ACTIVE_CLOUDS": "fakeb,fakea", "LAB_LAST_SESSION_AT": "2026-12-15T10:00:00Z"}
	getenv := func(k string) string { return env[k] }

	inv, err := parse([]string{"run", "--root", root}, getenv)
	if err != nil || !reflect.DeepEqual(inv.run.Clouds, []string{"fakea", "fakeb"}) || inv.run.Malformed ||
		inv.run.Clock != "2026-12-15T10:00:00Z" || inv.run.DryRun {
		t.Errorf("%+v, %v", inv, err)
	}
	inv, err = parse([]string{"run", "--clock", "missing", "--clouds", "fakec", "--dry-run", "--root", root}, getenv)
	if err != nil || !reflect.DeepEqual(inv.run.Clouds, []string{"fakec"}) || inv.run.Clock != "" || !inv.run.DryRun {
		t.Errorf("%+v, %v", inv, err)
	}
	inv, err = parse([]string{"run", "--root", root, "--fail-test"}, getenv)
	if err != nil || !inv.run.FailTest || inv.run.DryRun {
		t.Errorf("%+v, %v", inv, err)
	}
	for _, list := range []string{"fakea,", ",", "fakea fakeb", "FAKEA", "fakea,fakea", "../x"} {
		env["LAB_ACTIVE_CLOUDS"] = list
		inv, err = parse([]string{"run", "--root", root}, getenv)
		if err != nil || !inv.run.Malformed || inv.run.Clouds != nil {
			t.Errorf("LAB_ACTIVE_CLOUDS %q: %+v, %v", list, inv, err)
		}
	}
	env["LAB_ACTIVE_CLOUDS"] = ""
	if inv, err = parse([]string{"run", "--root", root}, getenv); err != nil || inv.run.Malformed || len(inv.run.Clouds) != 0 {
		t.Errorf("empty list: %+v, %v", inv, err)
	}
}

// TestGitHubOutput: run checks, before any adapter call, that $GITHUB_OUTPUT, when set, is an existing regular file;
// the error names the variable, never its value (3.11). destroy reads no variable of its own.
func TestGitHubOutput(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "outputs")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"GITHUB_TOKEN": "dummy", "GITHUB_REPOSITORY": "owner/polycloud", "GITHUB_RUN_ID": "7",
		"GITHUB_API_URL": "https://api.github.com"}
	getenv := func(k string) string { return env[k] }
	for _, path := range []string{"", file} {
		env["GITHUB_OUTPUT"] = path
		inv, err := parse([]string{"run", "--root", root}, getenv)
		if err != nil || inv.outputs != path || inv.run.GitHub.Token != "dummy" || inv.run.GitHub.Repository != "owner/polycloud" ||
			inv.run.GitHub.RunID != "7" || inv.run.GitHub.APIURL != "https://api.github.com" {
			t.Errorf("GITHUB_OUTPUT %q: %+v, %v", path, inv, err)
		}
	}
	for _, path := range []string{filepath.Join(root, "missing"), root} {
		env["GITHUB_OUTPUT"] = path
		_, err := parse([]string{"run", "--root", root, "--fail-test"}, getenv)
		if err == nil || err.Error() != "GITHUB_OUTPUT is not an existing regular file" {
			t.Errorf("GITHUB_OUTPUT %q: %v", path, err)
		}
		if inv, err := parse([]string{"destroy", "--root", root, "--clouds", "fakea"}, getenv); err != nil || inv.outputs != "" {
			t.Errorf("destroy read GITHUB_OUTPUT: %+v, %v", inv, err)
		}
	}
}

func TestParseOthers(t *testing.T) {
	root := t.TempDir()
	env := func(string) string { return "" }
	inv, err := parse([]string{"leftover", "--root", root, "--clouds", "fakeb,fakea", "--session", "s-20261215-01", "--out", "x/l.json"}, env)
	if err != nil || !reflect.DeepEqual(inv.leftover.Clouds, []string{"fakea", "fakeb"}) || inv.leftover.Session != "s-20261215-01" ||
		inv.leftover.All || inv.leftover.Out != "x/l.json" {
		t.Errorf("%+v, %v", inv, err)
	}
	inv, err = parse([]string{"stack", "--instance", "aws1-network", "--cloud", "aws", "--root", root}, env)
	if err != nil || inv.cloud != "aws" || inv.instance != "aws1-network" {
		t.Errorf("%+v, %v", inv, err)
	}
	if _, err := parse([]string{"check-inventory", "--root", root}, env); err != nil {
		t.Error(err)
	}
	inv, err = parse([]string{"destroy", "--clouds", "fakeb,fakea", "--root", root}, env)
	if err != nil || !reflect.DeepEqual(inv.destroy.Clouds, []string{"fakea", "fakeb"}) || inv.destroy.DryRun {
		t.Errorf("%+v, %v", inv, err)
	}
	inv, err = parse([]string{"destroy", "--dry-run", "--clouds", "fakea", "--root", root}, env)
	if err != nil || !inv.destroy.DryRun {
		t.Errorf("%+v, %v", inv, err)
	}
}
