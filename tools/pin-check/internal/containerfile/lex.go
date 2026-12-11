package containerfile

import (
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/andreibadescu/polycloud/tools/pin-check/internal/pin"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/report"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/scan"
)

var (
	// directiveRE is a comment line that looks like a parser directive: #, a word, =.
	directiveRE  = regexp.MustCompile(`^[ \t]*#[ \t]*[A-Za-z0-9_]+[ \t]*=`)
	envRE        = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)
	pkgNameRE    = regexp.MustCompile(`^[a-z0-9][a-z0-9+.-]+$`)
	pkgVersionRE = regexp.MustCompile(`^[A-Za-z0-9.+~:-]+$`)
	snapshotRE   = regexp.MustCompile(`^APT::Snapshot "([0-9]{8}T[0-9]{6}Z)";$`)
	// scpRE is an SCP-style Git source, <user>@<host>:<path>, for any user (owner-decisions-1 item 9).
	scpRE = regexp.MustCompile(`^[^/:@]+@[^/:]+:`)
	// mountKeyRE is a --mount key as written: plain ASCII letters (owner-decisions-1 item 11).
	mountKeyRE = regexp.MustCompile(`^[A-Za-z]+$`)
	// aptNameRE is a file name apt reads in apt.conf.d: no extension, or .conf (S34).
	aptNameRE = regexp.MustCompile(`^(?:[A-Za-z0-9_-]+|[A-Za-z0-9_.-]+\.conf)$`)
)

// allowedSettings are the lines dev-images 3.3 names for the settings file besides APT::Snapshot, byte for byte, as
// the pin gate reads them (dev-images 3.5).
var allowedSettings = map[string]bool{
	`Acquire::Check-Valid-Until "false";`: true,
	`Acquire::Snapshots::URI::Host::deb.debian.org "http://snapshot.debian.org/archive/@PATH@/@SNAPSHOTID@/";`:                      true,
	`Acquire::Snapshots::URI::Override::Label::Debian "http://snapshot.debian.org/archive/debian/@SNAPSHOTID@/";`:                   true,
	`Acquire::Snapshots::URI::Override::Label::Debian-Security "http://snapshot.debian.org/archive/debian-security/@SNAPSHOTID@/";`: true,
}

// aptReads reports whether apt reads a file of this name in apt.conf.d: not starting with ., and with no extension
// or ending in .conf.
func aptReads(name string) bool {
	return !strings.HasPrefix(name, ".") && aptNameRE.MatchString(name)
}

// managers are the OS package managers pin-check knows.
var managers = map[string]bool{
	"apt-get": true, "apt": true, "aptitude": true, "dpkg": true, "apk": true, "dnf": true, "yum": true,
	"microdnf": true, "tdnf": true, "zypper": true, "pacman": true, "rpm": true,
}

func trimBlanks(s string) string { return strings.Trim(s, " \t") }

func fields(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == '\t' })
}

