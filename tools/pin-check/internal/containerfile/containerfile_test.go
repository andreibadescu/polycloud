package containerfile

import (
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/andreibadescu/polycloud/tools/pin-check/internal/pin"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/report"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/scan"
)

var hexA = strings.Repeat("a", 64)

const (
	comment = "# docker.io/library/debian:trixie released 2026-10-01\n"
	snap    = "APT::Snapshot \"20261001T000000Z\";\n"
)

func base() string { return comment + "FROM docker.io/library/debian@sha256:" + hexA + "\n" }

func write(t *testing.T, root, rel, data string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

// read writes a build file under root and reads it with a fresh reader.
func read(t *testing.T, root, rel, data string, tools ...string) ([]pin.Occurrence, []string) {
	t.Helper()
	write(t, root, rel, data)
	return lines(New(root, tools).Read(scan.File{Rel: rel, Kinds: []scan.Kind{scan.BuildFile}, Data: data}))
}

func lines(occs []pin.Occurrence, finds []report.Finding) ([]pin.Occurrence, []string) {
	r := &report.Report{}
	for _, f := range finds {
		r.Add(f)
	}
	return occs, r.Lines()
}

func pins(occs []pin.Occurrence) []string {
	var out []string
	for _, o := range occs {
		out = append(out, o.Pin+" "+o.Path)
	}
	return out
}

func TestLogical(t *testing.T) {
	f := &file{path: "Containerfile", lines: strings.Split(strings.Join([]string{
		"FROM a \\",
		"# a comment inside",
		"",
		"  AS b",
		"RUN x \\  ",
		"y\\",
		"#  escape = `",
		"z",
		"  # check=skip=all",
		"RUN last \\",
	}, "\n"), "\n")}
	got := f.logical()
	want := []line{{1, "FROM a   AS b"}, {5, "RUN x y" + "z"}, {10, "RUN last "}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("logical = %+v, want %+v", got, want)
	}
	r := &report.Report{}
	for _, x := range f.finds {
		r.Add(x)
	}
	wantFinds := []string{
		"Containerfile:7: unreadable: -: a parser directive, which can name an unpinned frontend image or change the escape character",
		"Containerfile:9: unreadable: -: a parser directive, which can name an unpinned frontend image or change the escape character",
	}
	if !reflect.DeepEqual(r.Lines(), wantFinds) {
		t.Errorf("finds = %q", r.Lines())
	}
}

func TestSplitFlags(t *testing.T) {
	cases := []struct {
		in    string
		flags []string
		rest  string
	}{
		{"--network=none apt-get update", []string{"--network=none"}, "apt-get update"},
		{`--mount="type=bind,from=a b" --x='y' cmd --z`, []string{"--mount=type=bind,from=a b", "--x=y"}, "cmd --z"},
		{`--from=a\ b x y`, []string{"--from=a b"}, "x y"},
		{"-- --not-a-flag", nil, "--not-a-flag"},
		{`"--quoted" x`, nil, `"--quoted" x`},
		{"", nil, ""},
	}
	for _, c := range cases {
		flags, _, rest := splitFlags(c.in)
		if !reflect.DeepEqual(flags, c.flags) || rest != c.rest {
			t.Errorf("splitFlags(%q) = %q, %q", c.in, flags, rest)
		}
	}
}

func TestParseSimple(t *testing.T) {
	cases := []struct{ in, name string }{
		{"apt-get install x", "apt-get"},
		{"  DEBIAN_FRONTEND=noninteractive /usr/bin/apt-get install x", "apt-get"},
		{"env -i A=b apt install x", "apt"},
		{"sudo -E apt-get update", "apt-get"},
		{"'apt-get' update", "apt-get"},
		{"A=b", ""},
		{"nice -n 10 apt-get update", "10"},
	}
	for _, c := range cases {
		if s := parseSimple(c.in); s.name != c.name {
			t.Errorf("parseSimple(%q).name = %q, want %q", c.in, s.name, c.name)
		}
	}
	got := splitCommands("a && b || c; d | e & f (g) h\ni")
	want := []string{"a ", " b ", " c", " d ", " e ", " f ", "g", " h", "i"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("splitCommands = %q", got)
	}
}

func TestBuildContext(t *testing.T) {
	for in, want := range map[string]string{
		"containers/go/Containerfile":      "containers",
		"containers/go/Dockerfile":         "containers/go",
		"containers/a/b/Containerfile":     "containers/a/b",
		"workloads/shop/api/Containerfile": "workloads/shop/api",
		"Dockerfile":                       ".",
	} {
		if got := buildContext(in); got != want {
			t.Errorf("buildContext(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestBases(t *testing.T) {
	root := t.TempDir()
	data := base() + "FROM docker.io/library/debian@sha256:" + hexA + " AS b\n" +
		"FROM B\n" +
		"FROM 0\n" +
		"FROM scratch\n" +
		"FROM --platform=$BUILDPLATFORM debian:trixie\n" +
		"FROM --link docker.io/library/debian@sha256:" + hexA + "\n" +
		"FROM docker.io/library/debian@sha256:" + hexA + " AS\n" +
		"FROM docker.io/library/debian\n"
	occs, got := read(t, root, "c/Containerfile", data)
	want := []string{
		"c/Containerfile:3: image-comment: docker.io/library/debian@sha256:" + hexA + `: no comment line "# <repo>:<tag> released <YYYY-MM-DD>" directly above`,
		"c/Containerfile:5: image-digest: 0: not <repo>@sha256:<digest>",
		"c/Containerfile:7: image-digest: debian:trixie: not <repo>@sha256:<digest>",
		"c/Containerfile:8: unreadable: -: the FROM flag --link, where only --platform is read",
		"c/Containerfile:9: unreadable: -: not FROM [--platform=<value>] <image> [AS <name>]",
		"c/Containerfile:10: image-digest: docker.io/library/debian: not <repo>@sha256:<digest>",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("lines =\n%q\nwant\n%q", got, want)
	}
	if len(occs) != 1 || occs[0].Line != 2 || occs[0].Kind != pin.Image || occs[0].Date != "2026-10-01" {
		t.Errorf("occurrences %+v", occs)
	}
}

func TestFromImages(t *testing.T) {
	root := t.TempDir()
	data := base() +
		comment + "FROM docker.io/library/debian@sha256:" + hexA + " AS a\n" +
		"FROM a AS b\n" +
		"COPY --from=a /x /x\n" +
		"COPY --from=1 /x /x\n" +
		"COPY --from=$IMG /x /x\n" +
		comment + "COPY --from=docker.io/library/debian@sha256:" + hexA + " /x /x\n" +
		"RUN --mount=type=bind,from=docker.io/library/busybox:1.37,target=/b true\n" +
		"RUN --mount=type=cache,id=x-$TARGETARCH,target=/c true\n" +
		"RUN --mount=\"type=bind,from=docker.io/library/alpine:3\" true\n"
	occs, got := read(t, root, "c/Containerfile", data)
	want := []string{
		"c/Containerfile:8: unreadable: $IMG: a --from assembled from a variable can't be pinned or dated",
		"c/Containerfile:11: image-digest: docker.io/library/busybox:1.37: a tag without a digest; pin <repo>@sha256:<digest>",
		"c/Containerfile:13: unreadable: -: a --mount option holding \", whose quoted fields pin-check doesn't read",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("lines =\n%q\nwant\n%q", got, want)
	}
	if len(occs) != 3 || occs[2].Line != 10 {
		t.Errorf("occurrences %q", pins(occs))
	}
}

func TestApt(t *testing.T) {
	root := t.TempDir()
	write(t, root, "c/s", snap)
	data := base() + "COPY s /etc/apt/apt.conf.d/80s\n" +
		"RUN apt update && apt-get --yes --quiet reinstall aa=1 && apt download bb=1:2.0~rc1+x-3\n" +
		"RUN apt-get install -y\n" +
		"RUN apt-get install -qy aa=1\n" +
		"RUN apt-get install aa:amd64=1 BB=1 cc=\n" +
		"RUN apt-get upgrade\n" +
		"RUN apt-get install $PKG\n" +
		"RUN aptitude install aa=1\n" +
		"RUN echo x | xargs /usr/sbin/apt-get install\n" +
		"RUN apt-get clean && apt-get autoremove -y x\n" +
		"RUN [\"apt-get\", \"install\", \"-y\", \"jj\"]\n" +
		"RUN [\"apt-get\", \n"
	occs, got := read(t, root, "c/Containerfile", data)
	want := []string{
		"c/Containerfile:5: os-package: -: apt-get install with no package",
		"c/Containerfile:6: os-package: -: the apt-get option -qy, which can change the sources, the snapshot or the versions",
		"c/Containerfile:7: os-package: BB=1: not pinned as <name>=<version>",
		"c/Containerfile:7: os-package: aa:amd64=1: not pinned as <name>=<version>",
		"c/Containerfile:7: os-package: cc=: not pinned as <name>=<version>",
		"c/Containerfile:8: os-package: -: apt-get upgrade isn't allowed: only update, clean, autoclean, remove, purge, autoremove, install, reinstall and download",
		"c/Containerfile:9: unreadable: -: a package manager command with a quote, variable, wildcard or redirection: $PKG",
		"c/Containerfile:10: os-package: -: aptitude isn't allowed: OS packages come from Debian through apt-get or apt, at exact versions from a dated snapshot",
		"c/Containerfile:11: unreadable: -: a package manager in a word that isn't the command, which pin-check can't read: /usr/sbin/apt-get",
		"c/Containerfile:13: os-package: jj: not pinned as <name>=<version>",
		"c/Containerfile:14: unreadable: -: a JSON-form RUN that isn't an array of strings",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("lines =\n%q\nwant\n%q", got, want)
	}
	want = []string{
		"docker.io/library/debian@sha256:" + hexA + " c/Containerfile",
		"aa=1 c/Containerfile", "bb=1:2.0~rc1+x-3 c/Containerfile", "c/s:1 apt-snapshot",
	}
	var have []string
	for _, o := range occs {
		switch o.Kind {
		case pin.AptSnapshot:
			have = append(have, o.Path+":1 apt-snapshot")
			if o.Pin != "apt-snapshot@20261001T000000Z" || o.Date != "2026-10-01" || !o.Dated {
				t.Errorf("snapshot %+v", o)
			}
		default:
			have = append(have, o.Pin+" "+o.Path)
		}
	}
	if !reflect.DeepEqual(have, want) {
		t.Errorf("occurrences %q", have)
	}
}

// TestSnapshot covers the settings COPY: where it must be, what counts as one, and its file.
func TestSnapshot(t *testing.T) {
	cases := []struct {
		name, files, data string
		want              []string
	}{
		{"missing COPY", "", "RUN apt-get update && apt-get install -y aa=1\n",
			[]string{"c/Containerfile:3: os-package: -: no earlier COPY of an APT snapshot settings file apt reads to /etc/apt/apt.conf.d/, in this stage or the stages it is built from, so nothing dates the packages"}},
		{"COPY after install", "c/s=" + snap, "RUN apt-get install -y aa=1\nCOPY s /etc/apt/apt.conf.d/80s\nRUN apt-get install -y bb=1\n",
			[]string{"c/Containerfile:3: os-package: -: no earlier COPY of an APT snapshot settings file apt reads to /etc/apt/apt.conf.d/, in this stage or the stages it is built from, so nothing dates the packages"}},
		{"update only", "", "RUN apt-get update\n", nil},
		{"missing file", "", "COPY s /etc/apt/apt.conf.d/80s\nRUN apt-get install -y aa=1\n",
			[]string{"c/Containerfile:4: os-package: -: the settings COPY at line 3 names s, which isn't a file in the build context c"}},
		{"wildcard", "c/s=" + snap, "COPY s* /etc/apt/apt.conf.d/80s\nRUN apt-get install -y aa=1\n",
			[]string{"c/Containerfile:4: os-package: -: the settings COPY at line 3 names s*, which pin-check can't resolve: a quote, variable or wildcard"}},
		{"testdata", "c/testdata/s=" + snap, "COPY testdata/s /etc/apt/apt.conf.d/80s\nRUN apt-get install -y aa=1\n",
			[]string{"c/Containerfile:4: os-package: -: the settings COPY at line 3 names testdata/s, which has a testdata component"}},
		{"leading .. stays in the context", "c/s=" + snap, "COPY ../../s /etc/apt/apt.conf.d/80s\nRUN apt-get install -y aa=1\n", nil},
		{"chown and chmod", "c/s=" + snap, "COPY --chown=0:0 --chmod=644 s /etc/apt/apt.conf.d/80s\nRUN apt-get install -y aa=1\n", nil},
		{"relative to WORKDIR", "c/s=" + snap, "WORKDIR /etc/apt\nCOPY s apt.conf.d/80s\nWORKDIR /\nRUN apt-get install -y aa=1\n", nil},
		{"--link isn't a settings COPY", "c/s=" + snap, "COPY --link s /etc/apt/apt.conf.d/80s\nRUN apt-get install -y aa=1\n",
			[]string{
				"c/Containerfile:3: os-package: -: COPY to /etc/apt/apt.conf.d/ besides the settings COPY: exactly one settings file dates the stage",
				"c/Containerfile:4: os-package: -: no earlier COPY of an APT snapshot settings file apt reads to /etc/apt/apt.conf.d/, in this stage or the stages it is built from, so nothing dates the packages",
			}},
		{"a second snapshot in another case", "c/s=APT::Snapshot \"20261001T000000Z\";\nApt::snapshot \"20990101T000000Z\";\n", "COPY s /etc/apt/apt.conf.d/80s\nRUN apt-get install -y aa=1\n",
			[]string{"c/s:2: os-package: -: not one of the apt settings dev-images 3.3 allows, each byte for byte on its own line"}},
		{"no setting", "c/s=Acquire::Check-Valid-Until \"false\";\n", "COPY s /etc/apt/apt.conf.d/80s\nRUN apt-get install -y aa=1\n",
			[]string{`c/s:1: os-package: -: no line APT::Snapshot "<YYYYMMDD>T<hhmmss>Z";`}},
		{"bad form", "c/s=APT::Snapshot \"2026-10-01\";\n", "COPY s /etc/apt/apt.conf.d/80s\nRUN apt-get install -y aa=1\n",
			[]string{"c/s:1: os-package: -: not one of the apt settings dev-images 3.3 allows, each byte for byte on its own line"}},
		{"bad date", "c/s=APT::Snapshot \"20261399T000000Z\";\n", "COPY s /etc/apt/apt.conf.d/80s\nRUN apt-get install -y aa=1\n",
			[]string{"c/s:1: os-package: -: the snapshot 20261399T000000Z isn't a date and time"}},
		{"CR", "c/s=" + strings.TrimSuffix(snap, "\n") + "\r\n", "COPY s /etc/apt/apt.conf.d/80s\nRUN apt-get install -y aa=1\n",
			[]string{"c/s:1: os-package: -: an APT snapshot settings file that holds a CR byte"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			if c.files != "" {
				rel, data, _ := strings.Cut(c.files, "=")
				write(t, root, rel, data)
			}
			_, got := read(t, root, "c/Containerfile", base()+c.data)
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("lines =\n%q\nwant\n%q", got, c.want)
			}
		})
	}
}

func TestSnapshotSymlink(t *testing.T) {
	root := t.TempDir()
	write(t, root, "elsewhere/s", snap)
	if err := os.MkdirAll(filepath.Join(root, "c"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "elsewhere/s"), filepath.Join(root, "c/s")); err != nil {
		t.Fatal(err)
	}
	_, got := read(t, root, "c/Containerfile", base()+"COPY s /etc/apt/apt.conf.d/80s\nRUN apt-get install -y aa=1\n")
	want := []string{"c/Containerfile:4: os-package: -: the settings COPY at line 3 names s, which passes through a symlink"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("lines = %q", got)
	}
}

// TestSnapshotOnce: a settings file copied by two files and four stages has one occurrence, at the file.
func TestSnapshotOnce(t *testing.T) {
	root := t.TempDir()
	write(t, root, "containers/apt/s", "Acquire::Check-Valid-Until \"false\";\n"+snap)
	r := New(root, nil)
	data := base() + "COPY apt/s /etc/apt/apt.conf.d/80s\nRUN apt-get update\n"
	var occs []pin.Occurrence
	for _, rel := range []string{"containers/a/Containerfile", "containers/b/Containerfile"} {
		write(t, root, rel, data+data)
		o, f := r.Read(scan.File{Rel: rel, Data: data + data})
		if len(f) != 0 {
			t.Errorf("%s: %+v", rel, f)
		}
		occs = append(occs, o...)
	}
	n := 0
	for _, o := range occs {
		if o.Kind == pin.AptSnapshot {
			n++
			if o.Path != "containers/apt/s" || o.Line != 2 {
				t.Errorf("snapshot %+v", o)
			}
		}
	}
	if n != 1 {
		t.Errorf("%d snapshot occurrences", n)
	}
}

func TestAptConfiguration(t *testing.T) {
	root := t.TempDir()
	write(t, root, "c/s", snap)
	settings := "COPY s /etc/apt/apt.conf.d/80s\n"
	cases := []struct {
		name, data string
		want       []string
	}{
		{"allowed removals", "RUN rm -f /etc/apt/apt.conf.d/docker-clean\nRUN apt-get update && apt-get install -y aa=1 && rm -f '/etc/apt/apt.conf.d/80s'\nRUN true\n", nil},
		{"apt after removal", "RUN rm -f /etc/apt/apt.conf.d/80s\nRUN true && apt-get update\n",
			[]string{"c/Containerfile:5: os-package: -: apt-get after the settings file is removed reads the live archive, which nothing dates"}},
		{"another rm", "RUN apt-get update\nRUN rm -rf /etc/apt/apt.conf.d/80s\n",
			[]string{"c/Containerfile:5: os-package: -: a RUN word with /etc/apt, which changes apt's configuration, so the snapshot no longer dates the packages: /etc/apt/apt.conf.d/80s"}},
		{"quoted path", "RUN apt-get update\nRUN echo x > \"/etc/\"apt/apt.conf\n",
			[]string{"c/Containerfile:5: os-package: -: a RUN word with /etc/apt, which changes apt's configuration, so the snapshot no longer dates the packages: /etc/apt/apt.conf"}},
		{"in a flag", "RUN --mount=type=bind,source=x,target=/etc/apt/sources.list apt-get update\n",
			[]string{"c/Containerfile:4: os-package: -: a RUN word with /etc/apt, which changes apt's configuration, so the snapshot no longer dates the packages: --mount=type=bind,source=x,target=/etc/apt/sources.list"}},
		{"APT_CONFIG", "ARG APT_CONFIG\nRUN APT_CONFIG=/x apt-get update\n",
			[]string{
				"c/Containerfile:4: os-package: -: APT_CONFIG replaces apt's configuration, so the snapshot no longer dates the packages",
				"c/Containerfile:5: os-package: -: APT_CONFIG replaces apt's configuration, so the snapshot no longer dates the packages",
			}},
		{"destinations", "WORKDIR /etc\nCOPY x apt/\nADD y /\nCOPY --from=0 /etc/apt /etc/apt\nCOPY z /etc/aptitude\nCOPY ./w ../etc/./apt//x\nRUN apt-get update\n",
			[]string{
				"c/Containerfile:5: os-package: -: COPY to /etc/apt changes apt's configuration, so the snapshot no longer dates the packages",
				"c/Containerfile:6: os-package: -: ADD to / changes apt's configuration, so the snapshot no longer dates the packages",
				"c/Containerfile:7: os-package: -: COPY to /etc/apt changes apt's configuration, so the snapshot no longer dates the packages",
				"c/Containerfile:9: os-package: -: COPY to /etc/apt/x changes apt's configuration, so the snapshot no longer dates the packages",
			}},
		{"unresolved", "WORKDIR $HOME\nCOPY x y\nCOPY x $D\nRUN apt-get update\n",
			[]string{
				"c/Containerfile:4: unreadable: -: a WORKDIR pin-check can't resolve, in a stage the apt rules bind",
				"c/Containerfile:5: unreadable: -: a destination pin-check can't resolve, in a stage the apt rules bind: y",
				"c/Containerfile:6: unreadable: -: a destination pin-check can't resolve, in a stage the apt rules bind: $D",
			}},
		{"no apt, nothing checked", "RUN sed -i x /etc/apt/sources.list\nENV APT_CONFIG=/x\n", nil},
		{"mount targets",
			"RUN --mount=type=bind,source=s,target=/etc/apt/sources.list.d/s apt-get update\n" +
				"RUN --mount=type=tmpfs,destination=/etc true\n" +
				"RUN --mount=type=bind,source=s,dst=/ true\n" +
				"RUN --mount=type=cache,id=x-$TARGETARCH,target=/var/lib/apt/lists apt-get update\n" +
				"WORKDIR /etc\n" +
				"RUN --mount=type=bind,source=s,dst=apt true\n" +
				"RUN --mount=type=bind,source=s,target=aptitude true\n" +
				"RUN --mount=type=secret,id=k,target=$T true\n",
			[]string{
				"c/Containerfile:4: os-package: -: a RUN word with /etc/apt, which changes apt's configuration, so the snapshot no longer dates the packages: --mount=type=bind,source=s,target=/etc/apt/sources.list.d/s",
				"c/Containerfile:5: os-package: -: a RUN --mount at /etc, which changes apt's configuration for this RUN, so the snapshot no longer dates the packages",
				"c/Containerfile:6: os-package: -: a RUN --mount at /, which changes apt's configuration for this RUN, so the snapshot no longer dates the packages",
				"c/Containerfile:9: os-package: -: a RUN --mount at /etc/apt, which changes apt's configuration for this RUN, so the snapshot no longer dates the packages",
				"c/Containerfile:11: unreadable: -: a --mount target pin-check can't resolve, in a stage the apt rules bind: $T",
			}},
		{"RUN in WORKDIR /etc/apt",
			"WORKDIR /etc/apt/apt.conf.d\nRUN rm -f /etc/apt/apt.conf.d/docker-clean\nRUN rm -f /etc/apt/apt.conf.d/docker-clean && touch x\nRUN echo ok\nWORKDIR /\nRUN apt-get update\n",
			[]string{
				"c/Containerfile:6: os-package: -: a RUN in WORKDIR /etc/apt/apt.conf.d, where a relative path changes apt's configuration, so the snapshot no longer dates the packages",
				"c/Containerfile:7: os-package: -: a RUN in WORKDIR /etc/apt/apt.conf.d, where a relative path changes apt's configuration, so the snapshot no longer dates the packages",
			}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, got := read(t, root, "c/Containerfile", base()+settings+c.data)
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("lines =\n%q\nwant\n%q", got, c.want)
			}
		})
	}
}

func TestDpkg(t *testing.T) {
	root := t.TempDir()
	stages := base() + "RUN true\n" + comment + "FROM docker.io/library/debian@sha256:" + hexA + " AS dl\n" + "RUN true\nFROM dl AS final\n"
	cases := []struct {
		name, run string
		ok        bool
	}{
		{"bound", "RUN --mount=type=bind,from=dl,source=/out/az,target=/tmp/az.deb dpkg -i /tmp/az.deb", true},
		{"bound by index", "RUN --mount=type=bind,from=1,source=/out/az,target=/tmp/az.deb dpkg --unpack /tmp/az.deb", true},
		{"bound by stage name in another case", "RUN --mount=type=bind,from=DL,source=/out/az,target=/tmp/az.deb dpkg --install /tmp/az.deb", true},
		{"not dpkg -i", "RUN dpkg --print-architecture", true},
		{"no mount", "RUN dpkg -i /tmp/az.deb", false},
		{"not a pins.yaml tool", "RUN --mount=type=bind,from=dl,source=/out/other,target=/tmp/az.deb dpkg -i /tmp/az.deb", false},
		{"another target", "RUN --mount=type=bind,from=dl,source=/out/az,target=/tmp/x.deb dpkg -i /tmp/az.deb", false},
		{"a later stage", "RUN --mount=type=bind,from=final,source=/out/az,target=/tmp/az.deb dpkg -i /tmp/az.deb", false},
		{"not a bind", "RUN --mount=type=cache,from=dl,source=/out/az,target=/tmp/az.deb dpkg -i /tmp/az.deb", false},
		{"two files", "RUN --mount=type=bind,from=dl,source=/out/az,target=/tmp/az.deb dpkg -i /tmp/az.deb /tmp/b.deb", false},
		{"clustered -Ri", "RUN dpkg -Ri /tmp/az.deb", false},
		{"clustered -iG", "RUN dpkg -iG /tmp/az.deb", false},
		{"clustered -Ri, bound", "RUN --mount=type=bind,from=dl,source=/out/az,target=/tmp/az.deb dpkg -Ri /tmp/az.deb", true},
		{"a long option holding i isn't clustered", "RUN dpkg --print-foreign-architectures", true},
		{"no i among the short options", "RUN dpkg -L az", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, got := read(t, root, "c/Containerfile", stages+c.run+"\n", "az")
			// A later stage's name isn't an earlier stage, so it is also read as an image and fails image-digest.
			if (len(got) == 0) != c.ok || (!c.ok && !strings.Contains(strings.Join(got, "\n"), "c/Containerfile:8: os-package: -: dpkg ")) {
				t.Errorf("lines = %q", got)
			}
		})
	}
}

