// Package terraform reads Terraform modules and their lock files (plan 3.10): one exact required_version equal to
// containers/pins.yaml's terraform, exact provider versions with their source, an entry for every provider a module
// uses, local module sources only, and for each root module a .terraform.lock.hcl that locks every provider its tree
// of local modules requires at that version, with hashes for three platforms. It dates Terraform from HashiCorp's
// release record and every lock block's provider from the registry.
package terraform

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/andreibadescu/polycloud/tools/pin-check/internal/hcl"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/meta"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/pin"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/report"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/scan"
)

const (
	// lockName is the dependency lock file's name.
	lockName = ".terraform.lock.hcl"
	// defaultHost is the registry of a provider source without a host.
	defaultHost = "registry.terraform.io"
	builtin     = "terraform.io/builtin/terraform"
)

const semver = `(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)(?:-[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?`

var (
	// exactRE is an exact version constraint, "X.Y.Z" or "= X.Y.Z", with an optional pre-release.
	exactRE   = regexp.MustCompile(`^(?:= *)?(` + semver + `)$`)
	versionRE = regexp.MustCompile(`^` + semver + `$`)
	sourceRE  = regexp.MustCompile(`^(?:([a-z0-9-]+(?:\.[a-z0-9-]+)+)/)?([a-z0-9-]+/[a-z0-9-]+)$`)
	addressRE = regexp.MustCompile(`^[a-z0-9-]+(?:\.[a-z0-9-]+)+/[a-z0-9-]+/[a-z0-9-]+$`)
	h1RE      = regexp.MustCompile(`^h1:[A-Za-z0-9+/]{43}=$`)
	zhRE      = regexp.MustCompile(`^zh:[0-9a-f]{64}$`)
)

const exactForm = `an exact version, "X.Y.Z" or "= X.Y.Z"`

// at is an item found in a file.
type at struct {
	path string
	item hcl.Item
}

// module is a directory holding a *.tf file, with what its files declare.
type module struct {
	dir   string
	first string // its first *.tf file
	// incomplete is set when one of its files, or a block that could declare a pin, can't be read.
	incomplete bool
	versions   []at            // required_version attributes
	entries    []at            // required_providers entries
	names      map[string]bool // the entries' local names
	modules    []at            // module blocks
	uses       []use           // the providers its provider, resource, data, ephemeral and action blocks use

	reqs  []required // the entries that pass
	calls []call     // the local module calls that pass
}

// use is a block that uses a provider, by its local name.
type use struct {
	path string
	line int
	name string
}

// call is a module block calling a local module, by its directory.
type call struct {
	path, source, target string
	line                 int
}

// required is a provider a module requires, at its required_providers entry.
type required struct {
	address, version string
	path             string
	line             int
}

// lockBlock is a lock file's provider block.
type lockBlock struct {
	path        string
	address     string
	version     string
	versionLine int
	failed      bool // a check of the block failed already
}

// lockFile is a parsed .terraform.lock.hcl; ok is false when it can't be read.
type lockFile struct {
	ok     bool
	blocks map[string]*lockBlock
	order  []*lockBlock
}

type reader struct {
	root  string
	finds []report.Finding
	occs  []pin.Occurrence
}

func (r *reader) add(path string, line int, rule, p, detail string) {
	r.finds = append(r.finds, report.Finding{Path: path, Line: line, Rule: rule, Pin: p, Detail: detail})
}

