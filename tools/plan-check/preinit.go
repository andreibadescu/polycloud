package plancheck

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// The pre-init check (3.16): run before every terraform init and plan, it keeps every provider off plan-check's list
// out of the committed lock files, so init -lockfile=readonly can't install it, and refuses provisioner blocks, module
// sources that aren't local paths under infra/, keys repeated in a JSON object and symbolic links in the
// configuration's source. It is lexical: it catches mistakes, not tricks.

// maxSourceBytes is the largest lock or configuration file plan-check reads (3.3, C9), a variable so tests can lower
// it.
var maxSourceBytes int64 = 1 << 20

// infraDir is the directory the pre-init check walks, relative to -repo.
const infraDir = "infra"

// lockFileName is Terraform's dependency lock file, checked at any depth.
const lockFileName = ".terraform.lock.hcl"

// dataDirName is Terraform's data directory: downloaded providers and modules, gitignored, never walked.
const dataDirName = ".terraform"

// errPathCharacter is the exit-2 error for a path segment outside pathSegment; it never names the path (3.10).
var errPathCharacter = &inputError{infraDir + ": a path holds a character outside A-Z, a-z, 0-9, '.', '_' and '-'"}

// pathSegment is the form of every path segment under infra/.
var pathSegment = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// The lock file forms Terraform writes [TF10]: a blank or comment line anywhere; outside a block, its first line;
// inside it, in this order, version, optionally constraints (Terraform aligns the = signs), the hashes list, and the
// closing brace.
var (
	lockBlockOpen   = regexp.MustCompile(`^provider "(registry\.terraform\.io/[a-z0-9-]+/[a-z0-9-]+)" \{$`)
	lockVersion     = regexp.MustCompile(`^  version += "[0-9A-Za-z.+-]+"$`)
	lockConstraints = regexp.MustCompile(`^  constraints += "[0-9A-Za-z.,~<>=! +-]*"$`)
	lockHash        = regexp.MustCompile(`^    "(h1:[A-Za-z0-9+/]+=*|zh:[0-9a-f]{64})",$`)
)

const (
	lockHashesOpen  = "  hashes = ["
	lockHashesClose = "  ]"
	lockBlockClose  = "}"
)

// Where a lock file line is in its block: what the next non-blank, non-comment line may be.
const (
	lockOutside     = iota // a block's first line
	lockWantVersion        // version
	lockWantHashes         // constraints or the hashes list
	lockWantList           // the hashes list, after constraints
	lockInList             // a hash or the list's end
	lockWantClose          // the block's closing brace
)

// The configuration file forms the pre-init check reads.
var (
	// provisionerLine is a .tf line whose first word is provisioner, in a resource or a removed block alike.
	provisionerLine = regexp.MustCompile(`^[ \t]*provisioner([ \t"{]|$)`)
	// moduleLine is a .tf line whose first word is module, whatever its indentation: HCL ignores indentation, so
	// Terraform loads an indented block too. module.naming in a depends_on list doesn't match.
	moduleLine = regexp.MustCompile(`^[ \t]*module([ \t"{]|$)`)
	// moduleBlockOpen is a module block's first line, top-level, as terraform fmt writes it.
	moduleBlockOpen = regexp.MustCompile(`^module "[A-Za-z_][A-Za-z0-9_-]*" \{$`)
	// moduleSourceLine is the line that sets a module block's source.
	moduleSourceLine = regexp.MustCompile(`^  source +=`)
	// moduleSourceLocal is a source line whose value is a ./ or ../ path, with no quote, backslash, template or
	// directive in it.
	moduleSourceLocal = regexp.MustCompile(`^  source += "((\./|\.\./)[^"\\$%]*)"$`)
	// localSource is the same test for a .tf.json source's value.
	localSource = regexp.MustCompile(`^(\./|\.\./)[^"\\$%]*$`)
)

// The pre-init check's rules and reasons (3.16). module-source shares its ID with check mode's (3.8.1).
const (
	ruleSymlink          = "symlink"
	ruleLockProvider     = "lock-provider"
	ruleProvisionerBlock = "provisioner-block"
	ruleDuplicateKey     = "duplicate-key"
)

var (
	reasonSymlink          = reason{ruleSymlink, "is a symbolic link"}
	reasonLockProvider     = reason{ruleLockProvider, "locks a provider outside plan-check's list"}
	reasonProvisionerBlock = reason{ruleProvisionerBlock, "holds a provisioner block"}
	reasonSourceNotLocal   = reason{ruleModuleSource, "holds a module source that is not a local path under infra/"}
	reasonModuleLayout     = reason{ruleModuleSource, "holds a module block in a layout plan-check doesn't read"}
	reasonDuplicateKey     = reason{ruleDuplicateKey, "holds a key repeated in one JSON object"}
)

// preinit is one run of the pre-init check: its findings, by path relative to -repo, and the files it read.
type preinit struct {
	repo          string
	findings      *findings
	locks, config int
}

