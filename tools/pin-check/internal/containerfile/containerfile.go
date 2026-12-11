// Package containerfile reads Containerfiles and Dockerfiles (plan 3.7): their base and --from images, ADD
// downloads, and the OS packages their RUN lines install, each at an exact version from a dated APT snapshot that
// nothing else in the stage, or in the stages it is built FROM, can override.
package containerfile

import (
	"encoding/json"
	"fmt"
	"path"
	"strconv"
	"strings"

	"github.com/andreibadescu/polycloud/tools/pin-check/internal/images"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/pin"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/report"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/scan"
)

// Reader reads the build files of one run. It reports each APT snapshot settings file once, however many stages
// copy it.
type Reader struct {
	root     string
	tools    map[string]bool
	settings map[string]bool // settings files already read, by path relative to the root
}

// New returns a reader for the repository at root; tools are the entries of containers/pins.yaml, which a bound
// dpkg -i may install.
func New(root string, tools []string) *Reader {
	r := &Reader{root: root, tools: map[string]bool{}, settings: map[string]bool{}}
	for _, t := range tools {
		r.tools[t] = true
	}
	return r
}

// file is one build file being read.
type file struct {
	*Reader
	path    string
	context string // the build context, relative to the root
	lines   []string
	occs    []pin.Occurrence
	finds   []report.Finding
}

func (f *file) add(n int, rule, p, detail string) {
	f.finds = append(f.finds, report.Finding{Path: f.path, Line: n, Rule: rule, Pin: p, Detail: detail})
}

// inst is one instruction: a logical line, with what the first pass read from it.
type inst struct {
	n       int    // the first physical line, 1-based
	cmd     string // the instruction, upper case
	args    string // the text after the instruction word
	flags   []string
	words   []string // COPY and ADD: the sources and the destination
	bad     bool     // COPY and ADD: arguments pin-check can't read
	cmds    []simple // RUN: the simple commands
	mounts  []mount  // RUN: the --mount options, as written
	apt     bool     // RUN: an apt-get or apt command
	install bool     // RUN: an apt install, reinstall or download
	wd      string   // the effective WORKDIR at this line, resolved through the FROM <stage> chain; "" if unresolvable
}

// stage is the instructions from one FROM to the next.
type stage struct {
	index  int
	name   string // lower case, "" if none
	parent int    // the earlier stage it is built FROM, or -1
	apt    bool   // it has an apt-get or apt command of its own
	insts  []*inst
	wd     string // the effective WORKDIR at the end of the stage
}

// Read reads one build file.
func (r *Reader) Read(sf scan.File) ([]pin.Occurrence, []report.Finding) {
	f := &file{Reader: r, path: sf.Rel, context: buildContext(sf.Rel), lines: sf.Lines()}
	var stages []*stage
	names := map[string]int{} // stage name, lower case, to index
	for _, l := range f.logical() {
		text := trimBlanks(l.text)
		word, args := text, ""
		if k := strings.IndexAny(text, " \t"); k >= 0 {
			word, args = text[:k], trimBlanks(text[k:])
		}
		in := &inst{n: l.n, cmd: strings.ToUpper(word), args: args}
		switch in.cmd {
		case "ONBUILD":
			f.add(in.n, "unreadable", "-", "ONBUILD, whose instruction runs in another build that pin-check doesn't see")
			continue
		case "RUN", "COPY", "ADD":
			if strings.Contains(args, "<<") {
				f.add(in.n, "unreadable", "-", "a heredoc, which pin-check doesn't read")
				continue
			}
		case "FROM":
			st := &stage{index: len(stages), parent: -1}
			f.from(in, st, names)
			stages = append(stages, st)
			if _, dup := names[st.name]; st.name != "" && !dup {
				names[st.name] = st.index
			}
			continue
		}
		if len(stages) > 0 {
			st := stages[len(stages)-1]
			st.insts = append(st.insts, in)
		}
	}
	// The effective WORKDIR at each line (plan 3.7, owner-decisions-1 item 14): a stage built FROM an earlier one
	// starts at that stage's last WORKDIR, any other at /, and each WORKDIR resolves against the one before it.
	for _, st := range stages {
		st.wd = "/"
		if st.parent >= 0 {
			st.wd = stages[st.parent].wd
		}
		for _, in := range st.insts {
			in.wd = st.wd
			if in.cmd == "WORKDIR" {
				st.wd = nextWorkdir(st.wd, in.args)
			}
		}
	}
	for _, st := range stages {
		f.stage(st, names)
	}
	// The apt rules bind the chain of each stage with an apt command of its own: that stage and the stages it is
	// built FROM, read as one stage. Siblings are separate chains.
	for _, st := range stages {
		if !st.apt {
			continue
		}
		var chain []*inst
		for s := st; ; s = stages[s.parent] {
			chain = append(append([]*inst(nil), s.insts...), chain...)
			if s.parent < 0 {
				break
			}
		}
		f.aptChain(chain)
	}
	return f.occs, f.finds
}

