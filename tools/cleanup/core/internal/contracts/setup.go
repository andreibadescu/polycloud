// Package contracts loads and checks the contracts the cleanup core reads at run time (docs/plans/cleanup-core.md
// 3.5 and 3.6). Every problem is one line, built from fixed texts, paths relative to --root, line and column numbers
// and cloud codes that passed PROVIDER, plus exactly these parts of a file's content (3.14):
//
//   - the YAML reader's error kinds, of which `reserved word <w>` repeats the word as the file writes it;
//   - the profile's error strings, which name schema pointers and the document's keys, including a key that failed
//     propertyNames or additionalProperties, so any key at all;
//   - in a cleanup contract's semantic problems, which run only once the schema passed, exclusion IDs (TOKEN) and
//     refusal types (TYPE).
//
// No value of a file appears otherwise. The files here are committed, so this is safe; a caller that runs the
// schema checker on adapter-supplied input must reduce its errors to fixed text before printing them.
package contracts

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/marking"
	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/schema"
	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/yamlsubset"
)

// The files the setup reads, relative to --root.
const (
	CostPolicyPath    = "contracts/cost-policy.yaml"
	RulesPath         = "infra/modules/naming/rules.yaml"
	SitesPath         = "contracts/sites.yaml"
	TenantsPath       = "contracts/tenants.yaml"
	CleanupSchemaPath = "contracts/cleanup.schema.json"
	RecordSchemaPath  = "contracts/inventory-record.schema.json"
)

// maxJSON is the largest schema file read, in bytes.
const maxJSON = 1 << 20

// Error is a setup problem: a usage or setup error of the command line (exit 2).
type Error struct{ msg string }

func (e *Error) Error() string { return e.msg }

func fail(rel, problem string) error { return &Error{rel + ": " + problem} }

// Policy is what the core reads from contracts/cost-policy.yaml.
type Policy struct {
	IdlePeriodDays   int // idle.period_days
	IdleWarningHours int // idle.warning_hours
	GracePeriodHours int // cleanup.grace_period_hours
}

// Site is a site of contracts/sites.yaml.
type Site struct {
	Provider string
	Slot     int
}

// Setup is everything the core reads and checks before any adapter call.
type Setup struct {
	Root          string // --root
	Policy        Policy
	Sites         map[string]Site
	Tenants       []string
	Marking       *marking.Checker
	CleanupSchema *schema.Schema
	RecordSchema  *schema.Schema
}

// LoadSetup reads and checks, under root, the cost policy, the naming rules, the sites, the tenants and the two
// schemas. It returns the first problem as an *Error.
func LoadSetup(root string) (*Setup, error) {
	s := &Setup{Root: root}
	if err := s.loadPolicy(); err != nil {
		return nil, err
	}
	mc, err := s.loadRules()
	if err != nil {
		return nil, err
	}
	if err := s.loadSites(); err != nil {
		return nil, err
	}
	if err := s.loadTenants(); err != nil {
		return nil, err
	}
	for code := range s.Sites {
		mc.Sites = append(mc.Sites, code)
	}
	mc.Tenants = s.Tenants
	s.Marking = marking.New(mc)
	if s.CleanupSchema, err = s.loadSchema(CleanupSchemaPath); err != nil {
		return nil, err
	}
	if s.RecordSchema, err = s.loadSchema(RecordSchemaPath); err != nil {
		return nil, err
	}
	return s, nil
}

// read reads a file under the root, at most max bytes and one more, so a larger file shows as too large.
func (s *Setup) read(rel string, max int64) ([]byte, error) {
	f, err := os.Open(filepath.Join(s.Root, filepath.FromSlash(rel)))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, max+1))
}

// loadYAML reads a file of the YAML subset; its problems are prefixed with prefix.
func (s *Setup) loadYAML(rel, prefix string) (*yamlsubset.Node, error) {
	data, err := s.read(rel, yamlsubset.MaxSize)
	if err != nil {
		return nil, &Error{prefix + "cannot read"}
	}
	n, err := yamlsubset.Parse(data)
	if err != nil {
		var ye *yamlsubset.Error
		if errors.As(err, &ye) {
			return nil, &Error{prefix + ye.Error()}
		}
		return nil, &Error{prefix + "file over 1 MiB"}
	}
	return n, nil
}

// integer returns the integer at key of n, if it is one.
func integer(n *yamlsubset.Node, key string) (int64, bool) {
	v := n.Get(key)
	if v == nil || v.Kind != yamlsubset.Int {
		return 0, false
	}
	return v.Int, true
}