func TestAddAndInstructions(t *testing.T) {
	root := t.TempDir()
	data := base() +
		"ADD https://example.com/a /a\n" +
		"ADD --checksum=sha256:" + hexA + " \"git@github.com:x/y.git\" /y\n" +
		"ADD $SRC /z\n" +
		"ADD [\"local\", \"http://example.com/b\", \"/b\"]\n" +
		"ADD local /c\n" +
		"onbuild RUN x\n" +
		"copy <<EOF /d\n" +
		"run apk add x\n"
	_, got := read(t, root, "c/Containerfile", data)
	want := []string{
		"c/Containerfile:3: tool-pin: https://example.com/a: an ADD download: downloads go through containers/pins.yaml",
		`c/Containerfile:4: unreadable: "git@github.com:x/y.git": an ADD source with $, a quote or \, which could name a download once BuildKit expands it`,
		"c/Containerfile:5: unreadable: $SRC: an ADD source with $, a quote or \\, which could name a download once BuildKit expands it",
		"c/Containerfile:6: tool-pin: http://example.com/b: an ADD download: downloads go through containers/pins.yaml",
		"c/Containerfile:8: unreadable: -: ONBUILD, whose instruction runs in another build that pin-check doesn't see",
		"c/Containerfile:9: unreadable: -: a heredoc, which pin-check doesn't read",
		"c/Containerfile:10: os-package: -: apk isn't allowed: OS packages come from Debian through apt-get or apt, at exact versions from a dated snapshot",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("lines =\n%q\nwant\n%q", got, want)
	}
}

