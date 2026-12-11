package plancheck

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// The files plan-check reads under -repo, at fixed relative paths, which messages show (3.3).
const (
	pathSites       = "contracts/sites.yaml"
	pathTenants     = "contracts/tenants.yaml"
	pathCostPolicy  = "contracts/cost-policy.yaml"
	pathRules       = "infra/modules/naming/rules.yaml"
	pathTagExamples = "contracts/tag-examples.yaml"
)

// maxYAMLBytes is the largest YAML file plan-check reads (3.3, C9), a variable so tests can lower it.
var maxYAMLBytes int64 = 1 << 20

// topLevel is the key path of a document's top level in messages.
const topLevel = "the top level"

// inputError stops plan-check with exit 2. Its message is one line of 3.10's error grammar without the
// "plan-check: " prefix, built only from fixed text, paths, the command line's values and numbers.
type inputError struct{ msg string }

func (e *inputError) Error() string { return e.msg }

// fileError is "<file>: <file reason>".
func fileError(file, reason string) error { return &inputError{file + ": " + reason} }

// contractError is "<file>: <key path> <contract reason>" (3.5). keyPath holds only key names the reader expects,
// the command line's values and indexes.
func contractError(file, keyPath, reason string) error {
	return &inputError{file + ": " + keyPath + " " + reason}
}

// atLine is a reason about an entry the key path can't name, located by its line instead.
func atLine(reason string, n *Node) string { return fmt.Sprintf("%s at line %d", reason, n.Line) }

// readFile reads the regular file at path, at most max bytes, through a reader with one byte to spare. name is the
// path messages show.
func readFile(path, name string, max int64) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fileError(name, "cannot be read")
	}
	if !info.Mode().IsRegular() {
		return nil, fileError(name, "is not a regular file")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, fileError(name, "cannot be read")
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil {
		return nil, fileError(name, "cannot be read")
	}
	if int64(len(data)) > max {
		return nil, fileError(name, fmt.Sprintf("is larger than %d bytes", max))
	}
	return data, nil
}

// loadYAML reads and parses the YAML file at path; name is the path messages show.
func loadYAML(path, name string) (*Node, error) {
	data, err := readFile(path, name, maxYAMLBytes)
	if err != nil {
		return nil, err
	}
	root, err := parseYAML(data)
	if err != nil {
		return nil, &inputError{name + ": " + err.Error()}
	}
	return root, nil
}

// topMap returns the document's top level, which must be a mapping.
func topMap(file string, root *Node) (*Node, error) {
	if root.Kind != KindMap {
		return nil, contractError(file, topLevel, "is not a mapping")
	}
	return root, nil
}

// checkKeys refuses a key of the mapping n outside allowed, reported by n's key path and the key's line.
func checkKeys(file, keyPath string, n *Node, allowed ...string) error {
	for _, k := range n.Keys {
		known := false
		for _, a := range allowed {
			known = known || k == a
		}
		if !known {
			return contractError(file, keyPath, atLine("holds an unknown key", n.Map[k]))
		}
	}
	return nil
}