func (s *Setup) loadPolicy() error {
	doc, err := s.loadYAML(CostPolicyPath, CostPolicyPath+": ")
	if err != nil {
		return err
	}
	period, ok := integer(doc.Get("idle"), "period_days")
	if !ok || period < 1 {
		return fail(CostPolicyPath, "idle.period_days is not an integer of at least 1")
	}
	warning, ok := integer(doc.Get("idle"), "warning_hours")
	if !ok || warning < 0 || warning >= period*24 {
		return fail(CostPolicyPath, "idle.warning_hours is not an integer from 0 to less than the idle period in hours")
	}
	grace, ok := integer(doc.Get("cleanup"), "grace_period_hours")
	if !ok || grace < 0 {
		return fail(CostPolicyPath, "cleanup.grace_period_hours is not an integer of at least 0")
	}
	s.Policy = Policy{IdlePeriodDays: int(period), IdleWarningHours: int(warning), GracePeriodHours: int(grace)}
	return nil
}

func (s *Setup) loadRules() (marking.Config, error) {
	var c marking.Config
	doc, err := s.loadYAML(RulesPath, RulesPath+": ")
	if err != nil {
		return c, err
	}
	patterns := map[string]**regexp.Regexp{
		"tag_value": &c.TagValue, "session_id": &c.SessionID, "expires": &c.Expires,
		"token": &c.Token, "qualifier": &c.Qualifier, "index": &c.Index,
	}
	for _, name := range []string{"tag_value", "session_id", "expires", "token", "qualifier", "index"} {
		n := doc.Get("patterns").Get(name)
		if n == nil || n.Kind != yamlsubset.Str {
			return c, fail(RulesPath, "patterns."+name+" is missing or does not compile")
		}
		r, err := regexp.Compile(n.Str)
		if err != nil {
			return c, fail(RulesPath, "patterns."+name+" is missing or does not compile")
		}
		*patterns[name] = r
	}
	keys := doc.Get("tag_keys")
	good := keys != nil && keys.Kind == yamlsubset.Seq && len(keys.Items) == len(marking.Keys)
	for i := 0; good && i < len(keys.Items); i++ {
		good = keys.Items[i].Kind == yamlsubset.Str && keys.Items[i].Str == marking.Keys[i]
	}
	if !good {
		return c, fail(RulesPath, "tag_keys is not "+strings.Join(marking.Keys, ", ")+", in that order")
	}
	prefix := doc.Get("description_prefix")
	if prefix == nil || prefix.Kind != yamlsubset.Str || prefix.Str == "" {
		return c, fail(RulesPath, "description_prefix is missing or empty")
	}
	c.DescriptionPrefix = prefix.Str
	max, ok := integer(doc.Get("limits"), "tag_value")
	if !ok || max < 1 {
		return c, fail(RulesPath, "limits.tag_value is not an integer of at least 1")
	}
	c.TagValueMax = int(max)
	return c, nil
}

func (s *Setup) loadSites() error {
	doc, err := s.loadYAML(SitesPath, SitesPath+": ")
	if err != nil {
		return err
	}
	sites := doc.Get("sites")
	if sites == nil || sites.Kind != yamlsubset.Map || len(sites.Keys) == 0 {
		return fail(SitesPath, "sites is missing or empty")
	}
	s.Sites = map[string]Site{}
	for _, code := range sites.Keys {
		n := sites.Fields[code]
		provider, slot := n.Get("provider"), n.Get("slot")
		if provider == nil || provider.Kind != yamlsubset.Str || slot == nil || slot.Kind != yamlsubset.Int {
			return &Error{SitesPath + ": line " + strconv.Itoa(n.Line) + ": a site without a string provider and an integer slot"}
		}
		s.Sites[code] = Site{Provider: provider.Str, Slot: int(slot.Int)}
	}
	return nil
}

func (s *Setup) loadTenants() error {
	doc, err := s.loadYAML(TenantsPath, TenantsPath+": ")
	if err != nil {
		return err
	}
	tenants := doc.Get("tenants")
	if tenants == nil || tenants.Kind != yamlsubset.Map || len(tenants.Keys) == 0 {
		return fail(TenantsPath, "tenants is missing or empty")
	}
	s.Tenants = append([]string(nil), tenants.Keys...)
	return nil
}

func (s *Setup) loadSchema(rel string) (*schema.Schema, error) {
	data, err := s.read(rel, maxJSON)
	if err != nil {
		return nil, fail(rel, "cannot read")
	}
	if len(data) > maxJSON {
		return nil, fail(rel, "file over 1 MiB")
	}
	v, err := schema.DecodeJSON(data)
	if err != nil {
		return nil, fail(rel, "not JSON")
	}
	sc := schema.New(v)
	if errs := sc.ProfileErrors(); len(errs) > 0 {
		return nil, fail(rel, strings.Join(errs, "; "))
	}
	return sc, nil
}