func TestAptReads(t *testing.T) {
	for name, want := range map[string]bool{
		"80polycloud-snapshot": true, "80snap.conf": true, "80.polycloud.conf": true, "a_b-c": true,
		"80snapshot.txt": false, ".80snapshot.conf": false, ".conf": false, ".hidden": false, "80snap.": false,
		"a.conf.bak": false, "80 snap": false, "80snap~": false,
	} {
		if aptReads(name) != want {
			t.Errorf("aptReads(%q) = %v", name, !want)
		}
	}
}

// TestSettingsStrict: the settings file may hold only dev-images 3.3's lines, byte for byte.
func TestSettingsStrict(t *testing.T) {
	devImages := strings.Join([]string{
		`APT::Snapshot "20261001T000000Z";`,
		`Acquire::Check-Valid-Until "false";`,
		`Acquire::Snapshots::URI::Host::deb.debian.org "http://snapshot.debian.org/archive/@PATH@/@SNAPSHOTID@/";`,
		`Acquire::Snapshots::URI::Override::Label::Debian "http://snapshot.debian.org/archive/debian/@SNAPSHOTID@/";`,
		`Acquire::Snapshots::URI::Override::Label::Debian-Security "http://snapshot.debian.org/archive/debian-security/@SNAPSHOTID@/";`,
	}, "\n") + "\n"
	const not = "os-package: -: not one of the apt settings dev-images 3.3 allows, each byte for byte on its own line"
	cases := []struct{ name, extra, want string }{
		{"dev-images 3.3's lines", "", ""},
		{"block form", "APT { Snapshot \"20261101T000000Z\"; };\n", "c/s:6: " + not},
		{"include", "#include /tmp/x\n", "c/s:6: " + not},
		{"clear", "#clear APT::Snapshot;\n", "c/s:6: " + not},
		{"comment", "// a comment\n", "c/s:6: " + not},
		{"blank line", "\n", "c/s:6: " + not},
		{"leading blank", " Acquire::Check-Valid-Until \"false\";\n", "c/s:6: " + not},
		{"another value", "Acquire::Snapshots::URI::Host::deb.debian.org \"http://snapshot.debian.org/archive/@PATH@/20991231T000000Z/\";\n", "c/s:6: " + not},
		{"lower-case snapshot", "apt::snapshot \"20990101T000000Z\";\n", "c/s:6: " + not},
		{"second snapshot", "APT::Snapshot \"20990101T000000Z\";\n", "c/s:6: os-package: -: a second APT::Snapshot setting, which would win over the first"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "c/s", devImages+c.extra)
			occs, got := read(t, root, "c/Containerfile", base()+"COPY s /etc/apt/apt.conf.d/80polycloud-snapshot\nRUN apt-get install -y aa=1\n")
			if strings.Join(got, "\n") != c.want {
				t.Errorf("lines = %q", got)
			}
			// The snapshot line is still read and dated, at its own line.
			if n := len(occs); n != 3 || occs[2].Pin != "apt-snapshot@20261001T000000Z" || occs[2].Line != 1 {
				t.Errorf("occurrences %q", pins(occs))
			}
		})
	}
}

