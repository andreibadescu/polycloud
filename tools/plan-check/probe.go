package plancheck

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

// probes answer, for a value alone, what naming-tags 3.12's probes answer (3.6), from rules.yaml, the sites and the
// tenants. The plan rules (3.8) reuse them.
type probes struct {
	rules   *Rules
	sites   *Sites
	tenants *Tenants
}

func (c *contracts) probes() *probes { return &probes{c.rules, c.sites, c.tenants} }

var (
	// hyphenForm is the pattern of the hyphen, resource-group, fallback and s3-account-regional forms, alnumForm that
	// of the alnum and node-pool forms (naming-tags 3.10).
	hyphenForm = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)
	alnumForm  = regexp.MustCompile(`^[a-z][a-z0-9]*$`)
	// purposeForm is a fallback name's last part: a qualifier that isn't a zone or an index.
	purposeForm = regexp.MustCompile(`^[a-z][a-z0-9]{0,9}$`)
	digits12    = regexp.MustCompile(`^[0-9]{12}$`)
)

// nameTagMax is the longest AWS Name tag value: the longest AWS name limit (naming-tags 3.12). Name is the one key
// outside tag_value's form and limit, as in the naming module's probes.
const nameTagMax = 64

// typePrefixes maps a prefixed type's prefix to its sites' provider code in sites.yaml.
var typePrefixes = []struct{ prefix, provider string }{{"aws_", "aws"}, {"azurerm_", "az"}, {"google_", "gcp"}}

// typeProvider is the sites.yaml provider of a prefixed type (aws_, azurerm_, google_), or "".
func typeProvider(t string) string {
	for _, p := range typePrefixes {
		if strings.HasPrefix(t, p.prefix) {
			return p.provider
		}
	}
	return ""
}

// tagKeyKnown reports a key of tag_keys or extra_keys.
func (p *probes) tagKeyKnown(key string) bool {
	for _, k := range p.rules.TagKeys {
		if k == key {
			return true
		}
	}
	_, extra := p.rules.ExtraKeys[key]
	return extra
}

// realTime reports whether s, already matching its pattern, is a real date or time in layout.
func realTime(layout, s string) bool {
	_, err := time.Parse(layout, s)
	return err == nil
}

// tagValue is the tag-value probe (3.6).
func (p *probes) tagValue(key, value string) bool {
	if !p.tagKeyKnown(key) {
		return false
	}
	if key == "Name" {
		return len(value) <= nameTagMax && hyphenForm.MatchString(value) && p.awsNamePrefix(value)
	}
	pat := p.rules.Patterns
	if !pat["tag_value"].MatchString(value) || len(value) > p.rules.Limits.TagValue {
		return false
	}
	switch key {
	case "project":
		return value == "polycloud"
	case "session":
		// s-YYYYMMDD-NN: the eight digits must be a real date, so s-20260230-01 fails.
		return value == "persistent" || pat["session_id"].MatchString(value) && realTime("20060102", value[2:10])
	case "site":
		_, ok := p.sites.ByCode[value]
		return ok
	case "tenant":
		return p.tenants.known[value]
	case "package":
		return pat["token"].MatchString(value)
	case "stack":
		if !pat["token"].MatchString(value) {
			return false
		}
		if strings.HasPrefix(value, "k8s-") {
			return true
		}
		site, _, ok := strings.Cut(value, "-")
		_, known := p.sites.ByCode[site]
		return ok && known
	case "expires":
		// utc-YYYYMMDD-HHMM: a real time.
		return value == "idle" || pat["expires"].MatchString(value) && realTime("20060102-1504", value[4:17])
	case "scope":
		for _, s := range p.rules.Scopes {
			if s == value {
				return true
			}
		}
	}
	return false
}

// awsNamePrefix reports a value that starts with pc-<site>- for a site whose provider is aws.
func (p *probes) awsNamePrefix(value string) bool {
	rest, ok := strings.CutPrefix(value, "pc-")
	if !ok {
		return false
	}
	site, _, ok := strings.Cut(rest, "-")
	s, known := p.sites.ByCode[site]
	return ok && known && s.Provider == "aws"
}