// buildContext is containers/ for containers/<dir>/Containerfile, as make/containers.mk and images.yml build them,
// and otherwise the build file's own directory.
func buildContext(rel string) string {
	parts := strings.Split(rel, "/")
	if len(parts) == 3 && parts[0] == "containers" && parts[2] == "Containerfile" {
		return "containers"
	}
	if i := strings.LastIndexByte(rel, '/'); i >= 0 {
		return rel[:i]
	}
	return "."
}

// from reads FROM [--platform=<value>] <image> [AS <name>]. An earlier stage's name or scratch pins nothing;
// anything else is a canonical pin under its comment line.
func (f *file) from(in *inst, st *stage, names map[string]int) {
	flags, _, rest := splitFlags(in.args)
	w := fields(rest)
	if len(w) == 3 && strings.EqualFold(w[1], "AS") {
		st.name = strings.ToLower(w[2])
	} else if len(w) != 1 {
		f.add(in.n, "unreadable", "-", "not FROM [--platform=<value>] <image> [AS <name>]")
		return
	}
	for _, fl := range flags {
		if !strings.HasPrefix(fl, "--platform=") {
			f.add(in.n, "unreadable", "-", "the FROM flag "+fl+", where only --platform is read")
			return
		}
	}
	img := w[0]
	if i, ok := names[strings.ToLower(img)]; ok {
		st.parent = i
		return
	}
	if img == "scratch" {
		return
	}
	if strings.Contains(img, "$") {
		f.add(in.n, "unreadable", img, "a base image assembled from a variable can't be pinned or dated")
		return
	}
	f.image(in, img)
}

// image checks an image a build file pulls: a canonical pin with its comment line in column 1 directly above the
// instruction.
func (f *file) image(in *inst, word string) {
	ref, ok := images.ParseRef(word)
	if !ok || (ref.Tag == "" && ref.Digest == "") {
		f.add(in.n, "image-digest", word, "not <repo>@sha256:<digest>")
		return
	}
	if problem := images.RefProblem(ref); problem != "" {
		f.add(in.n, "image-digest", word, problem)
		return
	}
	c, problem := images.Above(f.lines, in.n-1, 0, images.ReleasedForm)
	if problem == "" {
		problem = images.CommentProblem(ref, c)
	}
	if problem != "" {
		f.add(in.n, "image-comment", ref.Pin(), problem)
		return
	}
	f.occs = append(f.occs, images.NewOccurrence(f.path, in.n, ref, c))
}

// fromRef checks the value of COPY --from or of from= in a RUN --mount option: an earlier stage's name or a stage
// index pins nothing, and anything else is an image.
func (f *file) fromRef(in *inst, st *stage, names map[string]int, x string) {
	if i, ok := names[strings.ToLower(x)]; ok && i < st.index {
		return
	}
	if isDigits(x) {
		return
	}
	if strings.Contains(x, "$") {
		f.add(in.n, "unreadable", x, "a --from assembled from a variable can't be pinned or dated")
		return
	}
	f.image(in, x)
}