// TestChains covers FROM <stage> chains: a stage continues its ancestors for the apt rules, siblings are
// independent, and only the chains of stages with an apt command of their own are bound.
func TestChains(t *testing.T) {
	root := t.TempDir()
	write(t, root, "c/s", snap)
	settings := "COPY s /etc/apt/apt.conf.d/80s\n"
	cases := []struct {
		name, data string
		want       []string
	}{
		{"grandchild inherits the settings COPY", settings + "RUN apt-get update\nFROM base AS a\nRUN true\nFROM a AS b\nRUN apt-get install -y aa=1\n", nil},
		{"through three levels",
			settings + "RUN apt-get update\nFROM BASE AS a\nWORKDIR /etc\nFROM a AS b\nRUN true\nFROM b AS c\nCOPY x apt/y\nRUN apt-get install -y aa=1\n",
			[]string{"c/Containerfile:10: os-package: -: COPY to /etc/apt/y changes apt's configuration, so the snapshot no longer dates the packages"}},
		{"removed in a grandparent", settings + "RUN apt-get update && rm -f /etc/apt/apt.conf.d/80s\nFROM base AS a\nRUN true\nFROM a AS b\nRUN apt-get install -y aa=1\n",
			[]string{"c/Containerfile:8: os-package: -: apt-get after the settings file is removed reads the live archive, which nothing dates"}},
		{"a child without the parent's settings COPY", "RUN true\nFROM base AS a\n" + settings + "RUN apt-get install -y aa=1\nFROM base AS b\nRUN apt-get install -y bb=1\n",
			[]string{"c/Containerfile:8: os-package: -: no earlier COPY of an APT snapshot settings file apt reads to /etc/apt/apt.conf.d/, in this stage or the stages it is built from, so nothing dates the packages"}},
		{"siblings don't see each other", settings + "FROM base AS a\nWORKDIR /etc\nCOPY s /etc/apt/apt.conf.d/90s\nRUN apt-get update && rm -f /etc/apt/apt.conf.d/80s\nFROM base AS b\nCOPY x apt\nRUN apt-get install -y aa=1\n",
			[]string{"c/Containerfile:6: os-package: -: COPY to /etc/apt/apt.conf.d/ besides the settings COPY: exactly one settings file dates the stage"}},
		{"not bound without apt of its own", settings + "RUN apt-get update && rm -f /etc/apt/apt.conf.d/80s\nFROM base AS runtime\nWORKDIR $APP_HOME\nCOPY rootfs/ /\nCOPY conf/ /etc/\nRUN sed -i x /etc/apt/sources.list\nENV APT_CONFIG=/x\n", nil},
		{"bound by a later stage", settings + "RUN apt-get update\nFROM base AS runtime\nCOPY rootfs/ /\nFROM runtime AS tools\nRUN apt-get install -y aa=1\n",
			[]string{"c/Containerfile:6: os-package: -: COPY to / changes apt's configuration, so the snapshot no longer dates the packages"}},
		{"COPY . . before any WORKDIR", settings + "FROM base AS a\nCOPY . .\nRUN apt-get update\n",
			[]string{"c/Containerfile:5: os-package: -: COPY to / changes apt's configuration, so the snapshot no longer dates the packages"}},
		{"RUN under an inherited WORKDIR /etc/apt", settings + "WORKDIR /etc/apt\nFROM base AS a\nRUN apt-get update\n",
			[]string{"c/Containerfile:6: os-package: -: a RUN in WORKDIR /etc/apt, where a relative path changes apt's configuration, so the snapshot no longer dates the packages"}},
		{"mounts and WORKDIR not bound", settings + "RUN apt-get update\nFROM base AS runtime\nWORKDIR /etc/apt\nRUN touch x\nRUN --mount=type=tmpfs,target=/etc true\n", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			data := comment + "FROM docker.io/library/debian@sha256:" + hexA + " AS base\n" + c.data
			_, got := read(t, root, "c/Containerfile", data)
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("lines =\n%q\nwant\n%q", got, c.want)
			}
		})
	}
}