// stringList returns n's items when n is a sequence of strings.
func stringList(n *Node) ([]string, bool) {
	if n == nil || n.Kind != KindSeq {
		return nil, false
	}
	out := make([]string, 0, len(n.Items))
	for _, item := range n.Items {
		s, ok := item.str()
		if !ok {
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}

// positiveInt returns n's value when n is a positive integer.
func positiveInt(n *Node) (int, bool) {
	if n == nil || n.Kind != KindInt || n.Int < 1 || n.Int > 1<<31 {
		return 0, false
	}
	return int(n.Int), true
}

// patternNames are the nine patterns of naming-tags 3.7.
var patternNames = []string{
	"tag_value", "session_id", "run_id", "expires", "token", "component", "qualifier", "index", "suffix",
}

// forms are the name forms of naming-tags 3.10.
var forms = map[string]bool{
	"hyphen": true, "alnum": true, "resource-group": true, "node-pool": true, "fallback": true,
	"s3-account-regional": true,
}

// providerCodes are the extra_keys values that stand for every type of a provider: its type prefix.
var providerCodes = map[string]string{"aws": "aws_", "az": "azurerm_", "gcp": "google_"}

// TypeRule is a naming rule of rules.yaml: types.<type> or defaults.
type TypeRule struct {
	Form                 string
	Min, Max             int
	Global               bool
	Forbidden            []string
	NodeResourceGroupMax int // 0 when not set
}

// Limits are rules.yaml's limits.
type Limits struct{ TagValue, Stack, LabTags int }

// Rules is infra/modules/naming/rules.yaml (naming-tags 3.7), read strictly (3.5).
type Rules struct {
	Patterns          map[string]*regexp.Regexp
	TagKeys           []string
	DescriptionPrefix string
	ExtraKeys         map[string]string // key → provider code (aws, az, gcp) or Terraform type
	Scopes            []string
	Limits            Limits
	Components        []string
	Defaults          TypeRule
	Types             map[string]TypeRule
	TypeNames         []string // the keys of types, in file order
	description       *regexp.Regexp
}

// extraKeyAllowed reports whether extra key k may be on resource type t.
func (r *Rules) extraKeyAllowed(k, t string) bool {
	v, ok := r.ExtraKeys[k]
	if !ok {
		return false
	}
	if prefix, code := providerCodes[v]; code {
		return strings.HasPrefix(t, prefix)
	}
	return t == v
}

func parseRules(file string, root *Node) (*Rules, error) {
	top, err := topMap(file, root)
	if err != nil {
		return nil, err
	}
	if err := checkKeys(file, topLevel, top, "patterns", "tag_keys", "description_prefix", "extra_keys", "scopes",
		"limits", "components", "defaults", "types"); err != nil {
		return nil, err
	}
	r := &Rules{Patterns: map[string]*regexp.Regexp{}, ExtraKeys: map[string]string{}, Types: map[string]TypeRule{}}

	patterns := top.get("patterns")
	if patterns == nil || patterns.Kind != KindMap {
		return nil, contractError(file, "patterns", "is missing or not a mapping")
	}
	if err := checkKeys(file, "patterns", patterns, patternNames...); err != nil {
		return nil, err
	}
	for _, name := range patternNames {
		src, ok := patterns.get(name).str()
		if !ok {
			return nil, contractError(file, "patterns."+name, "is missing or not a string")
		}
		if !strings.HasPrefix(src, "^") || !strings.HasSuffix(src, "$") || strings.HasSuffix(src, `\$`) {
			return nil, contractError(file, "patterns."+name, "is not anchored with ^ and $")
		}
		re, err := regexp.Compile(src)
		if err != nil {
			return nil, contractError(file, "patterns."+name, "does not compile")
		}
		r.Patterns[name] = re
	}

	var ok bool
	if r.TagKeys, ok = stringList(top.get("tag_keys")); !ok || len(r.TagKeys) != 7 {
		return nil, contractError(file, "tag_keys", "is missing or not a list of seven strings")
	}
	if r.DescriptionPrefix, ok = top.get("description_prefix").str(); !ok {
		return nil, contractError(file, "description_prefix", "is missing or not a string")
	}
	extra := top.get("extra_keys")
	if extra == nil || extra.Kind != KindMap {
		return nil, contractError(file, "extra_keys", "is missing or not a mapping")
	}
	for _, k := range extra.Keys {
		v, ok := extra.Map[k].str()
		if _, code := providerCodes[v]; !ok || !code && !strings.Contains(v, "_") {
			return nil, contractError(file, "extra_keys",
				atLine("holds a value that is neither a provider code nor a type", extra.Map[k]))
		}
		r.ExtraKeys[k] = v
	}
	if r.Scopes, ok = stringList(top.get("scopes")); !ok {
		return nil, contractError(file, "scopes", "is missing or not a list of strings")
	}

	limits := top.get("limits")
	if limits == nil || limits.Kind != KindMap {
		return nil, contractError(file, "limits", "is missing or not a mapping")
	}
	if err := checkKeys(file, "limits", limits, "tag_value", "stack", "lab_tags"); err != nil {
		return nil, err
	}
	for _, l := range []struct {
		key string
		to  *int
	}{{"tag_value", &r.Limits.TagValue}, {"stack", &r.Limits.Stack}, {"lab_tags", &r.Limits.LabTags}} {
		if *l.to, ok = positiveInt(limits.get(l.key)); !ok {
			return nil, contractError(file, "limits."+l.key, "is missing or not a positive integer")
		}
	}
	if r.Components, ok = stringList(top.get("components")); !ok {
		return nil, contractError(file, "components", "is missing or not a list of strings")
	}

	defaults := top.get("defaults")
	if defaults == nil || defaults.Kind != KindMap {
		return nil, contractError(file, "defaults", "is missing or not a mapping")
	}
	if r.Defaults, err = parseTypeRule(file, "defaults", defaults); err != nil {
		return nil, err
	}
	types := top.get("types")
	if types == nil || types.Kind != KindMap {
		return nil, contractError(file, "types", "is missing or not a mapping")
	}
	for _, t := range types.Keys {
		entry := types.Map[t]
		if entry.Kind != KindMap {
			return nil, contractError(file, "types", atLine("holds an entry that is not a mapping", entry))
		}
		if r.Types[t], err = parseTypeRule(file, "types", entry); err != nil {
			return nil, err
		}
		r.TypeNames = append(r.TypeNames, t)
	}

	// ^polycloud: project=([a-z0-9-]+) session=(...) ... expires=(...)$, built from the file, never written out.
	parts := make([]string, len(r.TagKeys))
	for i, k := range r.TagKeys {
		parts[i] = regexp.QuoteMeta(k) + "=([a-z0-9-]+)"
	}
	r.description = regexp.MustCompile("^" + regexp.QuoteMeta(r.DescriptionPrefix) + strings.Join(parts, " ") + "$")
	return r, nil
}

// parseTypeRule reads defaults or a types entry. Its errors name the parent, defaults or types, and the line, since
// a type's name comes from the file.
func parseTypeRule(file, parent string, n *Node) (TypeRule, error) {
	if err := checkKeys(file, parent, n, "form", "min", "max", "global", "forbidden",
		"node_resource_group_max"); err != nil {
		return TypeRule{}, err
	}
	at := func(key string) *Node {
		if v := n.get(key); v != nil {
			return v
		}
		return n
	}
	rule := TypeRule{Min: 1}
	form, ok := n.get("form").str()
	if !ok || !forms[form] {
		return rule, contractError(file, parent, atLine("holds a missing or unknown form", at("form")))
	}
	rule.Form = form
	maxNode := n.get("max")
	if maxNode == nil || maxNode.Kind != KindInt {
		return rule, contractError(file, parent, atLine("holds a missing or non-integer max", at("max")))
	}
	rule.Max = int(maxNode.Int)
	if v := n.get("min"); v != nil {
		if v.Kind != KindInt {
			return rule, contractError(file, parent, atLine("holds a non-integer min", v))
		}
		rule.Min = int(v.Int)
	}
	if v := n.get("global"); v != nil {
		if v.Kind != KindBool {
			return rule, contractError(file, parent, atLine("holds a non-boolean global", v))
		}
		rule.Global = v.Bool
	}
	if v := n.get("forbidden"); v != nil {
		if rule.Forbidden, ok = stringList(v); !ok {
			return rule, contractError(file, parent, atLine("holds a forbidden that is not a list of strings", v))
		}
	}
	if v := n.get("node_resource_group_max"); v != nil {
		if v.Kind != KindInt {
			return rule, contractError(file, parent, atLine("holds a non-integer node_resource_group_max", v))
		}
		rule.NodeResourceGroupMax = int(v.Int)
	}
	return rule, nil
}

// Site is what plan-check reads of a site in contracts/sites.yaml (3.5).
type Site struct {
	Provider string
	Region   string   // "" when the site has none
	Zones    []string // the zone values, in file order
}

// Sites are the sites of contracts/sites.yaml.
type Sites struct {
	Codes  []string // in file order
	ByCode map[string]Site
}

// placements returns the regions and zones of every site of provider, sorted and without repeats (3.8.9).
func (s *Sites) placements(provider string) (regions, zones []string) {
	seen := map[string]bool{}
	for _, code := range s.Codes {
		site := s.ByCode[code]
		if site.Provider != provider {
			continue
		}
		if site.Region != "" && !seen["r "+site.Region] {
			seen["r "+site.Region] = true
			regions = append(regions, site.Region)
		}
		for _, z := range site.Zones {
			if !seen["z "+z] {
				seen["z "+z] = true
				zones = append(zones, z)
			}
		}
	}
	sort.Strings(regions)
	sort.Strings(zones)
	return regions, zones
}

func parseSites(file string, root *Node) (*Sites, error) {
	top, err := topMap(file, root)
	if err != nil {
		return nil, err
	}
	sites := top.get("sites")
	if sites == nil || sites.Kind != KindMap {
		return nil, contractError(file, "sites", "is missing or not a mapping")
	}
	out := &Sites{ByCode: map[string]Site{}}
	for _, code := range sites.Keys {
		entry := sites.Map[code]
		if entry.Kind != KindMap {
			return nil, contractError(file, "sites", atLine("holds an entry that is not a mapping", entry))
		}
		var site Site
		var ok bool
		if site.Provider, ok = entry.get("provider").str(); !ok {
			return nil, contractError(file, "sites", atLine("holds an entry without a provider", entry))
		}
		if v := entry.get("region"); v != nil {
			if site.Region, ok = v.str(); !ok {
				return nil, contractError(file, "sites", atLine("holds a region that is not a string", v))
			}
		}
		if v := entry.get("zones"); v != nil {
			if v.Kind != KindMap {
				return nil, contractError(file, "sites", atLine("holds zones that are not a mapping of strings", v))
			}
			for _, k := range v.Keys {
				z, ok := v.Map[k].str()
				if !ok {
					return nil, contractError(file, "sites", atLine("holds zones that are not a mapping of strings", v))
				}
				site.Zones = append(site.Zones, z)
			}
		}
		out.Codes = append(out.Codes, code)
		out.ByCode[code] = site
	}
	return out, nil
}

// Tenants are the tenant codes of contracts/tenants.yaml.
type Tenants struct {
	Codes []string // in file order
	known map[string]bool
}

func parseTenants(file string, root *Node) (*Tenants, error) {
	top, err := topMap(file, root)
	if err != nil {
		return nil, err
	}
	tenants := top.get("tenants")
	if tenants == nil || tenants.Kind != KindMap {
		return nil, contractError(file, "tenants", "is missing or not a mapping")
	}
	out := &Tenants{Codes: tenants.Keys, known: map[string]bool{}}
	for _, code := range tenants.Keys {
		out.known[code] = true
	}
	return out, nil
}

// CostPolicy is what plan-check reads of contracts/cost-policy.yaml (3.5).
type CostPolicy struct{ MarginHours, CapHours int }

func parseCostPolicy(file string, root *Node) (*CostPolicy, error) {
	top, err := topMap(file, root)
	if err != nil {
		return nil, err
	}
	session := top.get("session")
	if session == nil || session.Kind != KindMap {
		return nil, contractError(file, "session", "is missing or not a mapping")
	}
	var p CostPolicy
	var ok bool
	if p.MarginHours, ok = positiveInt(session.get("expiry_margin_hours")); !ok {
		return nil, contractError(file, "session.expiry_margin_hours", "is missing or not a positive integer")
	}
	if p.CapHours, ok = positiveInt(session.get("expiry_cap_hours")); !ok {
		return nil, contractError(file, "session.expiry_cap_hours", "is missing or not a positive integer")
	}
	if p.CapHours < p.MarginHours {
		return nil, contractError(file, "session.expiry_cap_hours", "is less than session.expiry_margin_hours")
	}
	return &p, nil
}

// accountField is a value of contracts/accounts/<p>.yaml that pins a provider family, with its form from
// contracts/accounts.schema.json.
type accountField struct {
	name string
	form *regexp.Regexp
}

var guidForm = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// accountFields are the pinned values of each provider family with a contract (3.5, design 3.6).
var accountFields = map[string][]accountField{
	"aws":   {{"account_id", regexp.MustCompile(`^[0-9]{12}$`)}},
	"azure": {{"tenant_id", guidForm}, {"subscription_id", guidForm}},
	"gcp":   {{"billing_account_id", regexp.MustCompile(`^[0-9A-Z]{6}-[0-9A-Z]{6}-[0-9A-Z]{6}$`)}},
}

// Accounts is what plan-check reads of contracts/accounts/<p>.yaml. A missing file, or a missing, empty or
// malformed value, isn't an input error but a finding (3.5, 3.8.3), so the reader only records it.
type Accounts struct {
	FileMissing bool
	Values      map[string]string // the well-formed values, by field
	Unfilled    []string          // the fields missing, empty or malformed, in accountFields order
}

// accountsPath is the contract of provider family p: aws, azure or gcp.
func accountsPath(p string) string { return "contracts/accounts/" + p + ".yaml" }

// loadAccounts reads contracts/accounts/<p>.yaml under repo.
func loadAccounts(repo, p string) (*Accounts, error) {
	name := accountsPath(p)
	path := filepath.Join(repo, filepath.FromSlash(name))
	if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		out := &Accounts{FileMissing: true, Values: map[string]string{}}
		for _, f := range accountFields[p] {
			out.Unfilled = append(out.Unfilled, f.name)
		}
		return out, nil
	}
	root, err := loadYAML(path, name)
	if err != nil {
		return nil, err
	}
	return parseAccounts(name, p, root)
}

func parseAccounts(file, p string, root *Node) (*Accounts, error) {
	top, err := topMap(file, root)
	if err != nil {
		return nil, err
	}
	out := &Accounts{Values: map[string]string{}}
	for _, f := range accountFields[p] {
		if v, ok := top.get(f.name).str(); ok && f.form.MatchString(v) {
			out.Values[f.name] = v
		} else {
			out.Unfilled = append(out.Unfilled, f.name)
		}
	}
	return out, nil
}

// stackClasses are stack.yaml's classes (stack.schema.json).
var stackClasses = map[string]bool{"bootstrap": true, "baseline": true, "session": true}

// Stack is what plan-check reads of infra/<provider>/<stack>/stack.yaml (3.5).
type Stack struct {
	Class, Provider, Package string
	Sites                    []string
}

// stackPath is the stack.yaml of -stack's <provider>/<stack>, already checked against its pattern (3.3).
func stackPath(stack string) string { return "infra/" + stack + "/stack.yaml" }

// loadStack reads the stack.yaml of -stack under repo.
func loadStack(repo, stack string, rules *Rules) (*Stack, error) {
	name := stackPath(stack)
	root, err := loadYAML(filepath.Join(repo, filepath.FromSlash(name)), name)
	if err != nil {
		return nil, err
	}
	return parseStack(name, root, rules)
}

func parseStack(file string, root *Node, rules *Rules) (*Stack, error) {
	top, err := topMap(file, root)
	if err != nil {
		return nil, err
	}
	var s Stack
	var ok bool
	if s.Class, ok = top.get("class").str(); !ok || !stackClasses[s.Class] {
		return nil, contractError(file, "class", "is missing or not a stack class")
	}
	if s.Provider, ok = top.get("provider").str(); !ok {
		return nil, contractError(file, "provider", "is missing or not a string")
	}
	if s.Package, ok = top.get("package").str(); !ok || !rules.Patterns["token"].MatchString(s.Package) {
		return nil, contractError(file, "package", "is missing or not a token")
	}
	if s.Sites, ok = stringList(top.get("sites")); !ok {
		return nil, contractError(file, "sites", "is missing or not a list of strings")
	}
	return &s, nil
}

// runKinds are the run kinds of run.schema.json.
var runKinds = map[string]bool{"session": true, "create": true, "destroy": true, "close": true}

// RunRecord is what plan-check reads of a run record for one instance (3.5). The reader stops only on a record it
// can't interpret; a field below is nil when it is missing or not a string, which the instance rules (3.8.2)
// report, and they check the forms too.
type RunRecord struct {
	Kind       string // one of runKinds
	ID         *string
	StartedAt  *string
	PlannedEnd *string
	ExpiresAt  *string
	Listed     bool    // the instance is a key of instances
	Class      *string // the instance's class
	Package    *string // the instance's package
}

// loadRunRecord reads the run record at path, as given on the command line, for instance.
func loadRunRecord(path, instance string) (*RunRecord, error) {
	root, err := loadYAML(path, path)
	if err != nil {
		return nil, err
	}
	return parseRunRecord(path, root, instance)
}

func parseRunRecord(file string, root *Node, instance string) (*RunRecord, error) {
	top, err := topMap(file, root)
	if err != nil {
		return nil, err
	}
	var r RunRecord
	var ok bool
	if r.Kind, ok = top.get("kind").str(); !ok || !runKinds[r.Kind] {
		return nil, contractError(file, "kind", "is missing or not a run kind")
	}
	optional := func(n *Node) *string {
		if s, ok := n.str(); ok {
			return &s
		}
		return nil
	}
	r.ID = optional(top.get("id"))
	r.StartedAt = optional(top.get("started_at"))
	r.PlannedEnd = optional(top.get("planned_end"))
	r.ExpiresAt = optional(top.get("expires_at"))
	instances := top.get("instances")
	if instances == nil {
		return &r, nil
	}
	if instances.Kind != KindMap {
		return nil, contractError(file, "instances", "is not a mapping")
	}
	entry := instances.get(instance)
	if entry == nil {
		return &r, nil
	}
	if entry.Kind != KindMap {
		return nil, contractError(file, "instances."+instance, "is not a mapping")
	}
	r.Listed = true
	r.Class = optional(entry.get("class"))
	r.Package = optional(entry.get("package"))
	return &r, nil
}

// TagExamples is contracts/tag-examples.yaml (naming-tags 3.14), for -examples.
type TagExamples struct {
	Tags          [2][]tagExample // [0] valid, [1] invalid
	Names         [2][]nameExample
	Descriptions  [2][]string
	Metadata      [2][]map[string]any
	FallbackNames [2][]fallbackExample
}

type tagExample struct{ Key, Value string }

type nameExample struct{ Type, Name string }

// fallbackExample's Site and Stack are nil when the entry has none, as invalid entries may.
type fallbackExample struct {
	Type, Name  string
	Site, Stack *string
}

// exampleSections are the sections of tag-examples.yaml in file order, and exampleLists the lists of each.
var (
	exampleSections = []string{"tags", "names", "descriptions", "metadata", "fallback_names"}
	exampleLists    = [2]string{"valid", "invalid"}
)

func parseTagExamples(file string, root *Node) (*TagExamples, error) {
	top, err := topMap(file, root)
	if err != nil {
		return nil, err
	}
	if err := checkKeys(file, topLevel, top, append([]string{"version"}, exampleSections...)...); err != nil {
		return nil, err
	}
	if v := top.get("version"); v == nil || v.Kind != KindInt || v.Int != 1 {
		return nil, contractError(file, "version", "is missing or not 1")
	}
	ex := &TagExamples{}
	for _, section := range exampleSections {
		s := top.get(section)
		if s == nil || s.Kind != KindMap {
			return nil, contractError(file, section, "is missing or not a mapping")
		}
		if err := checkKeys(file, section, s, exampleLists[:]...); err != nil {
			return nil, err
		}
		for li, list := range exampleLists {
			items := s.get(list)
			if items == nil || items.Kind != KindSeq {
				return nil, contractError(file, section+"."+list, "is missing or not a list")
			}
			for i, item := range items.Items {
				path := fmt.Sprintf("%s.%s[%d]", section, list, i)
				if err := ex.add(file, path, section, li, item); err != nil {
					return nil, err
				}
			}
		}
	}
	return ex, nil
}

// add reads one entry of list li (0 valid, 1 invalid) of section into ex.
func (ex *TagExamples) add(file, path, section string, li int, item *Node) error {
	if item.Kind != KindMap {
		return contractError(file, path, "is not a mapping")
	}
	field := func(name string, required bool) (*string, error) {
		v := item.get(name)
		if v == nil && !required {
			return nil, nil
		}
		s, ok := v.str()
		if !ok {
			return nil, contractError(file, path+"."+name, "is missing or not a string")
		}
		return &s, nil
	}
	strs := func(names ...string) ([]string, error) {
		out := make([]string, len(names))
		for i, name := range names {
			s, err := field(name, true)
			if err != nil {
				return nil, err
			}
			out[i] = *s
		}
		return out, nil
	}
	switch section {
	case "tags":
		if err := checkKeys(file, path, item, "key", "value", "why"); err != nil {
			return err
		}
		v, err := strs("key", "value")
		if err != nil {
			return err
		}
		ex.Tags[li] = append(ex.Tags[li], tagExample{v[0], v[1]})
	case "names":
		if err := checkKeys(file, path, item, "type", "name", "why"); err != nil {
			return err
		}
		v, err := strs("type", "name")
		if err != nil {
			return err
		}
		ex.Names[li] = append(ex.Names[li], nameExample{v[0], v[1]})
	case "descriptions":
		if err := checkKeys(file, path, item, "value", "why"); err != nil {
			return err
		}
		v, err := strs("value")
		if err != nil {
			return err
		}
		ex.Descriptions[li] = append(ex.Descriptions[li], v[0])
	case "metadata":
		if err := checkKeys(file, path, item, "pairs", "why"); err != nil {
			return err
		}
		pairs := item.get("pairs")
		if pairs == nil || pairs.Kind != KindMap {
			return contractError(file, path+".pairs", "is missing or not a mapping")
		}
		m := map[string]any{}
		for _, k := range pairs.Keys {
			switch v := pairs.Map[k]; v.Kind {
			case KindStr:
				m[k] = v.Str
			case KindNull:
				m[k] = nil
			default:
				m[k] = v // not a string, which no key of the seven may be
			}
		}
		ex.Metadata[li] = append(ex.Metadata[li], m)
	case "fallback_names":
		if err := checkKeys(file, path, item, "type", "name", "site", "stack", "why"); err != nil {
			return err
		}
		v, err := strs("type", "name")
		if err != nil {
			return err
		}
		// Every valid fallback name must decode to its site and stack (3.6), so those need both.
		site, err := field("site", li == 0)
		if err != nil {
			return err
		}
		stack, err := field("stack", li == 0)
		if err != nil {
			return err
		}
		ex.FallbackNames[li] = append(ex.FallbackNames[li], fallbackExample{v[0], v[1], site, stack})
	}
	return nil
}

// contracts are the files every mode but -preinit reads (3.3).
type contracts struct {
	sites   *Sites
	tenants *Tenants
	policy  *CostPolicy
	rules   *Rules
}

// loadContracts reads, in this order, contracts/sites.yaml, contracts/tenants.yaml, contracts/cost-policy.yaml and
// infra/modules/naming/rules.yaml under repo.
func loadContracts(repo string) (*contracts, error) {
	load := func(name string) (*Node, error) {
		return loadYAML(filepath.Join(repo, filepath.FromSlash(name)), name)
	}
	c := &contracts{}
	root, err := load(pathSites)
	if err == nil {
		c.sites, err = parseSites(pathSites, root)
	}
	if err == nil {
		root, err = load(pathTenants)
	}
	if err == nil {
		c.tenants, err = parseTenants(pathTenants, root)
	}
	if err == nil {
		root, err = load(pathCostPolicy)
	}
	if err == nil {
		c.policy, err = parseCostPolicy(pathCostPolicy, root)
	}
	if err == nil {
		root, err = load(pathRules)
	}
	if err == nil {
		c.rules, err = parseRules(pathRules, root)
	}
	if err != nil {
		return nil, err
	}
	return c, nil
}

// loadTagExamples reads contracts/tag-examples.yaml under repo.
func loadTagExamples(repo string) (*TagExamples, error) {
	root, err := loadYAML(filepath.Join(repo, filepath.FromSlash(pathTagExamples)), pathTagExamples)
	if err != nil {
		return nil, err
	}
	return parseTagExamples(pathTagExamples, root)
}