// runPreinit is -preinit (3.16): it walks <repo>/infra and writes the findings or the success line.
func runPreinit(repo string, out *bytes.Buffer) (int, error) {
	p := &preinit{repo: repo, findings: newFindings()}
	if err := filepath.WalkDir(filepath.Join(repo, infraDir), p.visit); err != nil {
		return 2, err
	}
	if len(p.findings.lines) == 0 {
		fmt.Fprintf(out, "plan-check: preinit: ok, %d lock files and %d configuration files checked\n", p.locks, p.config)
		return 0, nil
	}
	lines := make([]string, 0, len(p.findings.lines))
	for l := range p.findings.lines {
		lines = append(lines, l)
	}
	sort.Strings(lines)
	for _, l := range lines {
		fmt.Fprintf(out, "plan-check: preinit: %s\n", l)
	}
	fmt.Fprintf(out, "plan-check: preinit: failed, findings: %d\n", len(lines))
	return 1, nil
}

// visit checks one entry of the walk. filepath.WalkDir doesn't follow symbolic links, so each is reported here
// instead, whatever it names: Terraform would follow it.
func (p *preinit) visit(path string, d fs.DirEntry, err error) error {
	rel, relErr := filepath.Rel(p.repo, path)
	if relErr != nil {
		return fileError(infraDir, "cannot be read")
	}
	rel = filepath.ToSlash(rel)
	// A directory the walk can't read, infra/ itself included when it is missing, stops the check: it fails closed
	// rather than passing files it never saw.
	if err != nil {
		return fileError(rel, "cannot be read")
	}
	if !pathSegment.MatchString(d.Name()) {
		return errPathCharacter
	}
	switch name := d.Name(); {
	case d.Type()&fs.ModeSymlink != 0:
		p.findings.add(rel, reasonSymlink)
	case d.IsDir():
		if name == dataDirName {
			return filepath.SkipDir
		}
	case rel == infraDir:
		// infra/ is a file, not a directory to walk.
		return fileError(infraDir, "cannot be read")
	case name == lockFileName:
		p.locks++
		return p.checkLock(path, rel)
	case strings.HasSuffix(name, ".tf.json"):
		p.config++
		return p.checkJSONConfig(path, rel)
	case strings.HasSuffix(name, ".tf"):
		p.config++
		return p.checkConfig(path, rel)
	}
	return nil
}

// checkLock reads a lock file line by line: every line must be one of the forms Terraform writes, else exit 2 at that
// line, so a comment, a one-line block, an unquoted label, a template or another attribute can't hide a block. Each
// block's address must be on plan-check's list.
func (p *preinit) checkLock(path, rel string) error {
	data, err := readFile(path, rel, maxSourceBytes)
	if err != nil {
		return err
	}
	lines := splitLines(data)
	state := lockOutside
	for i, line := range lines {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		next := -1
		switch state {
		case lockOutside:
			if m := lockBlockOpen.FindStringSubmatch(line); m != nil {
				if !lockable(m[1]) {
					p.findings.add(rel, reasonLockProvider)
				}
				next = lockWantVersion
			}
		case lockWantVersion:
			if lockVersion.MatchString(line) {
				next = lockWantHashes
			}
		case lockWantHashes:
			if lockConstraints.MatchString(line) {
				next = lockWantList
			} else if line == lockHashesOpen {
				next = lockInList
			}
		case lockWantList:
			if line == lockHashesOpen {
				next = lockInList
			}
		case lockInList:
			if lockHash.MatchString(line) {
				next = lockInList
			} else if line == lockHashesClose {
				next = lockWantClose
			}
		case lockWantClose:
			if line == lockBlockClose {
				next = lockOutside
			}
		}
		if next < 0 {
			return lockFormError(rel, i+1)
		}
		state = next
	}
	if state != lockOutside {
		// The file ends inside a block: its last line isn't followed by the forms the block needs.
		return lockFormError(rel, len(lines))
	}
	return nil
}

func lockFormError(rel string, line int) error {
	return &inputError{fmt.Sprintf("%s: line %d: not in the lock file form", rel, line)}
}

// lockable reports an address that is one of the provider list's registry.terraform.io/ entries (3.9).
func lockable(addr string) bool {
	return strings.HasPrefix(addr, "registry.terraform.io/") && providerAllowed(addr)
}

// checkConfig reads a .tf file: a line whose first word is provisioner is a finding, and so is every module block
// whose source isn't a local path under infra/ or that isn't laid out as terraform fmt writes it.
func (p *preinit) checkConfig(path, rel string) error {
	data, err := readFile(path, rel, maxSourceBytes)
	if err != nil {
		return err
	}
	lines := splitLines(data)
	for i, line := range lines {
		if provisionerLine.MatchString(line) {
			p.findings.add(rel, reasonProvisionerBlock)
		}
		if moduleLine.MatchString(line) {
			p.checkModuleBlock(rel, lines[i:])
		}
	}
	return nil
}