// TestCopyAddArguments: COPY and ADD are read once, in either form, before every check.
func TestCopyAddArguments(t *testing.T) {
	root := t.TempDir()
	data := base() +
		"ADD [\"https://example.com/a\", \"/a\"]\n" +
		"ADD [\"git@github.com:o/r.git\", \"/src\"]\n" +
		"ADD deploy@example.com:o/r.git /src\n" +
		"ADD a@b:c /d\n" +
		"ADD ./a@b:c files/x@y /d\n" +
		"ADD 'x' /d\n" +
		"ADD x\\y /d\n" +
		"ADD [\"$SRC\", \"/d\"]\n" +
		"ADD [\"a\"]\n" +
		"COPY []\n" +
		"ADD [1, 2]\n" +
		"COPY [\"a\" \"b\"]\n" +
		"COPY --from=[x] /a /b\n"
	_, got := read(t, root, "c/Containerfile", data)
	const shape = "unreadable: -: a %s starting with [ that isn't a JSON array of at least two strings"
	const quoted = "an ADD source with $, a quote or \\, which could name a download once BuildKit expands it"
	want := []string{
		"c/Containerfile:3: tool-pin: https://example.com/a: an ADD download: downloads go through containers/pins.yaml",
		"c/Containerfile:4: tool-pin: git@github.com:o/r.git: an ADD download: downloads go through containers/pins.yaml",
		"c/Containerfile:5: tool-pin: deploy@example.com:o/r.git: an ADD download: downloads go through containers/pins.yaml",
		"c/Containerfile:6: tool-pin: a@b:c: an ADD download: downloads go through containers/pins.yaml",
		"c/Containerfile:8: unreadable: 'x': " + quoted,
		"c/Containerfile:9: unreadable: x\\y: " + quoted,
		"c/Containerfile:10: unreadable: $SRC: " + quoted,
		"c/Containerfile:11: " + strings.Replace(shape, "%s", "ADD", 1),
		"c/Containerfile:12: " + strings.Replace(shape, "%s", "COPY", 1),
		"c/Containerfile:13: " + strings.Replace(shape, "%s", "ADD", 1),
		"c/Containerfile:14: " + strings.Replace(shape, "%s", "COPY", 1),
		"c/Containerfile:15: image-digest: [x]: not <repo>@sha256:<digest>",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("lines =\n%q\nwant\n%q", got, want)
	}
}

