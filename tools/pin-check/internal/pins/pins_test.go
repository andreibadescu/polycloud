package pins

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/andreibadescu/polycloud/tools/pin-check/internal/meta"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/scan"
)

var (
	hexA = strings.Repeat("a", 64)
	fp   = strings.Repeat("A", 40)
)

func entry(name, version, source string, extra ...string) []string {
	lines := []string{
		"  " + name + ":",
		"    image: go",
		"    version: " + version,
		"    released: 2026-10-01",
		"    source: " + source,
	}
	lines = append(lines, extra...)
	for _, a := range []string{"amd64", "arm64"} {
		lines = append(lines,
			"    "+a+":",
			"      url: https://example.com/"+name+"-"+version+"-"+a,
			"      sha256: "+hexA,
			"      checksum_source: https://example.com/sums")
	}
	return lines
}

func repo(t *testing.T) string {
	root := t.TempDir()
	for _, d := range []string{"containers/go", "containers/keys"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "containers/keys/k.asc"), []byte("key\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func read(t *testing.T, root string, lines []string) ([]string, []string, *File) {
	t.Helper()
	f := scan.File{Rel: "containers/pins.yaml", Kinds: []scan.Kind{scan.Pins}, Data: strings.Join(lines, "\n")}
	if len(lines) > 0 {
		f.Data += "\n"
	}
	file, occs, finds := Read(f, root)
	var got, pins []string
	for _, x := range finds {
		got = append(got, x.String())
	}
	for _, o := range occs {
		pins = append(pins, o.Pin)
	}
	return got, pins, file
}

func TestComplete(t *testing.T) {
	root := repo(t)
	lines := append([]string{"tools:"}, entry("go", "1.27.4", "https://go.dev/doc/devel/release")...)
	lines = append(lines, entry("terraform", "1.17.3", "https://github.com/hashicorp/terraform/releases/tag/v1.17.3")...)
	signed := entry("aws-cli", "2.43.2", "https://github.com/aws/aws-cli/tree/2.43.2", "    pgp_key: keys/k.asc", "    pgp_fingerprint: "+fp)
	signed = append(signed[:11], append([]string{"      signature_url: https://example.com/aws-cli-2.43.2.sig", "      signature_sha256: " + hexA}, signed[11:]...)...)
	signed = append(signed, "      signature_url: https://example.com/aws-cli-2.43.2.sig", "      signature_sha256: "+hexA)
	lines = append(lines, signed...)
	got, pins, file := read(t, root, lines)
	if got != nil {
		t.Errorf("findings: %q", got)
	}
	if want := []string{"go@1.27.4", "terraform@1.17.3", "aws-cli@2.43.2"}; !reflect.DeepEqual(pins, want) {
		t.Errorf("pins = %q", pins)
	}
	if v, ok := file.Version("terraform"); !ok || v != "1.17.3" {
		t.Errorf("Version = %q %v", v, ok)
	}
}

func TestProblems(t *testing.T) {
	root := repo(t)
	cases := []struct {
		name  string
		edit  func([]string) []string
		want  string
		lines []string
	}{
		{"no arm64 sha256", func(l []string) []string { return append(l[:12], l[13:]...) }, "containers/pins.yaml:2: tool-pin: x@1.0.0: no sha256 for arm64", nil},
		{"bad image", func(l []string) []string { l[2] = "    image: infra"; return l }, "containers/pins.yaml:3: tool-pin: x@1.0.0: image infra names no directory containers/infra/", nil},
		{"bad date", func(l []string) []string { l[4] = "    released: 2026-02-30"; return l }, "containers/pins.yaml:5: tool-pin: x@1.0.0: released 2026-02-30 is not a calendar date", nil},
		{"http source", func(l []string) []string { l[5] = "    source: http://x"; return l }, "containers/pins.yaml:6: tool-pin: x@1.0.0: source is not https://", nil},
		{"url without version", func(l []string) []string { l[7] = "      url: https://example.com/x"; return l }, "containers/pins.yaml:8: tool-pin: x@1.0.0: url for amd64 is not https:// or lacks the version 1.0.0", nil},
		{"short sha256", func(l []string) []string { l[8] = "      sha256: abc"; return l }, "containers/pins.yaml:9: tool-pin: x@1.0.0: sha256 for amd64 is not 64 lowercase hex", nil},
		{"out of order", func(l []string) []string { l[3], l[4] = l[4], l[3]; return l }, "containers/pins.yaml:5: tool-pin: x@1.0.0: an unknown, repeated or out-of-order key version", nil},
		{"quoted value", func(l []string) []string { l[3] = `    version: "1.0.0"`; return l }, "containers/pins.yaml:4: tool-pin: -: not the pins.yaml layout", nil},
		{"signature without key", func(l []string) []string {
			return append(l[:10], append([]string{"      signature_sha256: " + hexA}, l[10:]...)...)
		}, "containers/pins.yaml:11: tool-pin: x@1.0.0: signature_sha256 without pgp_key", nil},
		{"key missing", func(l []string) []string {
			return append(l[:6], append([]string{"    pgp_key: keys/none.asc", "    pgp_fingerprint: " + fp}, l[6:]...)...)
		}, "containers/pins.yaml:7: tool-pin: x@1.0.0: pgp_key keys/none.asc is no file under containers/", nil},
		{"key without signatures", func(l []string) []string {
			return append(l[:6], append([]string{"    pgp_key: keys/k.asc", "    pgp_fingerprint: " + fp}, l[6:]...)...)
		}, "containers/pins.yaml:2: tool-pin: x@1.0.0: no signature_url for amd64", nil},
		{"key outside containers", func(l []string) []string {
			return append(l[:6], append([]string{"    pgp_key: ../go.mod", "    pgp_fingerprint: " + fp}, l[6:]...)...)
		}, "containers/pins.yaml:7: tool-pin: x@1.0.0: pgp_key ../go.mod is no file under containers/", nil},
	}
	for _, c := range cases {
		lines := c.edit(append([]string{"tools:"}, entry("x", "1.0.0", "https://example.com/x")...))
		got, pins, _ := read(t, root, lines)
		if len(got) != 1 || got[0] != c.want || len(pins) != 0 {
			t.Errorf("%s: findings %q, pins %q, want %q", c.name, got, pins, c.want)
		}
	}
}

func TestLayout(t *testing.T) {
	root := repo(t)
	got, _, _ := read(t, root, append([]string{"tool:"}, entry("x", "1.0.0", "https://e.com/x")...))
	if want := []string{"containers/pins.yaml:1: tool-pin: -: the first line must be tools:"}; !reflect.DeepEqual(got, want) {
		t.Errorf("first line: %q", got)
	}
	lines := append([]string{"tools:"}, entry("x", "1.0.0", "https://e.com/x")...)
	lines = append(lines, entry("x", "1.0.1", "https://e.com/x")...)
	got, pins, _ := read(t, root, lines)
	if want := []string{"containers/pins.yaml:15: tool-pin: x@1.0.1: a second entry for x"}; !reflect.DeepEqual(got, want) || len(pins) != 1 {
		t.Errorf("second entry: %q %q", got, pins)
	}
	got, _, _ = read(t, root, nil)
	if want := []string{"containers/pins.yaml:1: tool-pin: -: an empty pins file"}; !reflect.DeepEqual(got, want) {
		t.Errorf("empty: %q", got)
	}
}

type source struct{ *meta.Recorded }

func TestGitHubReleaseFacts(t *testing.T) {
	root := repo(t)
	lines := append([]string{"tools:"}, entry("terraform", "1.17.3", "https://github.com/hashicorp/terraform/releases/tag/v1.17.3")...)
	f := scan.File{Rel: "containers/pins.yaml", Data: strings.Join(lines, "\n") + "\n"}
	_, occs, _ := Read(f, root)
	if len(occs) != 1 || occs[0].Line != 5 || occs[0].Date != "2026-10-01" || occs[0].Facts == nil {
		t.Fatalf("occurrence: %+v", occs)
	}
	for published, rule := range map[string]string{"2026-10-01": "", "2026-09-30": "", "2026-10-02": "tool-pin"} {
		rec, _ := meta.ParseRecorded([]byte(`{"tools": {"terraform@1.17.3": {"published": "` + published + `"}}}`))
		if got := occs[0].Facts(source{rec}); got.Rule != rule {
			t.Errorf("published %s: %+v", published, got)
		}
	}
	rec, _ := meta.ParseRecorded([]byte(`{}`))
	if got := occs[0].Facts(source{rec}); got.Rule != "metadata" {
		t.Errorf("not recorded: %+v", got)
	}
	_, occs, _ = Read(scan.File{Rel: "containers/pins.yaml", Data: strings.Join(append([]string{"tools:"}, entry("go", "1.27.4", "https://go.dev/doc/devel/release")...), "\n")}, root)
	if occs[0].Facts != nil {
		t.Error("a non-GitHub source needs facts")
	}
}