// checkModuleBlock checks the module block whose first line is block[0], which must be laid out as terraform fmt
// writes it, so an indented one is the layout finding. Up to the next line that is exactly }, the first source line
// is its source.
func (p *preinit) checkModuleBlock(rel string, block []string) {
	if !moduleBlockOpen.MatchString(block[0]) {
		p.findings.add(rel, reasonModuleLayout)
		return
	}
	for _, line := range block[1:] {
		if line == "}" {
			break
		}
		if moduleSourceLine.MatchString(line) {
			m := moduleSourceLocal.FindStringSubmatch(line)
			if m == nil || !sourceUnderInfra(rel, m[1]) {
				p.findings.add(rel, reasonSourceNotLocal)
			}
			return
		}
	}
	p.findings.add(rel, reasonModuleLayout)
}

// checkJSONConfig reads a .tf.json file. Its top-level value must be an object, else exit 2: HCL reads a root array
// of objects as one body, so a module call in a later element would skip the check. A key repeated in one object is
// a finding, and so is the string "provisioner". Its top-level module must be an object of names to objects, each
// with a string source that is a local path under infra/; HCL turns each element of an array there into its own
// block, so an array is the layout finding.
func (p *preinit) checkJSONConfig(path, rel string) error {
	data, err := readFile(path, rel, maxSourceBytes)
	if err != nil {
		return err
	}
	top, err := decodeJSONObject(rel, data)
	if err != nil {
		return err
	}
	repeated, err := hasRepeatedKey(rel, data)
	if err != nil {
		return err
	}
	if repeated {
		p.findings.add(rel, reasonDuplicateKey)
	}
	if bytes.Contains(data, []byte(`"provisioner"`)) {
		p.findings.add(rel, reasonProvisionerBlock)
	}
	mod, ok := top["module"]
	if !ok {
		return nil
	}
	calls, ok := mod.(map[string]any)
	if !ok {
		p.findings.add(rel, reasonModuleLayout)
		return nil
	}
	for _, call := range calls {
		body, ok := call.(map[string]any)
		if !ok {
			p.findings.add(rel, reasonModuleLayout)
			continue
		}
		source, ok := body["source"].(string)
		if !ok {
			p.findings.add(rel, reasonModuleLayout)
			continue
		}
		if !localSource.MatchString(source) || !sourceUnderInfra(rel, source) {
			p.findings.add(rel, reasonSourceNotLocal)
		}
	}
	return nil
}

// hasRepeatedKey reports a key repeated in one object, at any level, from a scan of the JSON tokens, whose keys are
// compared after unescaping (owner decision 9). encoding/json keeps only the last of a repeated key, while HCL's
// JSON reader turns each repeated top-level "module" into its own block, so without this a first set of module calls
// would skip the check. Keys are compared as they are, case included. Numbers are read as json.Number, as
// decodeJSONObject reads them, so a number outside float64's range, which HCL accepts, doesn't fail the scan. data
// has been decoded already, so an error here isn't expected; it is reported like decodeJSONObject's, by its byte
// offset only.
func hasRepeatedKey(rel string, data []byte) (bool, error) {
	// frame is an open object, with the keys seen so far and whether a key comes next, or an open array (keys nil).
	type frame struct {
		keys    map[string]bool
		wantKey bool
	}
	var stack []*frame
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	for {
		tok, err := dec.Token()
		if err != nil {
			if errors.Is(err, io.EOF) && len(stack) == 0 {
				return false, nil
			}
			return false, fileError(rel, fmt.Sprintf("not valid JSON at byte %d", dec.InputOffset()))
		}
		var top *frame
		if len(stack) > 0 {
			top = stack[len(stack)-1]
		}
		if d, ok := tok.(json.Delim); ok && (d == '}' || d == ']') {
			stack = stack[:len(stack)-1]
			if len(stack) > 0 && stack[len(stack)-1].keys != nil {
				stack[len(stack)-1].wantKey = true
			}
			continue
		}
		if top != nil && top.keys != nil && top.wantKey {
			key, _ := tok.(string)
			if top.keys[key] {
				return true, nil
			}
			top.keys[key] = true
			top.wantKey = false
			continue
		}
		switch tok {
		case json.Delim('{'):
			stack = append(stack, &frame{keys: map[string]bool{}, wantKey: true})
		case json.Delim('['):
			stack = append(stack, &frame{})
		default:
			if top != nil && top.keys != nil {
				top.wantKey = true
			}
		}
	}
}

// sourceUnderInfra reports a local source that resolves, from the directory of the file at rel, to a path under
// infra/, as check mode's module-source resolves it (3.8.1).
func sourceUnderInfra(rel, source string) bool {
	_, ok := resolveSource(filepath.ToSlash(filepath.Dir(filepath.FromSlash(rel))), source)
	return ok
}

// splitLines splits a file at LF; a final LF ends the last line rather than starting another.
func splitLines(data []byte) []string {
	lines := strings.Split(string(data), "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}