// nameCheck is the name probe's first failing check (3.6), or namePass.
type nameCheck int

const (
	namePass      nameCheck = iota
	nameNoRule              // the type is neither in types nor prefixed, so it has no rule
	nameForm                // 1: the form's pattern
	namePrefix              // 2: pc-<site>- or pc<site>
	nameProvider            // 3: the site's provider is the type's
	nameLong                // 4: at most max
	nameShort               // 5: at least min
	nameForbidden           // 6: no forbidden substring
	nameS3                  // 7: the account regional ending of an s3-account-regional name
	nameFallback            // 7: the fallback form's structure
)

// nameResult is the name probe's answer: the first failing check, the rule applied, the site the name starts with
// once check 2 passed (none for node-pool names), and a fallback name's stack once it passed.
type nameResult struct {
	Check nameCheck
	Rule  TypeRule
	Site  string
	Stack string
}

// rule is type t's rule: its types entry, or defaults for a prefixed type not listed.
func (p *probes) rule(t string) (TypeRule, bool) {
	if r, ok := p.rules.Types[t]; ok {
		return r, true
	}
	if typeProvider(t) != "" {
		return p.rules.Defaults, true
	}
	return TypeRule{}, false
}

// name is the name probe (3.6) for type t. account is the pinned AWS account in plan mode when it is filled in, which
// an s3-account-regional name must hold, or "" for any 12 digits.
func (p *probes) name(t, name, account string) nameResult {
	rule, ok := p.rule(t)
	if !ok {
		return nameResult{Check: nameNoRule}
	}
	res := nameResult{Rule: rule}
	fail := func(c nameCheck) nameResult {
		res.Check = c
		return res
	}
	form := hyphenForm
	if rule.Form == "alnum" || rule.Form == "node-pool" {
		form = alnumForm
	}
	if !form.MatchString(name) {
		return fail(nameForm)
	}
	if rule.Form != "node-pool" {
		site, ok := p.nameSite(rule.Form, name)
		if !ok {
			return fail(namePrefix)
		}
		res.Site = site
		if prov := typeProvider(t); prov != "" && p.sites.ByCode[site].Provider != prov {
			return fail(nameProvider)
		}
	}
	switch {
	case len(name) > rule.Max:
		return fail(nameLong)
	case len(name) < rule.Min:
		return fail(nameShort)
	}
	for _, f := range rule.Forbidden {
		if strings.Contains(name, f) {
			return fail(nameForbidden)
		}
	}
	switch rule.Form {
	case "s3-account-regional":
		// ...-<12 digits>-<the region of that site>-an: S3 takes an account regional name only in its region.
		region := p.sites.ByCode[res.Site].Region
		rest, ok := strings.CutSuffix(name, "-"+region+"-an")
		if region == "" || !ok || len(rest) < 13 || rest[len(rest)-13] != '-' {
			return fail(nameS3)
		}
		if acct := rest[len(rest)-12:]; !digits12.MatchString(acct) || account != "" && acct != account {
			return fail(nameS3)
		}
	case "fallback":
		stack, ok := p.decodeFallback(res.Site, name)
		if !ok {
			return fail(nameFallback)
		}
		res.Stack = stack
	}
	return res
}

// nameSite returns the site code a name of form starts with: after pc- and up to the next hyphen for the hyphen-like
// forms, or the one site code that follows pc for alnum.
func (p *probes) nameSite(form, name string) (string, bool) {
	if form == "alnum" {
		found, n := "", 0
		for _, code := range p.sites.Codes {
			if strings.HasPrefix(name, "pc"+code) {
				found, n = code, n+1
			}
		}
		return found, n == 1
	}
	rest, ok := strings.CutPrefix(name, "pc-")
	if !ok {
		return "", false
	}
	site, _, ok := strings.Cut(rest, "-")
	if _, known := p.sites.ByCode[site]; !ok || !known {
		return "", false
	}
	return site, true
}