// Read reads every *.tf, *.tf.json and .terraform.lock.hcl file the walk found. root resolves module sources, and
// tfVersion is containers/pins.yaml's terraform version, if haveTF. It returns the pins, the violations and the
// number of modules.
func Read(files []scan.File, root, tfVersion string, haveTF bool) ([]pin.Occurrence, []report.Finding, int) {
	r := &reader{root: root}
	files = append([]scan.File(nil), files...)
	sort.Slice(files, func(i, j int) bool { return files[i].Rel < files[j].Rel })

	mods := map[string]*module{}
	var order []*module
	for _, f := range files {
		if dir := path.Dir(f.Rel); f.Is(scan.TerraformFile) && mods[dir] == nil {
			mods[dir] = &module{dir: dir, first: f.Rel, names: map[string]bool{}}
			order = append(order, mods[dir])
		}
	}
	locks := map[string]*lockFile{}
	var lockOrder []*lockFile
	for _, f := range files {
		dir, base := path.Dir(f.Rel), path.Base(f.Rel)
		m := mods[dir]
		switch {
		case f.Is(scan.TerraformJSON):
			r.add(f.Rel, 1, "unreadable", "-", "a .tf.json file: pin-check doesn't read Terraform's JSON syntax")
			if m != nil {
				m.incomplete = true
			}
		case f.Is(scan.TerraformFile) && (base == "override.tf" || strings.HasSuffix(base, "_override.tf")):
			r.add(f.Rel, 1, "unreadable", "-", "an override file: pin-check doesn't read Terraform's override merging")
			m.incomplete = true
		case f.Is(scan.TerraformFile):
			r.readTF(f, m)
		case f.Is(scan.TerraformLock):
			lf := r.readLock(f)
			locks[dir] = lf
			lockOrder = append(lockOrder, lf)
		}
	}

	for _, m := range order {
		r.versions(m, tfVersion, haveTF)
		m.reqs = r.providers(m)
		r.implicit(m)
		r.moduleSources(m, mods)
	}
	r.roots(order, mods, locks)
	// Every lock block that passed is a provider pin, dated, whichever module requires it.
	for _, lf := range lockOrder {
		for _, b := range lf.order {
			if !b.failed {
				r.occs = append(r.occs, providerOccurrence(b))
			}
		}
	}
	return r.occs, r.finds, len(order)
}

// parse parses an HCL file, reporting it unreadable if it can't.
func (r *reader) parse(f scan.File) *hcl.Body {
	body, err := hcl.Parse(f.Data)
	if err != nil {
		r.add(f.Rel, err.Line, "unreadable", "-", "an HCL line pin-check can't read: "+err.Why)
		return nil
	}
	return body
}

// readTF collects what a *.tf file declares: the terraform blocks' required_version and required_providers
// entries, the module blocks, and the providers its blocks use. Everything else passes unread.
func (r *reader) readTF(f scan.File, m *module) {
	body := r.parse(f)
	if body == nil {
		m.incomplete = true
		return
	}
	for _, it := range body.Items {
		switch {
		case it.Block && it.Name == "module":
			m.modules = append(m.modules, at{f.Rel, it})
		case it.Block && it.Name == "provider":
			if len(it.Labels) != 1 {
				r.add(f.Rel, it.Line, "unreadable", "-", "a provider block without its one name label")
				continue
			}
			m.uses = append(m.uses, use{f.Rel, it.Line, it.Labels[0]})
		case it.Block && (it.Name == "resource" || it.Name == "data" || it.Name == "ephemeral" || it.Name == "action"):
			r.use(f.Rel, it, m)
		case it.Block && it.Name == "check":
			for _, x := range it.Body.Items {
				if x.Block && x.Name == "data" {
					r.use(f.Rel, x, m)
				}
			}
		case it.Block && it.Name == "terraform":
			if len(it.Labels) > 0 {
				r.add(f.Rel, it.Line, "unreadable", "-", "a terraform block with a label")
				m.incomplete = true
				continue
			}
			for _, x := range it.Body.Items {
				switch {
				case !x.Block && x.Name == "required_version":
					m.versions = append(m.versions, at{f.Rel, x})
				case x.Block && x.Name == "required_providers":
					r.readProviders(f.Rel, x, m)
				}
			}
		}
	}
}