func TestSplitFlagsRaw(t *testing.T) {
	flags, raws, rest := splitFlags(`--mount=type=bind,"target=/x" --a='b c' --d=e\ f cmd`)
	if want := []string{"--mount=type=bind,target=/x", "--a=b c", "--d=e f"}; !reflect.DeepEqual(flags, want) {
		t.Errorf("flags %q", flags)
	}
	if want := []string{`--mount=type=bind,"target=/x"`, `--a='b c'`, `--d=e\ f`}; !reflect.DeepEqual(raws, want) || rest != "cmd" {
		t.Errorf("raws %q, rest %q", raws, rest)
	}
}

// TestOneAptLinePerLine: a line reports at most one apt-configuration line, unreadable first, then the first rule of
// plan 3.7 that matches (fix round 18).
func TestOneAptLinePerLine(t *testing.T) {
	root := t.TempDir()
	write(t, root, "c/s", snap)
	const word = "c/Containerfile:%d: os-package: -: a RUN word with /etc/apt, which changes apt's configuration, so the snapshot no longer dates the packages: "
	at := func(n int, s string) string { return strings.Replace(s, "%d", strconv.Itoa(n), 1) }
	data := base() + "COPY s /etc/apt/apt.conf.d/80s\n" +
		"RUN APT_CONFIG=/x apt-get update && cat /etc/apt/y\n" +
		"RUN --mount=type=bind,source=s,target=$T cat /etc/apt/y\n" +
		"RUN --mount=type=tmpfs,target=/etc APT_CONFIG=/x apt-get update\n" +
		"WORKDIR /etc/apt\n" +
		"RUN rm -f /etc/apt/apt.conf.d/80s && apt-get update && echo APT_CONFIG\n" +
		"WORKDIR /\n" +
		"RUN apt-get update && echo APT_CONFIG\n"
	_, got := read(t, root, "c/Containerfile", data)
	want := []string{
		at(4, word) + "/etc/apt/y",
		"c/Containerfile:5: unreadable: -: a --mount target pin-check can't resolve, in a stage the apt rules bind: $T",
		"c/Containerfile:6: os-package: -: a RUN --mount at /etc, which changes apt's configuration for this RUN, so the snapshot no longer dates the packages",
		"c/Containerfile:8: os-package: -: a RUN in WORKDIR /etc/apt, where a relative path changes apt's configuration, so the snapshot no longer dates the packages",
		"c/Containerfile:10: os-package: -: APT_CONFIG replaces apt's configuration, so the snapshot no longer dates the packages",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("lines =\n%q\nwant\n%q", got, want)
	}
}

