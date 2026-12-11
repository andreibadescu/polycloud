package contracts

import (
	"regexp"
	"strings"

	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/yamlsubset"
)

// providerRe is PROVIDER, the form of a cloud code (docs/plans/cleanup-core.md 3.3).
var providerRe = regexp.MustCompile(`^[a-z][a-z0-9]{1,11}$`)

// Cleanup is a cloud's checked cleanup contract, contracts/cleanup-<cloud>.yaml.
type Cleanup struct {
	Provider      string
	DeleteEnabled bool            // the switch; absent means off
	BillableTypes map[string]bool // the types that may be deleted when unmarked
	Exclusions    []Exclusion
	Refusals      map[string]map[string]bool // type → error codes that mark an undeletable provider default
}

// Exclusion is one exclusion: a record of Type matches it when every matcher given holds.
type Exclusion struct {
	ID, Kind, Type string
	IDPattern      *regexp.Regexp // nil when absent
	NamePattern    *regexp.Regexp // nil when absent
	Attribute      string         // "" when absent; then none of the next three is set
	Equals         []string
	Pattern        *regexp.Regexp
	EqualsAccount  string // the identifier's key in contracts/accounts/<cloud>.yaml
	Account        string // its value there
}

// LoadCleanup reads and checks contracts/cleanup-<cloud>.yaml: the YAML subset, contracts/cleanup.schema.json, then
// the semantic checks of docs/plans/cleanup-core.md 3.5, reading contracts/accounts/<cloud>.yaml only when an
// exclusion names an identifier. Each problem is `contract cleanup-<cloud>.yaml: <problem>`; with any problem the
// contract is nil, and the cloud fails.
func (s *Setup) LoadCleanup(cloud string) (*Cleanup, []string) {
	if !providerRe.MatchString(cloud) {
		return nil, []string{"contract of a malformed cloud code"}
	}
	name := "cleanup-" + cloud + ".yaml"
	prefix := "contract " + name + ": "
	n, err := s.loadYAML("contracts/"+name, prefix)
	if err != nil {
		return nil, []string{err.Error()}
	}
	doc := n.Value()
	if errs := s.CleanupSchema.Validate(doc); len(errs) > 0 {
		out := make([]string, len(errs))
		for i, e := range errs {
			out[i] = prefix + e
		}
		return nil, out
	}
	c, problems := s.semantic(cloud, doc.(map[string]any))
	if len(problems) > 0 {
		for i, p := range problems {
			problems[i] = prefix + p
		}
		return nil, problems
	}
	return c, nil
}

// semantic applies the checks the profile can't express to a schema-valid contract.
func (s *Setup) semantic(cloud string, doc map[string]any) (*Cleanup, []string) {
	var problems []string
	seen := map[string]bool{}
	add := func(p string) {
		if !seen[p] {
			seen[p] = true
			problems = append(problems, p)
		}
	}
	if doc["provider"] != cloud {
		add("provider is not " + cloud)
	}
	c := &Cleanup{
		Provider:      cloud,
		DeleteEnabled: doc["delete_enabled"] == true,
		BillableTypes: map[string]bool{},
		Refusals:      map[string]map[string]bool{},
	}
	for _, t := range strs(doc["billable_types"]) {
		c.BillableTypes[t] = true
	}
	accounts := map[string]*yamlsubset.Node{}
	ids := map[string]bool{}
	exclusions, _ := doc["exclusions"].([]any)
	for _, item := range exclusions {
		x := item.(map[string]any)
		e := Exclusion{ID: str(x["id"]), Kind: str(x["kind"]), Type: str(x["type"])}
		bad := func(p string) { add("exclusion " + e.ID + ": " + p) }
		if ids[e.ID] {
			bad("duplicate id")
		}
		ids[e.ID] = true
		for _, key := range []string{"id_pattern", "name_pattern", "pattern"} {
			v, ok := x[key]
			if !ok {
				continue
			}
			p := str(v)
			if !strings.HasPrefix(p, "^") || !strings.HasSuffix(p, "$") {
				bad("pattern not anchored")
			}
			if strings.Contains(p, `\`) {
				bad("pattern holds a backslash")
			}
			r, err := regexp.Compile(p)
			if err != nil {
				bad("pattern does not compile")
			}
			switch key {
			case "id_pattern":
				e.IDPattern = r
			case "name_pattern":
				e.NamePattern = r
			default:
				e.Pattern = r
			}
		}
		matchers := 0
		for _, key := range []string{"equals", "pattern", "equals_account"} {
			if _, ok := x[key]; ok {
				matchers++
			}
		}
		_, hasAttribute := x["attribute"]
		switch {
		case hasAttribute && matchers == 0:
			bad("attribute without equals, pattern or equals_account")
		case hasAttribute && matchers > 1:
			bad("more than one of equals, pattern and equals_account")
		case !hasAttribute && matchers > 0:
			bad("equals, pattern or equals_account without attribute")
		}
		e.Attribute, e.Equals = str(x["attribute"]), strs(x["equals"])
		if key, ok := x["equals_account"]; ok {
			e.EqualsAccount = str(key)
			value, ok := s.account(cloud, e.EqualsAccount, accounts)
			if !ok {
				bad(e.EqualsAccount + " is missing or empty in contracts/accounts/" + cloud + ".yaml")
			}
			e.Account = value
		}
		c.Exclusions = append(c.Exclusions, e)
	}
	refusals, _ := doc["refusals"].([]any)
	for _, item := range refusals {
		r := item.(map[string]any)
		t := str(r["type"])
		if _, dup := c.Refusals[t]; dup {
			add("refusal " + t + ": duplicate type")
			continue
		}
		c.Refusals[t] = map[string]bool{}
		for _, code := range strs(r["codes"]) {
			c.Refusals[t][code] = true
		}
	}
	return c, problems
}

// account returns an identifier from contracts/accounts/<cloud>.yaml; ok is false when the file can't be read or
// parsed, or the value is missing, not a string or empty.
func (s *Setup) account(cloud, key string, cache map[string]*yamlsubset.Node) (string, bool) {
	n, read := cache[cloud]
	if !read {
		n, _ = s.loadYAML("contracts/accounts/"+cloud+".yaml", "")
		cache[cloud] = n
	}
	v := n.Get(key)
	if v == nil || v.Kind != yamlsubset.Str || v.Str == "" {
		return "", false
	}
	return v.Str, true
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

func strs(v any) []string {
	items, _ := v.([]any)
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, str(item))
	}
	return out
}