func (r *reader) readProviders(file string, block hcl.Item, m *module) {
	if len(block.Labels) > 0 {
		r.add(file, block.Line, "unreadable", "-", "a required_providers block with a label")
		m.incomplete = true
		return
	}
	for _, e := range block.Body.Items {
		if e.Block {
			r.add(file, e.Line, "unreadable", "-", "a block inside required_providers, where entries are <name> = { ... }")
			m.incomplete = true
			continue
		}
		m.entries = append(m.entries, at{file, e})
		m.names[e.Name] = true
	}
}

// use records the provider a resource, data, ephemeral or action block uses: the first name of its provider
// argument (<name> or <name>.<alias>), or else its type label up to the first _, as Terraform takes it.
func (r *reader) use(file string, block hcl.Item, m *module) {
	if len(block.Labels) != 2 {
		r.add(file, block.Line, "unreadable", "-", "a "+block.Name+" block without its type and name labels")
		return
	}
	var args []hcl.Item
	for _, x := range block.Body.Items {
		if !x.Block && x.Name == "provider" {
			args = append(args, x)
		}
	}
	name, _, _ := strings.Cut(block.Labels[0], "_")
	switch {
	case len(args) > 1:
		r.add(file, args[1].Line, "unreadable", "-", "provider given twice in a "+block.Name+" block")
		return
	case len(args) == 1:
		t := args[0].Expr.Toks
		ident := func(i int) bool { return t[i].Kind == hcl.Ident }
		dot := func(i int) bool { return t[i].Kind == hcl.Punct && t[i].Text == "." }
		if !(len(t) == 1 && ident(0)) && !(len(t) == 3 && ident(0) && dot(1) && ident(2)) {
			r.add(file, args[0].Line, "unreadable", "-", "a provider argument that isn't <name> or <name>.<alias>")
			return
		}
		name = t[0].Text
	}
	m.uses = append(m.uses, use{file, block.Line, name})
}

// implicit checks that every provider the module uses has a required_providers entry in it: without one, Terraform
// would take hashicorp/<name> at its newest version. terraform is built in.
func (r *reader) implicit(m *module) {
	if m.incomplete {
		return
	}
	for _, u := range m.uses {
		if u.name != "terraform" && !m.names[u.name] {
			r.add(u.path, u.line, "tf-provider", u.name, "the module uses the provider "+u.name+" with no required_providers entry for it, so Terraform would take hashicorp/"+u.name+" at its newest version")
		}
	}
}

// exact returns the version of an exact constraint, "X.Y.Z" or "= X.Y.Z".
func exact(s string) (string, bool) {
	m := exactRE.FindStringSubmatch(s)
	if m == nil {
		return "", false
	}
	return m[1], true
}

// versions checks the module's required_version: exactly one, exact, and equal to pins.yaml's terraform.
func (r *reader) versions(m *module, tfVersion string, haveTF bool) {
	if len(m.versions) == 0 && !m.incomplete {
		r.add(m.first, 1, "tf-version", "-", "the module "+m.dir+" has no required_version in a terraform block")
	}
	for i, v := range m.versions {
		raw, ok := v.item.Expr.Literal()
		if !ok {
			r.add(v.path, v.item.Line, "unreadable", "-", "required_version isn't one quoted string with no template")
			continue
		}
		first := m.versions[0]
		ver, isExact := exact(raw)
		switch {
		case i > 0:
			r.add(v.path, v.item.Line, "tf-version", "terraform@"+raw, fmt.Sprintf("a second required_version in the module, after %s:%d", first.path, first.item.Line))
		case !isExact:
			r.add(v.path, v.item.Line, "tf-version", "terraform@"+raw, "not "+exactForm)
		case !haveTF:
			r.add(v.path, v.item.Line, "tf-version", "terraform@"+ver, "containers/pins.yaml has no terraform entry to compare it with")
		case ver != tfVersion:
			r.add(v.path, v.item.Line, "tf-version", "terraform@"+ver, "differs from containers/pins.yaml's terraform "+tfVersion+", which the infra image and the deploy container run")
		default:
			r.occs = append(r.occs, terraformOccurrence(v.path, v.item.Line, ver))
		}
	}
}