// decodeFallback decodes pc-<site>-<stack>-<purpose> as naming-tags 3.10 says: the site ends at the first hyphen after
// pc-, the purpose has none, and the stack, between them, is a token of at most limits.stack characters.
func (p *probes) decodeFallback(site, name string) (string, bool) {
	rest, ok := strings.CutPrefix(name, "pc-"+site+"-")
	i := strings.LastIndexByte(rest, '-')
	if !ok || i < 0 {
		return "", false
	}
	stack, purpose := rest[:i], rest[i+1:]
	if !p.rules.Patterns["token"].MatchString(stack) || len(stack) > p.rules.Limits.Stack {
		return "", false
	}
	if !purposeForm.MatchString(purpose) || p.rules.Patterns["index"].MatchString(purpose) {
		return "", false
	}
	return stack, true
}

// decodeDescription decodes the lab's description encoding by the description pattern alone, into its pairs.
func (p *probes) decodeDescription(s string) (map[string]string, bool) {
	m := p.rules.description.FindStringSubmatch(s)
	if m == nil {
		return nil, false
	}
	pairs := make(map[string]string, len(p.rules.TagKeys))
	for i, k := range p.rules.TagKeys {
		pairs[k] = m[i+1]
	}
	return pairs, true
}

// tagSet is the tag-set check (3.6): every pair passes the tag-value probe, stack starts with <site>- or k8s-, and
// session is persistent exactly when expires is idle.
func (p *probes) tagSet(pairs map[string]string) bool {
	for k, v := range pairs {
		if !p.tagValue(k, v) {
			return false
		}
	}
	stack := pairs["stack"]
	return (strings.HasPrefix(stack, pairs["site"]+"-") || strings.HasPrefix(stack, "k8s-")) &&
		(pairs["session"] == "persistent") == (pairs["expires"] == "idle")
}

// description is the description probe.
func (p *probes) description(s string) bool {
	pairs, ok := p.decodeDescription(s)
	return ok && p.tagSet(pairs)
}

// metadata is the metadata probe: the seven keys present with string values, then the tag-set check. Other keys,
// null values included, are ignored.
func (p *probes) metadata(m map[string]any) bool {
	pairs := make(map[string]string, len(p.rules.TagKeys))
	for _, k := range p.rules.TagKeys {
		v, ok := m[k].(string)
		if !ok {
			return false
		}
		pairs[k] = v
	}
	return p.tagSet(pairs)
}

// fallbackName is the fallback-name probe: the name probe passes on a fallback type, and the name decodes to site and
// stack when they are given.
func (p *probes) fallbackName(t, name string, site, stack *string) bool {
	res := p.name(t, name, "")
	return res.Check == namePass && res.Rule.Form == "fallback" &&
		(site == nil || *site == res.Site) && (stack == nil || *stack == res.Stack)
}

// examples runs every entry of tag-examples.yaml through its probe (-examples, 3.6). It returns the counts per
// section and list, and "<section> <valid|invalid> entry <index>" for each entry that disagrees, in file order.
func (p *probes) examples(ex *TagExamples) ([5][2]int, []string) {
	var counts [5][2]int
	var disagree []string
	check := func(section, li int, results []bool) {
		counts[section][li] = len(results)
		for i, got := range results {
			if got != (li == 0) {
				disagree = append(disagree,
					fmt.Sprintf("%s %s entry %d", exampleSections[section], exampleLists[li], i))
			}
		}
	}
	for li := range exampleLists {
		var r []bool
		for _, e := range ex.Tags[li] {
			r = append(r, p.tagValue(e.Key, e.Value))
		}
		check(0, li, r)
	}
	for li := range exampleLists {
		var r []bool
		for _, e := range ex.Names[li] {
			r = append(r, p.name(e.Type, e.Name, "").Check == namePass)
		}
		check(1, li, r)
	}
	for li := range exampleLists {
		var r []bool
		for _, e := range ex.Descriptions[li] {
			r = append(r, p.description(e))
		}
		check(2, li, r)
	}
	for li := range exampleLists {
		var r []bool
		for _, e := range ex.Metadata[li] {
			r = append(r, p.metadata(e))
		}
		check(3, li, r)
	}
	for li := range exampleLists {
		var r []bool
		for _, e := range ex.FallbackNames[li] {
			r = append(r, p.fallbackName(e.Type, e.Name, e.Site, e.Stack))
		}
		check(4, li, r)
	}
	return counts, disagree
}
