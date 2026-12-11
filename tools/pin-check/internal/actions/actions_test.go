package actions

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/andreibadescu/polycloud/tools/pin-check/internal/meta"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/scan"
)

var sha = strings.Repeat("1", 40)

func TestRead(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "real"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real", filepath.Join(root, "alias")); err != nil {
		t.Fatal(err)
	}
	data := strings.Join([]string{
		"steps:",
		"  - uses: actions/checkout@" + sha + "  # v7.0.1",
		"  - uses: 'actions/checkout@" + sha + "' # v7.0.1",
		"  - uses: actions/checkout/sub/path@" + sha + "  # v7.0.1",
		"  - uses: actions/checkout@" + sha + "  # v7.0.1 extra",
		"  - uses: actions/checkout@" + sha + "  #v7.0.1",
		"  - uses: actions/checkout@" + strings.ToUpper("abcdef") + strings.Repeat("1", 34) + "  # v1",
		"  - uses: actions/checkout@main",
		"  - uses: checkout",
		"  - uses: ${{ matrix.action }}",
		"  - uses:",
		"  - uses: ./real",
		"  - uses: ./alias",
		"  - uses: ../outside",
		"  - uses: ./../outside",
		"  - uses: docker://alpine:3",
		"  - {uses: actions/checkout@" + sha + "}",
		"  - name: it causes: nothing",
		"    # uses: commented out",
		"jobs:",
		"  call:",
		"    uses: owner/repo/.github/workflows/w.yml@" + sha + "  # v2",
	}, "\n") + "\n"
	occs, finds := Read(scan.File{Rel: "w.yml", Kinds: []scan.Kind{scan.Workflow}, Data: data}, root)
	var got []string
	for _, f := range finds {
		got = append(got, f.String())
	}
	p := "actions/checkout@" + sha
	want := []string{
		"w.yml:5: action-sha: " + p + `: no version comment "# <tag>" ending the line`,
		"w.yml:6: action-sha: " + p + `: no version comment "# <tag>" ending the line`,
		"w.yml:7: action-sha: actions/checkout@ABCDEF" + strings.Repeat("1", 34) + ": not pinned to a full commit SHA",
		"w.yml:8: action-sha: actions/checkout@main: not pinned to a full commit SHA",
		"w.yml:9: action-sha: checkout: not <owner>/<repo>@<commit>, ./<path> or docker://<image>",
		"w.yml:10: unreadable: -: an expression in a uses: line",
		"w.yml:11: unreadable: -: a uses: line whose value pin-check can't read",
		"w.yml:13: action-sha: ./alias: the local action's path passes through a symlink, where pin-check never reads it",
		"w.yml:14: action-sha: ../outside: not <owner>/<repo>@<commit>, ./<path> or docker://<image>",
		"w.yml:15: action-sha: ./../outside: the local action's path leaves the root, where pin-check never reads it",
		"w.yml:17: unreadable: -: a uses key that isn't a plain uses: line (a quoted key or flow style)",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("findings =\n%q\nwant\n%q", got, want)
	}
	var pins []string
	for _, o := range occs {
		pins = append(pins, o.Pin+" "+o.Value)
	}
	if want := []string{p + " v7.0.1", p + " v7.0.1", p + " v7.0.1", "owner/repo@" + sha + " v2"}; !reflect.DeepEqual(pins, want) {
		t.Errorf("occurrences = %q, want %q", pins, want)
	}
}

type source struct{ *meta.Recorded }

func TestFacts(t *testing.T) {
	rec, err := meta.ParseRecorded([]byte(`{"actions": {"actions/checkout@` + sha + `": {"tag": "v7.0.1", "released": "2026-07-20"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if r := occurrence("w", 1, "actions", "checkout", sha, "v7.0.1").Facts(source{rec}); r.Rule != "" || r.Date != "2026-07-20" {
		t.Errorf("resolving tag: %+v", r)
	}
	if r := occurrence("w", 1, "actions", "checkout", sha, "v7.0.0").Facts(source{rec}); r.Rule != "action-sha" {
		t.Errorf("another tag: %+v", r)
	}
	if r := occurrence("w", 1, "actions", "cache", sha, "v1").Facts(source{rec}); r.Rule != "metadata" {
		t.Errorf("missing: %+v", r)
	}
}