// TestMountValues: --mount values are read as written, split at , with keys in any case (fix round 19).
func TestMountValues(t *testing.T) {
	root := t.TempDir()
	write(t, root, "c/s", snap)
	data := base() + "COPY s /etc/apt/apt.conf.d/80s\nRUN apt-get update\n" +
		"WORKDIR /etc\n" +
		"RUN --mount=type=bind,source=s,TARGET=apt/x true\n" +
		"RUN --mount=type=bind,source=s,Destination=apt true\n" +
		"RUN --mount=type=bind,source=s,target='/tmp/x' true\n" +
		"RUN --mount=type=bind,source=s,target=/tmp/a\\ b true\n" +
		"RUN --mount=type=bind,source=s,target=/tmp/x,dst=/ true\n" +
		"RUN --mount=type=bind,FROM=docker.io/library/busybox:1.37,target=/b true\n" +
		"RUN --mount=type=bind,source=s,target=/tmp/x,\"type\"=cache true\n" +
		"RUN --mount=type=cache,ID=x-$TARGETARCH,target=/var/cache/apt true\n" +
		"RUN --mount=type=bind,'from'=docker.io/library/busybox:1.37,target=/b true\n" +
		"RUN --mount=type=bind,fr\\om=docker.io/library/busybox:1.37,target=/b true\n" +
		"RUN --mount=type=bind,source=s,'dst'=apt true\n" +
		"RUN --mount=type=bind,source=s,,target=/tmp true\n"
	_, got := read(t, root, "c/Containerfile", data)
	const key = "unreadable: -: a --mount key that isn't plain letters, which BuildKit reads after stripping quotes and \\ escapes: "
	want := []string{
		"c/Containerfile:6: os-package: -: a RUN --mount at /etc/apt/x, which changes apt's configuration for this RUN, so the snapshot no longer dates the packages",
		"c/Containerfile:7: os-package: -: a RUN --mount at /etc/apt, which changes apt's configuration for this RUN, so the snapshot no longer dates the packages",
		"c/Containerfile:8: unreadable: -: a --mount target pin-check can't resolve, in a stage the apt rules bind: '/tmp/x'",
		"c/Containerfile:9: unreadable: -: a --mount target pin-check can't resolve, in a stage the apt rules bind: /tmp/a\\ b",
		"c/Containerfile:10: os-package: -: a RUN --mount at /, which changes apt's configuration for this RUN, so the snapshot no longer dates the packages",
		"c/Containerfile:11: image-digest: docker.io/library/busybox:1.37: a tag without a digest; pin <repo>@sha256:<digest>",
		"c/Containerfile:12: unreadable: -: a --mount option holding \", whose quoted fields pin-check doesn't read",
		"c/Containerfile:14: " + key + "'from'",
		"c/Containerfile:15: " + key + "fr\\om",
		"c/Containerfile:16: " + key + "'dst'",
		"c/Containerfile:17: " + key,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("lines =\n%q\nwant\n%q", got, want)
	}
}