// providers checks the module's required_providers entries and returns the ones that pass.
func (r *reader) providers(m *module) []required {
	var out []required
	for _, e := range m.entries {
		name, line := e.item.Name, e.item.Line
		if _, ok := e.item.Expr.Literal(); ok {
			r.add(e.path, line, "tf-provider", name, `the legacy string form: write `+name+` = { source = "<namespace>/<type>", version = "X.Y.Z" }`)
			continue
		}
		items, ok := e.item.Expr.Object()
		if !ok {
			r.add(e.path, line, "unreadable", "-", "the required_providers entry "+name+" isn't an object of quoted strings")
			continue
		}
		values := map[string]hcl.ObjectItem{}
		problem := false
		for _, it := range items {
			bad := func(rule, p, detail string) {
				if !problem {
					r.add(e.path, it.Line, rule, p, detail)
				}
				problem = true
			}
			_, isLiteral := it.Value.Literal()
			_, seen := values[it.Key]
			switch {
			case it.Key != "configuration_aliases" && !isLiteral:
				bad("unreadable", "-", "the value of "+it.Key+" in the entry "+name+" isn't one quoted string with no template")
			case seen:
				bad("unreadable", "-", it.Key+" given twice in the entry "+name)
			case it.Key != "source" && it.Key != "version" && it.Key != "configuration_aliases":
				bad("tf-provider", name, "the key "+it.Key+": an entry holds only source, version and configuration_aliases")
			}
			values[it.Key] = it
		}
		if problem {
			continue
		}
		src, ok := values["source"]
		if !ok {
			r.add(e.path, line, "tf-provider", name, "the entry has no source")
			continue
		}
		s, _ := src.Value.Literal()
		sm := sourceRE.FindStringSubmatch(s)
		if sm == nil {
			r.add(e.path, src.Line, "tf-provider", name, "source "+s+" isn't [<host>/]<namespace>/<type> in lowercase")
			continue
		}
		host := sm[1]
		if host == "" {
			host = defaultHost
		}
		address := host + "/" + sm[2]
		if address == builtin {
			continue
		}
		ver, ok := values["version"]
		if !ok {
			r.add(e.path, line, "tf-provider", address, "the entry has no version")
			continue
		}
		raw, _ := ver.Value.Literal()
		v, isExact := exact(raw)
		if !isExact {
			r.add(e.path, ver.Line, "tf-provider", address+"@"+raw, "not "+exactForm)
			continue
		}
		out = append(out, required{address: address, version: v, path: e.path, line: line})
	}
	return out
}

// moduleSources checks every module block's source: a local path inside the root with no testdata component and
// no symlink on the way. A call to a module pin-check reads is an edge of the module graph.
func (r *reader) moduleSources(m *module, mods map[string]*module) {
	for _, mb := range m.modules {
		var src []hcl.Item
		for _, x := range mb.item.Body.Items {
			if !x.Block && x.Name == "source" {
				src = append(src, x)
			}
		}
		if len(src) == 0 {
			r.add(mb.path, mb.item.Line, "tf-module", "-", "a module block without source")
			continue
		}
		if len(src) > 1 {
			r.add(mb.path, src[1].Line, "unreadable", "-", "source given twice in a module block")
			continue
		}
		s, ok := src[0].Expr.Literal()
		if !ok {
			r.add(mb.path, src[0].Line, "unreadable", "-", "a module source that isn't one quoted string with no template")
			continue
		}
		target, why := r.source(s, m.dir)
		if why != "" {
			r.add(mb.path, src[0].Line, "tf-module", s, why)
			continue
		}
		if mods[target] != nil {
			m.calls = append(m.calls, call{path: mb.path, source: s, target: target, line: src[0].Line})
		}
	}
}