// earlier reports whether x names a stage before st, by name or by index.
func earlier(x string, st *stage, names map[string]int) bool {
	if i, ok := names[strings.ToLower(x)]; ok {
		return i < st.index
	}
	if isDigits(x) {
		i, err := strconv.Atoi(x)
		return err == nil && i < st.index
	}
	return false
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// stage reads a stage's images, downloads and package-manager commands, and notes whether it runs apt.
func (f *file) stage(st *stage, names map[string]int) {
	for _, in := range st.insts {
		switch in.cmd {
		case "COPY", "ADD":
			f.copyOrAdd(in, st, names)
		case "RUN":
			f.run(in, st, names)
			st.apt = st.apt || in.apt
		}
	}
}

// copyOrAdd reads a COPY or ADD once into its sources and destination, which every later check uses: the JSON form
// when the arguments start with [, an array of at least two strings, and otherwise the words. It then checks
// COPY --from and the ADD sources.
func (f *file) copyOrAdd(in *inst, st *stage, names map[string]int) {
	var rest string
	in.flags, _, rest = splitFlags(in.args)
	if strings.HasPrefix(rest, "[") {
		if err := json.Unmarshal([]byte(rest), &in.words); err != nil || len(in.words) < 2 {
			in.bad, in.words = true, nil
			f.add(in.n, "unreadable", "-", "a "+in.cmd+" starting with [ that isn't a JSON array of at least two strings")
			return
		}
	} else {
		in.words = fields(rest)
	}
	if in.cmd == "COPY" {
		for _, fl := range in.flags {
			if x, ok := strings.CutPrefix(fl, "--from="); ok {
				f.fromRef(in, st, names, x)
			}
		}
		return
	}
	if len(in.words) < 2 {
		return
	}
	for _, src := range in.words[:len(in.words)-1] {
		switch {
		case strings.ContainsAny(src, "$\"'\\"):
			f.add(in.n, "unreadable", src, "an ADD source with $, a quote or \\, which could name a download once BuildKit expands it")
		case strings.Contains(src, "://") || scpRE.MatchString(src):
			f.add(in.n, "tool-pin", src, "an ADD download: downloads go through containers/pins.yaml")
		}
	}
}

func (f *file) run(in *inst, st *stage, names map[string]int) {
	var rest string
	var raws []string
	in.flags, raws, rest = splitFlags(in.args)
	// A --mount value is read as written (plan 3.7, fix round 19): one holding " fails, since BuildKit decodes it as
	// CSV and a quoted field would hide its key.
	for i, fl := range in.flags {
		if !strings.HasPrefix(fl, "--mount=") {
			continue
		}
		v, ok := strings.CutPrefix(raws[i], "--mount=")
		if !ok || strings.Contains(v, `"`) {
			f.add(in.n, "unreadable", "-", `a --mount option holding ", whose quoted fields pin-check doesn't read`)
			continue
		}
		m, key, ok := parseMount(v)
		if !ok {
			f.add(in.n, "unreadable", "-", "a --mount key that isn't plain letters, which BuildKit reads after stripping quotes and \\ escapes: "+key)
			continue
		}
		in.mounts = append(in.mounts, m)
		for _, x := range m["from"] {
			f.fromRef(in, st, names, x)
		}
	}
	command := rest
	if strings.HasPrefix(rest, "[") {
		var a []string
		if err := json.Unmarshal([]byte(rest), &a); err != nil {
			f.add(in.n, "unreadable", "-", "a JSON-form RUN that isn't an array of strings")
			return
		}
		command = strings.Join(a, " ")
	}
	for _, text := range splitCommands(command) {
		s := parseSimple(text)
		in.cmds = append(in.cmds, s)
		f.simple(in, st, names, s, in.mounts)
	}
}

// simple checks one simple command of a RUN line for package managers.
func (f *file) simple(in *inst, st *stage, names map[string]int, s simple, mounts []mount) {
	for k, w := range s.words {
		if k != s.cmd && isManagerWord(w) {
			f.add(in.n, "unreadable", "-", "a package manager in a word that isn't the command, which pin-check can't read: "+w)
		}
	}
	if !managers[s.name] {
		return
	}
	if s.name == "apt-get" || s.name == "apt" {
		in.apt = true
	}
	for _, w := range s.words {
		if strings.ContainsAny(w, "'\"`$\\*?[{<>") {
			f.add(in.n, "unreadable", "-", "a package manager command with a quote, variable, wildcard or redirection: "+w)
			return
		}
	}
	switch s.name {
	case "apt-get", "apt":
		if f.apt(in, s) {
			in.install = true
		}
	case "dpkg":
		f.dpkg(in, st, names, s, mounts)
	default:
		f.add(in.n, "os-package", "-", s.name+" isn't allowed: OS packages come from Debian through apt-get or apt, at exact versions from a dated snapshot")
	}
}

// aptOptions are the only apt-get and apt options allowed: the others can change the sources, the snapshot or the
// versions.
var aptOptions = map[string]bool{
	"-q": true, "-qq": true, "--quiet": true, "-y": true, "--yes": true, "--assume-yes": true,
	"--no-install-recommends": true, "--no-install-suggests": true, "-d": true, "--download-only": true,
	"--no-download": true, "--error-on=any": true,
}

// apt checks an apt-get or apt command and records its packages. It reports whether it installs, reinstalls or
// downloads packages.
func (f *file) apt(in *inst, s simple) bool {
	sub, install, pkgs := "", false, 0
	for _, w := range s.words[s.cmd+1:] {
		if strings.HasPrefix(w, "-") {
			if !aptOptions[w] {
				f.add(in.n, "os-package", "-", "the "+s.name+" option "+w+", which can change the sources, the snapshot or the versions")
				return install
			}
			continue
		}
		if sub == "" {
			sub = w
			switch w {
			case "update", "clean", "autoclean", "remove", "purge", "autoremove":
			case "install", "reinstall", "download":
				install = true
			default:
				f.add(in.n, "os-package", "-", s.name+" "+w+" isn't allowed: only update, clean, autoclean, remove, purge, autoremove, install, reinstall and download")
				return install
			}
			continue
		}
		if !install {
			continue
		}
		pkgs++
		name, version, ok := strings.Cut(w, "=")
		if !ok || !pkgNameRE.MatchString(name) || !pkgVersionRE.MatchString(version) {
			f.add(in.n, "os-package", w, "not pinned as <name>=<version>")
			continue
		}
		f.occs = append(f.occs, pin.Occurrence{Kind: pin.OSPackage, Pin: w, Path: f.path, Line: in.n})
	}
	if install && pkgs == 0 {
		f.add(in.n, "os-package", "-", s.name+" "+sub+" with no package")
	}
	return install
}

// dpkg checks dpkg -i, --install and --unpack: exactly one file, bound from an earlier stage's /out/<tool>, where
// fetch.sh put a tool of containers/pins.yaml after checking it.
func (f *file) dpkg(in *inst, st *stage, names map[string]int, s simple, mounts []mount) {
	// Short options run together, so a single-dash word holding i (-Ri, -iG) is an install too (owner-decisions-1
	// item 10a).
	action := ""
	var files []string
	for _, w := range s.words[s.cmd+1:] {
		switch {
		case w == "--install" || w == "--unpack" || (!strings.HasPrefix(w, "--") && strings.HasPrefix(w, "-") && strings.Contains(w, "i")):
			if action == "" {
				action = w
			}
		case !strings.HasPrefix(w, "-"):
			files = append(files, w)
		}
	}
	if action == "" {
		return
	}
	if len(files) != 1 {
		f.add(in.n, "os-package", "-", "dpkg "+action+" needs exactly one file argument")
		return
	}
	// In any stage, the file must be absolute and every mount target must resolve; both are resolved before they
	// are compared (owner-decisions-1 items 13 and 14).
	if !strings.HasPrefix(files[0], "/") {
		f.add(in.n, "unreadable", "-", "dpkg "+action+" of a relative file, which pin-check doesn't resolve: "+files[0])
		return
	}
	file := path.Clean(files[0])
	targets := make([][]string, len(mounts))
	for i, m := range mounts {
		for _, key := range targetKeys {
			for _, raw := range m[key] {
				d, ok := resolveDest(in.wd, raw)
				if !ok {
					f.add(in.n, "unreadable", "-", "a --mount target pin-check can't resolve, on a RUN that installs with dpkg: "+raw)
					return
				}
				targets[i] = append(targets[i], d)
			}
		}
	}
	// Every mount at the file must be the bound form, and there must be one (owner-decisions-1 item 12): which of
	// two such mounts BuildKit applies isn't established.
	is := func(want string) func(string) bool { return func(v string) bool { return v == want } }
	tool := func(v string) bool { t, ok := strings.CutPrefix(v, "/out/"); return ok && f.tools[t] }
	stage := func(x string) bool { return earlier(x, st, names) }
	form := "type=bind,from=<an earlier stage>,source=/out/<a tool of containers/pins.yaml>,target=" + file
	bound := 0
	for i, m := range mounts {
		at := false
		for _, t := range targets[i] {
			at = at || t == file
		}
		if !at {
			continue
		}
		// Every value of a key and its aliases must agree, whichever one BuildKit takes.
		sources := append(append([]string(nil), m["source"]...), m["src"]...)
		if !all(m["type"], is("bind")) || len(m["target"]) == 0 || !all(targets[i], is(file)) || !all(sources, tool) || !all(m["from"], stage) {
			f.add(in.n, "os-package", "-", "dpkg "+action+" "+files[0]+" has a --mount at "+file+" that isn't "+form)
			return
		}
		bound++
	}
	if bound == 0 {
		f.add(in.n, "os-package", "-", "dpkg "+action+" "+files[0]+" needs --mount="+form+" on the same RUN")
	}
}

// aptChain checks a bound chain, a stage with an apt-get or apt command and the stages it is built FROM, as one
// stage: the earlier COPY of exactly one dated snapshot settings file, to a name apt reads, before its first
// install, and nothing else that changes apt's configuration.
func (f *file) aptChain(insts []*inst) {
	// The settings COPY: the chain's first COPY of one file to /etc/apt/apt.conf.d/<file>, with no flag other than
	// --chown and --chmod.
	settings, dest, problem := -1, "", ""
	for k, in := range insts {
		if in.cmd != "COPY" {
			continue
		}
		if d, ok := settingsDest(in, in.wd); ok {
			settings, dest = k, d
			break
		}
	}
	dated := false
	if settings >= 0 {
		in := insts[settings]
		name := path.Base(dest)
		if !aptReads(name) {
			f.add(in.n, "os-package", "-", "apt ignores this file name, so the settings COPY dates nothing: "+name)
		} else if rel, why := f.resolve(in.words[0]); why != "" {
			problem = fmt.Sprintf("the settings COPY at line %d names %s, which %s", in.n, in.words[0], why)
		} else {
			f.readSettings(rel)
			dated = true
		}
	}
	for k, in := range insts {
		if !in.install {
			continue
		}
		switch {
		case problem != "" && settings < k:
			f.add(in.n, "os-package", "-", problem)
		case !dated || settings > k:
			f.add(in.n, "os-package", "-", "no earlier COPY of an APT snapshot settings file apt reads to /etc/apt/apt.conf.d/, in this stage or the stages it is built from, so nothing dates the packages")
		}
		break
	}

	// Everything else that could change apt's configuration. A line reports at most one of these (fix round 18):
	// unreadable if one of its values can't be resolved, else the first rule of plan 3.7 that matches.
	removed := false
	for k, in := range insts {
		rule, detail := "", ""
		switch in.cmd {
		case "WORKDIR":
			if strings.ContainsAny(in.args, "'\"\\$") {
				rule, detail = "unreadable", "a WORKDIR pin-check can't resolve, in a stage the apt rules bind"
			}
		case "ENV", "ARG":
			if strings.Contains(in.args, "APT_CONFIG") {
				rule, detail = "os-package", aptConfig
			}
		case "COPY", "ADD":
			if k != settings && !in.bad {
				rule, detail = aptDest(in, in.wd)
			}
		case "RUN":
			rule, detail = aptRun(in, in.wd, dest, &removed)
		}
		if rule != "" {
			f.add(in.n, rule, "-", detail)
		}
	}
}

const aptConfig = "APT_CONFIG replaces apt's configuration, so the snapshot no longer dates the packages"

// aptRun checks a RUN in a bound chain and notes the removal of the settings file at dest. In plan 3.7's order: a
// mount target that can't be resolved; a word, flags included, naming /etc/apt outside the two allowed rm -f
// commands; a mount at /, /etc, /etc/apt or under it; a WORKDIR at or under /etc/apt; APT_CONFIG; apt after the
// settings file is removed.
func aptRun(in *inst, workdir, dest string, removed *bool) (string, string) {
	words := append([]string(nil), in.flags...)
	after := ""
	for _, s := range in.cmds {
		if rm := removal(s); rm != "" && (rm == dockerClean || rm == dest) {
			*removed = *removed || rm == dest
			continue
		}
		for _, w := range s.words {
			words = append(words, unquote(w))
		}
		if *removed && after == "" && (s.name == "apt-get" || s.name == "apt") {
			after = s.name
		}
	}
	hidden := ""
	for _, m := range in.mounts {
		for _, key := range targetKeys {
			for _, raw := range m[key] {
				d, ok := resolveDest(workdir, raw)
				if !ok {
					return "unreadable", "a --mount target pin-check can't resolve, in a stage the apt rules bind: " + raw
				}
				if hidden == "" && hidesApt(d) {
					hidden = d
				}
			}
		}
	}
	for _, w := range words {
		if strings.Contains(w, "/etc/apt") {
			return "os-package", "a RUN word with /etc/apt, which changes apt's configuration, so the snapshot no longer dates the packages: " + w
		}
	}
	switch {
	case hidden != "":
		return "os-package", "a RUN --mount at " + hidden + ", which changes apt's configuration for this RUN, so the snapshot no longer dates the packages"
	case underApt(workdir) && !onlyRemovals(in, dest):
		return "os-package", "a RUN in WORKDIR " + workdir + ", where a relative path changes apt's configuration, so the snapshot no longer dates the packages"
	}
	for _, w := range words {
		if strings.Contains(w, "APT_CONFIG") {
			return "os-package", aptConfig
		}
	}
	if after != "" {
		return "os-package", after + " after the settings file is removed reads the live archive, which nothing dates"
	}
	return "", ""
}

// dockerClean is Debian's hook that deletes downloaded archives, which the images remove (dev-images 3.3).
const dockerClean = "/etc/apt/apt.conf.d/docker-clean"

// underApt reports whether a cleaned absolute path is /etc/apt or under it.
func underApt(d string) bool {
	return d == "/etc/apt" || strings.HasPrefix(d, "/etc/apt/")
}

// hidesApt reports whether writing or mounting at a cleaned absolute path changes /etc/apt: /, /etc, /etc/apt or
// under it.
func hidesApt(d string) bool {
	return d == "/" || d == "/etc" || underApt(d)
}

// onlyRemovals reports whether every simple command of a RUN is one of the two allowed rm -f commands: Debian's hook
// or the settings file at dest.
func onlyRemovals(in *inst, dest string) bool {
	for _, s := range in.cmds {
		if len(s.words) == 0 {
			continue
		}
		if rm := removal(s); rm == "" || (rm != dockerClean && rm != dest) {
			return false
		}
	}
	return true
}

// removal returns the file of a simple command rm -f <file>, or "".
func removal(s simple) string {
	if len(s.words) == 3 && unquote(s.words[0]) == "rm" && unquote(s.words[1]) == "-f" {
		return unquote(s.words[2])
	}
	return ""
}

// aptDest checks a COPY or ADD, other than the settings COPY: its destination must resolve, and mustn't be /, /etc,
// /etc/apt or under it.
func aptDest(in *inst, workdir string) (string, string) {
	if len(in.words) < 2 {
		return "unreadable", "not " + in.cmd + " <src>... <dest>"
	}
	raw := in.words[len(in.words)-1]
	d, ok := resolveDest(workdir, raw)
	switch {
	case !ok:
		return "unreadable", "a destination pin-check can't resolve, in a stage the apt rules bind: " + raw
	case strings.HasPrefix(d+"/", "/etc/apt/apt.conf.d/"):
		return "os-package", in.cmd + " to /etc/apt/apt.conf.d/ besides the settings COPY: exactly one settings file dates the stage"
	case hidesApt(d):
		return "os-package", in.cmd + " to " + d + " changes apt's configuration, so the snapshot no longer dates the packages"
	}
	return "", ""
}

// settingsDest returns the destination of a settings COPY: one source copied to /etc/apt/apt.conf.d/<file>, with
// no flag but --chown and --chmod.
func settingsDest(in *inst, workdir string) (string, bool) {
	if in.bad || len(in.words) != 2 {
		return "", false
	}
	for _, fl := range in.flags {
		if !strings.HasPrefix(fl, "--chown=") && !strings.HasPrefix(fl, "--chmod=") {
			return "", false
		}
	}
	raw := in.words[1]
	d, ok := resolveDest(workdir, raw)
	if !ok || strings.HasSuffix(raw, "/") || !strings.HasPrefix(d, "/etc/apt/apt.conf.d/") || strings.Count(d, "/") != 4 {
		return "", false
	}
	return d, true
}