// TestDpkgMounts covers owner-decisions-1 items 12 to 14 in a stage the apt rules don't bind: every mount at the
// file is the bound form, mount targets and the file resolve, and both are resolved before they are compared.
func TestDpkgMounts(t *testing.T) {
	root := t.TempDir()
	stages := comment + "FROM docker.io/library/debian@sha256:" + hexA + " AS dl\nFROM dl AS final\n"
	const bound = "--mount=type=bind,from=dl,source=/out/az,target=/tmp/az.deb "
	const form = "type=bind,from=<an earlier stage>,source=/out/<a tool of containers/pins.yaml>,target=/tmp/az.deb"
	cases := []struct{ name, data, want string }{
		{"a second mount at the file", "RUN " + bound + "--mount=type=bind,from=dl,source=/other.deb,target=/tmp/az.deb dpkg -i /tmp/az.deb\n",
			"c/Containerfile:4: os-package: -: dpkg -i /tmp/az.deb has a --mount at /tmp/az.deb that isn't " + form},
		{"a second mount at the file, cleaned", "RUN " + bound + "--mount=type=bind,from=dl,source=/other.deb,dst=/tmp/x/../az.deb dpkg -i /tmp/az.deb\n",
			"c/Containerfile:4: os-package: -: dpkg -i /tmp/az.deb has a --mount at /tmp/az.deb that isn't " + form},
		{"a second mount elsewhere", "RUN " + bound + "--mount=type=cache,target=/var/cache/x dpkg -i /tmp/az.deb\n", ""},
		{"the target cleaned", "RUN --mount=type=bind,from=dl,source=/out/az,target=/tmp/./az.deb dpkg -i /tmp//az.deb\n", ""},
		{"a relative target after WORKDIR", "WORKDIR /tmp\nRUN --mount=type=bind,from=dl,source=/out/az,target=az.deb dpkg -i /tmp/az.deb\n", ""},
		{"an inherited WORKDIR", "WORKDIR /tmp\nFROM final AS more\nRUN --mount=type=bind,from=dl,source=/out/az,target=az.deb dpkg -i /tmp/az.deb\n", ""},
		{"a variable target", "RUN " + bound + "--mount=type=bind,from=dl,source=/other.deb,target=/tmp/$X dpkg -i /tmp/az.deb\n",
			"c/Containerfile:4: unreadable: -: a --mount target pin-check can't resolve, on a RUN that installs with dpkg: /tmp/$X"},
		{"a relative target after an unresolved WORKDIR", "WORKDIR $D\nRUN --mount=type=bind,from=dl,source=/out/az,target=az.deb dpkg -i /tmp/az.deb\n",
			"c/Containerfile:5: unreadable: -: a --mount target pin-check can't resolve, on a RUN that installs with dpkg: az.deb"},
		{"a relative file", "WORKDIR /tmp\nRUN " + bound + "dpkg -i az.deb\n",
			"c/Containerfile:5: unreadable: -: dpkg -i of a relative file, which pin-check doesn't resolve: az.deb"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, got := read(t, root, "c/Containerfile", stages+c.data, "az")
			if strings.Join(got, "\n") != c.want {
				t.Errorf("lines =\n%q\nwant\n%q", got, c.want)
			}
		})
	}
}

func TestDpkgMountKeys(t *testing.T) {
	root := t.TempDir()
	stages := comment + "FROM docker.io/library/debian@sha256:" + hexA + " AS dl\nFROM dl AS final\n"
	const other = "c/Containerfile:4: os-package: -: dpkg -i /tmp/az.deb has a --mount at /tmp/az.deb that isn't "
	cases := []struct{ name, run, want string }{
		{"keys in any case, src alias", "RUN --mount=TYPE=bind,From=dl,SRC=/out/az,Target=/tmp/az.deb dpkg -i /tmp/az.deb", ""},
		{"source and src disagree", "RUN --mount=type=bind,from=dl,source=/out/az,src=/out/other,target=/tmp/az.deb dpkg -i /tmp/az.deb", other},
		{"target and dst disagree", "RUN --mount=type=bind,from=dl,source=/out/az,target=/tmp/az.deb,dst=/tmp/x.deb dpkg -i /tmp/az.deb", other},
		{"dst without target", "RUN --mount=type=bind,from=dl,source=/out/az,dst=/tmp/az.deb dpkg -i /tmp/az.deb", other},
		{"a quoted value", "RUN --mount=type=bind,from=dl,source=/out/az,target='/tmp/az.deb' dpkg -i /tmp/az.deb",
			"c/Containerfile:4: unreadable: -: a --mount target pin-check can't resolve, on a RUN that installs with dpkg: '/tmp/az.deb'"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, got := read(t, root, "c/Containerfile", stages+c.run+"\n", "az")
			if (c.want == "" && len(got) != 0) || (c.want != "" && (len(got) != 1 || !strings.HasPrefix(got[0], c.want))) {
				t.Errorf("lines = %q", got)
			}
		})
	}
}