// source resolves a module source from the module's directory, joined lexically and cleaned, and returns the target
// directory or why it doesn't qualify.
func (r *reader) source(s, dir string) (string, string) {
	if !strings.HasPrefix(s, "./") && !strings.HasPrefix(s, "../") {
		return "", "a remote module source: only local paths (./, ../) are read, and remote modules are a later increment's"
	}
	rel := s
	if dir != "." {
		rel = dir + "/" + s
	}
	clean, why := scan.Inside(rel)
	if why != "" {
		return "", "the module source " + why
	}
	if scan.Symlinked(r.root, clean) {
		return "", "the module source passes through a symlink, which pin-check never follows"
	}
	return clean, ""
}

// reach returns the modules reachable from dir through local module calls, dir included.
func reach(dir string, mods map[string]*module) map[string]bool {
	seen := map[string]bool{dir: true}
	stack := []string{dir}
	for len(stack) > 0 {
		m := mods[stack[len(stack)-1]]
		stack = stack[:len(stack)-1]
		for _, c := range m.calls {
			if !seen[c.target] {
				seen[c.target] = true
				stack = append(stack, c.target)
			}
		}
	}
	return seen
}

// roots checks the module graph. A call that leads back to its own module is part of a cycle, which Terraform
// refuses. A module is a root if no module calls it or if it holds a lock file, and every provider an entry in its
// tree requires needs a block at that version in the root's lock, checked once per root.
func (r *reader) roots(order []*module, mods map[string]*module, locks map[string]*lockFile) {
	called := map[string]bool{}
	for _, m := range order {
		for _, c := range m.calls {
			called[c.target] = true
			if reach(c.target, mods)[m.dir] {
				r.add(c.path, c.line, "tf-module", c.source, "a cycle of module calls: "+c.target+" leads back to "+m.dir+", which Terraform refuses")
			}
		}
	}
	for _, root := range order {
		lf := locks[root.dir]
		if called[root.dir] && lf == nil {
			continue
		}
		tree := reach(root.dir, mods)
		lockPath := path.Join(root.dir, lockName)
		for _, m := range order {
			if !tree[m.dir] {
				continue
			}
			for _, q := range m.reqs {
				var b *lockBlock
				if lf != nil {
					b = lf.blocks[q.address]
				}
				detail := ""
				switch {
				case lf == nil:
					detail = "the root module's lock " + lockPath + " doesn't exist"
				case !lf.ok || (b != nil && b.failed):
					// reported already
				case b == nil:
					detail = "the root module's lock " + lockPath + " has no provider block for " + q.address
				case b.version != q.version:
					detail = "the root module's lock " + lockPath + " locks " + q.address + " at " + b.version
				}
				if detail != "" {
					r.finds = append(r.finds, report.Finding{Path: q.path, Line: q.line, Rule: "tf-lock",
						Pin: q.address + "@" + q.version, Detail: detail, Scope: root.dir})
				}
			}
		}
	}
}

// readLock reads a lock file's provider blocks, each checked on its own: a provider address, an exact version, its
// constraints if any at that version, and hashes, at least three h1: and one zh:, each well formed.
func (r *reader) readLock(f scan.File) *lockFile {
	lf := &lockFile{blocks: map[string]*lockBlock{}}
	body := r.parse(f)
	if body == nil {
		return lf
	}
	lf.ok = true
	for _, it := range body.Items {
		if !it.Block || it.Name != "provider" || len(it.Labels) != 1 {
			r.add(f.Rel, it.Line, "unreadable", "-", `a lock file item other than provider "<host>/<namespace>/<type>" { ... }`)
			continue
		}
		address := it.Labels[0]
		if !addressRE.MatchString(address) {
			r.add(f.Rel, it.Line, "tf-lock", address, "not a provider address <host>/<namespace>/<type>")
			continue
		}
		if lf.blocks[address] != nil {
			r.add(f.Rel, it.Line, "tf-lock", address, "a second provider block for "+address)
			continue
		}
		b := &lockBlock{path: f.Rel, address: address}
		lf.blocks[address] = b
		lf.order = append(lf.order, b)
		if line, rule, p, detail := lockProblem(it, b); detail != "" {
			r.add(f.Rel, line, rule, p, detail)
			b.failed = true
		}
	}
	return lf
}