// unquote removes ' and ", and \ too, so that a quoted or escaped name is still recognised.
func unquote(w string) string {
	return strings.NewReplacer(`'`, "", `"`, "", `\`, "").Replace(w)
}

// line is a logical line.
type line struct {
	n    int // its first physical line, 1-based
	text string
}

// logical joins continued lines as BuildKit does and drops comment and blank lines. A comment line that looks like
// a parser directive fails unreadable wherever it is.
func (f *file) logical() []line {
	skip := func(i int) bool {
		l := f.lines[i]
		if strings.HasPrefix(strings.TrimLeft(l, " \t"), "#") {
			if directiveRE.MatchString(l) {
				f.add(i+1, "unreadable", "-", "a parser directive, which can name an unpinned frontend image or change the escape character")
			}
			return true
		}
		return trimBlanks(l) == ""
	}
	var out []line
	for i := 0; i < len(f.lines); i++ {
		if skip(i) {
			continue
		}
		l := line{n: i + 1, text: f.lines[i]}
		for {
			t := strings.TrimRight(l.text, " \t")
			if !strings.HasSuffix(t, `\`) {
				break
			}
			l.text = t[:len(t)-1]
			j := i + 1
			for j < len(f.lines) && skip(j) {
				j++
			}
			if j == len(f.lines) {
				i = j - 1
				break
			}
			i = j
			l.text += f.lines[j]
		}
		out = append(out, l)
	}
	return out
}

// splitFlags splits an instruction's leading flags off as BuildKit does: each word that starts with -- is a flag,
// with quotes and \ processed inside it, and a bare -- ends them. It also returns each flag as written.
func splitFlags(s string) ([]string, []string, string) {
	var flags, raws []string
	i := 0
	for {
		for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
		if !strings.HasPrefix(s[i:], "--") {
			return flags, raws, s[i:]
		}
		start := i
		var b strings.Builder
		var quote byte
		for ; i < len(s); i++ {
			c := s[i]
			if quote == 0 && (c == ' ' || c == '\t') {
				break
			}
			switch {
			case quote != 0 && c == quote:
				quote = 0
				continue
			case quote == 0 && (c == '\'' || c == '"'):
				quote = c
				continue
			case c == '\\':
				if i+1 == len(s) {
					continue
				}
				i++
				c = s[i]
			}
			b.WriteByte(c)
		}
		if b.String() == "--" {
			return flags, raws, trimBlanks(s[i:])
		}
		flags = append(flags, b.String())
		raws = append(raws, s[start:i])
	}
}

// mount is a --mount value as written, split at , into <key>=<value> fields: each key, in lower case as BuildKit
// reads it, with all its values in order.
type mount map[string][]string

// parseMount splits a --mount value, as written and holding no ", at , into its fields (plan 3.7, fix rounds 19
// and 20). When a key, as written, isn't plain ASCII letters, it returns that key and false: BuildKit's flag reader
// strips quotes and \ escapes before it splits, so 'from'= or fr\om= would be a real key to it.
func parseMount(v string) (mount, string, bool) {
	m := mount{}
	for _, field := range strings.Split(v, ",") {
		k, val, _ := strings.Cut(field, "=")
		if !mountKeyRE.MatchString(k) {
			return nil, k, false
		}
		k = strings.ToLower(k)
		m[k] = append(m[k], val)
	}
	return m, "", true
}

// targetKeys are a mount's target key and its aliases.
var targetKeys = []string{"target", "dst", "destination"}

// all reports whether vals holds at least one value and each one passes ok.
func all(vals []string, ok func(string) bool) bool {
	for _, v := range vals {
		if !ok(v) {
			return false
		}
	}
	return len(vals) > 0
}

// splitCommands splits a command into simple commands at &&, ||, ;, |, &, (, ) and newlines.
func splitCommands(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '&', '|':
			out = append(out, s[start:i])
			if i+1 < len(s) && s[i+1] == s[i] {
				i++
			}
			start = i + 1
		case ';', '(', ')', '\n':
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return append(out, s[start:])
}

// simple is a simple command, split into words at blanks.
type simple struct {
	words []string
	cmd   int    // the index of the command word, -1 if there is none
	name  string // the command word after its last /
}

// parseSimple finds the command word: after leading NAME=value words, then env with its NAME=value and - words or
// one of sudo, exec, command, nice, nohup and time with its - words.
func parseSimple(text string) simple {
	w := fields(text)
	s := simple{words: w, cmd: -1}
	k := 0
	for k < len(w) && envRE.MatchString(w[k]) {
		k++
	}
	if k < len(w) {
		switch unquote(w[k]) {
		case "env":
			k++
			for k < len(w) && (envRE.MatchString(w[k]) || strings.HasPrefix(w[k], "-")) {
				k++
			}
		case "sudo", "exec", "command", "nice", "nohup", "time":
			k++
			for k < len(w) && strings.HasPrefix(w[k], "-") {
				k++
			}
		}
	}
	if k < len(w) {
		s.cmd = k
		n := unquote(w[k])
		s.name = n[strings.LastIndexByte(n, '/')+1:]
	}
	return s
}

// isManagerWord reports whether a word, with quotes removed, is a package manager's name or ends in /bin/<name> or
// /sbin/<name>.
func isManagerWord(w string) bool {
	n := unquote(w)
	if managers[n] {
		return true
	}
	for m := range managers {
		if strings.HasSuffix(n, "/bin/"+m) || strings.HasSuffix(n, "/sbin/"+m) {
			return true
		}
	}
	return false
}

// nextWorkdir returns the working directory after a WORKDIR, or "" if pin-check can't resolve it.
func nextWorkdir(prev, arg string) string {
	v := trimBlanks(arg)
	switch {
	case v == "" || strings.ContainsAny(v, "'\"\\$"):
		return ""
	case strings.HasPrefix(v, "/"):
		return path.Clean(v)
	case prev == "":
		return ""
	}
	return path.Join(prev, v)
}

// resolveDest cleans a COPY or ADD destination and resolves it against the working directory.
func resolveDest(workdir, raw string) (string, bool) {
	switch {
	case raw == "" || strings.ContainsAny(raw, "'\"\\$"):
		return "", false
	case strings.HasPrefix(raw, "/"):
		return path.Clean(raw), true
	case workdir == "":
		return "", false
	}
	return path.Join(workdir, raw), true
}

// resolve finds a COPY source in the build context, as BuildKit does (a leading / or .. stays in the context): a
// regular file inside the root, with no testdata component and no symlink on the way. It returns the path relative
// to the root, or why there is none.
func (f *file) resolve(src string) (string, string) {
	if strings.ContainsAny(src, "'\"\\$*?[") {
		return "", "pin-check can't resolve: a quote, variable or wildcard"
	}
	in := strings.TrimPrefix(path.Clean("/"+src), "/")
	rel := in
	if f.context != "." {
		rel = f.context + "/" + in
	}
	clean, why := scan.Inside(rel)
	switch {
	case why != "":
		return "", why
	case scan.Symlinked(f.root, clean):
		return "", "passes through a symlink"
	}
	info, err := os.Lstat(filepath.Join(f.root, filepath.FromSlash(clean)))
	if err != nil || !info.Mode().IsRegular() {
		return "", "isn't a file in the build context " + f.context
	}
	return clean, ""
}

// readSettings reads an APT snapshot settings file once per run, strictly, as the pin gate reads it: the line
// APT::Snapshot "<YYYYMMDD>T<hhmmss>Z"; exactly once, and otherwise only the lines of allowedSettings. Any other
// line fails os-package at that line, so apt's block form, #include, #clear, comments or a second snapshot in any
// case can't get past it. It records the snapshot's pin, dated by the timestamp.
func (f *file) readSettings(rel string) {
	if f.settings[rel] {
		return
	}
	f.settings[rel] = true
	bad := func(n int, detail string) {
		f.finds = append(f.finds, report.Finding{Path: rel, Line: n, Rule: "os-package", Pin: "-", Detail: detail})
	}
	data, why := readFile(filepath.Join(f.root, filepath.FromSlash(rel)))
	if why != "" {
		bad(1, "an APT snapshot settings file that "+why)
		return
	}
	if i := strings.IndexByte(data, '\r'); i >= 0 {
		bad(strings.Count(data[:i], "\n")+1, "an APT snapshot settings file that holds a CR byte")
		return
	}
	n, ts, date := 0, "", ""
	for i, l := range scan.SplitLines(data) {
		m := snapshotRE.FindStringSubmatch(l)
		switch {
		case m == nil && allowedSettings[l]:
		case m == nil:
			bad(i+1, "not one of the apt settings dev-images 3.3 allows, each byte for byte on its own line")
		case n > 0:
			bad(i+1, "a second APT::Snapshot setting, which would win over the first")
		default:
			t, err := time.Parse("20060102T150405Z", m[1])
			if err != nil {
				bad(i+1, "the snapshot "+m[1]+" isn't a date and time")
				continue
			}
			n, ts, date = i+1, m[1], t.Format("2006-01-02")
		}
	}
	if n == 0 {
		bad(1, `no line APT::Snapshot "<YYYYMMDD>T<hhmmss>Z";`)
		return
	}
	f.occs = append(f.occs, pin.Occurrence{
		Kind: pin.AptSnapshot, Pin: "apt-snapshot@" + ts, Path: rel, Line: n, Dated: true, Date: date,
	})
}

// readFile reads a file of at most scan.MaxSize bytes, or says why it can't.
func readFile(p string) (string, string) {
	fh, err := os.Open(p)
	if err != nil {
		return "", "can't be read"
	}
	defer fh.Close()
	b, err := io.ReadAll(io.LimitReader(fh, scan.MaxSize+1))
	switch {
	case err != nil:
		return "", "can't be read"
	case len(b) > scan.MaxSize:
		return "", "is larger than 1 MiB"
	}
	return string(b), ""
}