// lockProblem returns the first problem of a lock block, at its line, with its rule and pin; detail "" if none.
// It sets the block's version once that is read.
func lockProblem(block hcl.Item, b *lockBlock) (int, string, string, string) {
	attrs := map[string]hcl.Item{}
	for _, x := range block.Body.Items {
		if x.Block || (x.Name != "version" && x.Name != "constraints" && x.Name != "hashes") {
			continue
		}
		if _, seen := attrs[x.Name]; seen {
			return x.Line, "unreadable", "-", x.Name + " given twice in a lock block"
		}
		attrs[x.Name] = x
	}
	ver, ok := attrs["version"]
	if !ok {
		return block.Line, "tf-lock", b.address, "the lock block has no version"
	}
	v, ok := ver.Expr.Literal()
	if !ok {
		return ver.Line, "unreadable", "-", "a lock version that isn't one quoted string with no template"
	}
	if !versionRE.MatchString(v) {
		return ver.Line, "tf-lock", b.address + "@" + v, "the lock version isn't X.Y.Z"
	}
	b.version, b.versionLine = v, ver.Line
	p := b.address + "@" + v
	if c, ok := attrs["constraints"]; ok {
		s, ok := c.Expr.Literal()
		if !ok {
			return c.Line, "unreadable", "-", "lock constraints that aren't one quoted string with no template"
		}
		if cv, isExact := exact(s); !isExact || cv != v {
			return c.Line, "tf-lock", p, "constraints " + s + " aren't the exact version " + v
		}
	}
	h, ok := attrs["hashes"]
	if !ok {
		return block.Line, "tf-lock", p, "the lock block has no hashes"
	}
	hashes, ok := h.Expr.List()
	if !ok {
		return h.Line, "unreadable", "-", "lock hashes that aren't a list of quoted strings with no template"
	}
	h1, zh := map[string]bool{}, map[string]bool{}
	for _, x := range hashes {
		switch {
		case h1RE.MatchString(x):
			h1[x] = true
		case zhRE.MatchString(x):
			zh[x] = true
		default:
			return h.Line, "tf-lock", p, "the hash " + x + " is neither h1: and 44 base64 characters nor zh: and 64 hex"
		}
	}
	if len(h1) < 3 || len(zh) < 1 {
		return h.Line, "tf-lock", p, fmt.Sprintf("%d h1: and %d zh: hashes, where the lock needs at least three h1: (darwin_arm64, linux_arm64, linux_amd64) and one zh:", len(h1), len(zh))
	}
	return 0, "", "", ""
}

// terraformOccurrence returns a required_version's pin, dated by HashiCorp's release record.
func terraformOccurrence(file string, line int, version string) pin.Occurrence {
	return pin.Occurrence{
		Kind: pin.Terraform, Pin: "terraform@" + version, Path: file, Line: line, Dated: true,
		Facts: func(src meta.Source) pin.Result {
			t, err := src.Terraform(version)
			if err != nil {
				return pin.Result{Rule: "metadata", Detail: err.Error()}
			}
			return pin.Result{Date: t.Released}
		},
	}
}

// providerOccurrence returns a lock block's pin at its version line, dated by the registry.
func providerOccurrence(b *lockBlock) pin.Occurrence {
	p := b.address + "@" + b.version
	return pin.Occurrence{
		Kind: pin.Provider, Pin: p, Path: b.path, Line: b.versionLine, Dated: true,
		Facts: func(src meta.Source) pin.Result {
			rel, err := src.Provider(p)
			if err != nil {
				return pin.Result{Rule: "metadata", Detail: err.Error()}
			}
			return pin.Result{Date: rel.Released}
		},
	}
}
