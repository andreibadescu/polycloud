package plancheck

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// maxPlanBytes is the largest plan JSON plan-check reads (3.3, C9), a variable so tests can lower it.
var maxPlanBytes int64 = 64 << 20

// maxModuleDepth is the deepest module nesting the configuration walk and prior_state's child_modules follow (3.7).
const maxModuleDepth = 32

// The reasons of plan input errors (3.10): a closed list.
const (
	planUnexpectedType = "unexpected type"
	planMissing        = "is missing"
	planUnsupported    = "unsupported version"
	planNotModuleAddr  = "not a module address"
	planNoConfig       = "has no configuration resource"
	planTooDeep        = "modules nested deeper than 32"
)

// planError is "plan: <field path>: <plan reason>". The field path holds only fixed field names, attribute names
// from the registry and indexes: a key of a map from the plan (a module call's name, a provider configuration's key,
// a tag key) is never part of it (3.7).
func planError(fieldPath, reason string) error {
	return &inputError{"plan: " + fieldPath + ": " + reason}
}

// Resource modes.
const (
	modeManaged = "managed"
	modeData    = "data"
)

// formatVersion is the plan format's major version 1: minor versions only add fields [TF1].
var formatVersion = regexp.MustCompile(`^1\.[0-9]+$`)

// validActions are the action lists Terraform writes [TF2]: anything else is an action finding (3.7).
var validActions = map[string]bool{
	"no-op": true, "create": true, "read": true, "update": true, "delete": true, "forget": true,
	"delete,create": true, "create,delete": true, "create,forget": true, "forget,create": true,
}

// Plan is what plan-check reads of a plan's JSON (3.7). Nothing else of it, planned_values, the rest of prior_state
// and variables included, is ever read.
type Plan struct {
	Errored     bool
	Complete    bool
	Deferred    bool // deferred_changes or deferred_action_invocations is non-empty
	Invocations []Invocation
	Changes     []*Change
	// Providers are configuration.provider_config's entries by key, and ProviderKeys their keys in byte order.
	Providers    map[string]*ProviderConfig
	ProviderKeys []string
	// Modules are the root module and every module call, the root first, and Resources the configuration resources
	// of all of them.
	Modules      []*Module
	Resources    []*ConfigResource
	DataProjects []DataProject
}

// Invocation is an entry of action_invocations.
type Invocation struct{ Address, ProviderName string }

// ProviderConfig is an entry of configuration.provider_config. Expressions is nil when the entry has none: a
// provider a module requires or implies without a provider block [TF3].
type ProviderConfig struct {
	Key, FullName string
	Expressions   map[string]any
}

// configured reports whether arg is a key of the entry's expressions (3.8.3).
func (pc *ProviderConfig) configured(arg string) bool {
	_, ok := pc.Expressions[arg]
	return ok
}

// expression returns arg's expression, which must be an object, and whether arg is configured.
func (pc *ProviderConfig) expression(arg string) (map[string]any, bool, error) {
	v, ok := pc.Expressions[arg]
	if !ok {
		return nil, false, nil
	}
	e, isObj := v.(map[string]any)
	if !isObj {
		return nil, true, planError("configuration.provider_config.expressions."+arg, planUnexpectedType)
	}
	return e, true, nil
}

// Module is the root module or a module call in the configuration walk (3.7).
type Module struct {
	// Path is "" for the root, else module.<name> for each call down to this one, joined by ".".
	Path string
	// Dir is the module's directory relative to the repository: infra/<provider>/<stack> for the root, a call's local
	// source resolved from its caller's directory, or "" when the source isn't local or the caller's Dir is "".
	Dir string
	// SourceOK reports a call whose source starts with ./ or ../ and resolves under infra/ from a local caller.
	SourceOK  bool
	Depth     int
	Resources []*ConfigResource
}

// ConfigResource is a resource or data block in the configuration. Address is absolute: the module's path, a ".",
// then the address Terraform writes, which is relative to its module, or that address alone in the root module.
type ConfigResource struct {
	Address, Mode, Type, Name, ProviderConfigKey string
	Expressions                                  map[string]any
	Provisioners                                 []string // the provisioners' types
	Module                                       *Module
}

// configures reports whether arg is a key of the resource's expressions.
func (r *ConfigResource) configures(arg string) bool {
	_, ok := r.Expressions[arg]
	return ok
}

// Change is an entry of resource_changes. After, AfterUnknown, Before, ReplacePaths and Config are read only for a
// checked change.
type Change struct {
	Index                                 int
	Address, ModulePath, Mode, Type, Name string
	ProviderName                          string
	Actions                               []string
	ActionOK                              bool // the action list is one of validActions
	Checked                               bool // managed, and creates, updates or stays (3.7)
	After, AfterUnknown                   map[string]any
	Before                                any
	ReplacePaths                          [][]any // nil when replace_paths is absent; steps are strings or json.Number
	Config                                *ConfigResource
}

// path is the field path of a field under the change: path("change", "after", "tags").
func (ch *Change) path(fields ...string) string {
	return fmt.Sprintf("resource_changes[%d].%s", ch.Index, strings.Join(fields, "."))
}

// DataProject is a google_project data source in prior_state; a field is nil when null or absent.
type DataProject struct{ ProjectID, BillingAccount *string }

// attrState is what a checked change's planned value says of a top-level attribute.
type attrState int

const (
	attrAbsent  attrState = iota // a key of neither after nor after_unknown
	attrNull                     // null, or a key of after_unknown only without being unknown
	attrUnknown                  // after_unknown holds true at it, or an object or array holding true
	attrKnown                    // in after, not null and not unknown
)

// attr reads the top-level attribute name of a checked change.
func (ch *Change) attr(name string) (attrState, any, error) {
	au, inUnknown := ch.AfterUnknown[name]
	if inUnknown {
		unknown, ok := containsTrue(au)
		if !ok {
			return attrAbsent, nil, planError(ch.path("change", "after_unknown", name), planUnexpectedType)
		}
		if unknown {
			return attrUnknown, nil, nil
		}
	}
	v, inAfter := ch.After[name]
	switch {
	case !inAfter && !inUnknown:
		return attrAbsent, nil, nil
	case v == nil:
		return attrNull, nil, nil
	}
	return attrKnown, v, nil
}

// attrString reads a top-level attribute that must be a string when known.
func (ch *Change) attrString(name string) (attrState, string, error) {
	st, v, err := ch.attr(name)
	if err != nil || st != attrKnown {
		return st, "", err
	}
	s, ok := v.(string)
	if !ok {
		return st, "", planError(ch.path("change", "after", name), planUnexpectedType)
	}
	return st, s, nil
}

// containsTrue reports whether v, a value of after_unknown, is true or an object or array holding true at any depth
// [TF1]. ok is false when v holds anything but booleans, objects and arrays.
func containsTrue(v any) (unknown, ok bool) {
	switch t := v.(type) {
	case bool:
		return t, true
	case map[string]any:
		for _, e := range t {
			u, ok := containsTrue(e)
			if !ok {
				return false, false
			}
			unknown = unknown || u
		}
		return unknown, true
	case []any:
		for _, e := range t {
			u, ok := containsTrue(e)
			if !ok {
				return false, false
			}
			unknown = unknown || u
		}
		return unknown, true
	}
	return false, false
}

// moduleAddress parses a resource change's module_address, module.<name> optionally followed by [<number>] or
// ["<string>"] with \" and \\ escapes, joined by ".", and returns it without instance keys (3.7).
func moduleAddress(s string) (string, bool) {
	if s == "" {
		return "", true
	}
	var parts []string
	for {
		rest, ok := strings.CutPrefix(s, "module.")
		if !ok {
			return "", false
		}
		n := identifierLen(rest)
		if n == 0 {
			return "", false
		}
		parts = append(parts, "module."+rest[:n])
		rest = rest[n:]
		if strings.HasPrefix(rest, "[") {
			if rest, ok = cutInstanceKey(rest); !ok {
				return "", false
			}
		}
		if rest == "" {
			return strings.Join(parts, "."), true
		}
		if s, ok = strings.CutPrefix(rest, "."); !ok {
			return "", false
		}
	}
}

// cutInstanceKey removes a leading [<number>] or ["<string>"] from s.
func cutInstanceKey(s string) (string, bool) {
	if strings.HasPrefix(s, `["`) {
		for i := 2; i < len(s); i++ {
			switch s[i] {
			case '\\':
				if i+1 >= len(s) || s[i+1] != '"' && s[i+1] != '\\' {
					return "", false
				}
				i++
			case '"':
				if i+1 < len(s) && s[i+1] == ']' {
					return s[i+2:], true
				}
				return "", false
			}
		}
		return "", false
	}
	j := 1
	for j < len(s) && s[j] >= '0' && s[j] <= '9' {
		j++
	}
	if j == 1 || j >= len(s) || s[j] != ']' {
		return "", false
	}
	return s[j+1:], true
}

// identifierLen is the length of the Terraform identifier [A-Za-z_][A-Za-z0-9_-]* at the start of s, or 0.
func identifierLen(s string) int {
	if s == "" || !(isLetter(s[0]) || s[0] == '_') {
		return 0
	}
	n := 1
	for n < len(s) && (isKeyByte(s[n])) {
		n++
	}
	return n
}

// isIdentifier reports a whole Terraform identifier, the form of a module call's name.
func isIdentifier(s string) bool { return s != "" && identifierLen(s) == len(s) }

// loadPlan reads the plan JSON at file, as given on the command line, for the stack <provider>/<stack>.
func loadPlan(file, stack string) (*Plan, error) {
	data, err := readFile(file, file, maxPlanBytes)
	if err != nil {
		return nil, err
	}
	top, err := decodeJSONObject(file, data)
	if err != nil {
		return nil, err
	}
	return parsePlan(top, "infra/"+stack)
}

// decodeJSONObject decodes exactly one JSON object with nothing but white space after it. A syntax error gives only
// its byte offset, never Go's message, which quotes the input (3.10).
func decodeJSONObject(file string, data []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		offset := int64(len(data))
		var syntax *json.SyntaxError
		switch {
		case errors.As(err, &syntax):
			offset = syntax.Offset
		case !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF):
			offset = dec.InputOffset()
		}
		return nil, fileError(file, fmt.Sprintf("not valid JSON at byte %d", offset))
	}
	if len(bytes.TrimLeft(data[dec.InputOffset():], " \t\r\n")) > 0 {
		return nil, fileError(file, "holds data after the JSON value")
	}
	obj, ok := v.(map[string]any)
	if !ok {
		return nil, fileError(file, "is not a JSON object")
	}
	return obj, nil
}

// jsonField is the typed access to one field of a JSON object: every read checks the field's JSON type (3.7).
type jsonField struct {
	v       any
	present bool
	path    string
}

// field returns the field key of o, whose own path is parent.
func field(o map[string]any, parent, key string) jsonField {
	v, ok := o[key]
	p := key
	if parent != "" {
		p = parent + "." + key
	}
	return jsonField{v, ok, p}
}

func (f jsonField) typeError() error { return planError(f.path, planUnexpectedType) }

// str is a string field: "" when absent and not required.
func (f jsonField) str(required bool) (string, error) {
	if !f.present {
		if required {
			return "", planError(f.path, planMissing)
		}
		return "", nil
	}
	s, ok := f.v.(string)
	if !ok {
		return "", f.typeError()
	}
	return s, nil
}

// boolean is a boolean field: def when absent.
func (f jsonField) boolean(def bool) (bool, error) {
	if !f.present {
		return def, nil
	}
	b, ok := f.v.(bool)
	if !ok {
		return false, f.typeError()
	}
	return b, nil
}

// object is an object field: nil when absent and not required.
func (f jsonField) object(required bool) (map[string]any, error) {
	if !f.present {
		if required {
			return nil, planError(f.path, planMissing)
		}
		return nil, nil
	}
	o, ok := f.v.(map[string]any)
	if !ok {
		return nil, f.typeError()
	}
	return o, nil
}

// array is an array field: nil when absent and not required.
func (f jsonField) array(required bool) ([]any, error) {
	if !f.present {
		if required {
			return nil, planError(f.path, planMissing)
		}
		return nil, nil
	}
	a, ok := f.v.([]any)
	if !ok {
		return nil, f.typeError()
	}
	return a, nil
}

// objects is an array field whose items must be objects, with each item's path.
func (f jsonField) objects(required bool) ([]map[string]any, []string, error) {
	a, err := f.array(required)
	if err != nil {
		return nil, nil, err
	}
	out := make([]map[string]any, len(a))
	paths := make([]string, len(a))
	for i, item := range a {
		paths[i] = fmt.Sprintf("%s[%d]", f.path, i)
		o, ok := item.(map[string]any)
		if !ok {
			return nil, nil, planError(paths[i], planUnexpectedType)
		}
		out[i] = o
	}
	return out, paths, nil
}

// parsePlan reads the decoded plan; rootDir is the root module's directory, infra/<provider>/<stack>.
func parsePlan(top map[string]any, rootDir string) (*Plan, error) {
	p := &Plan{Providers: map[string]*ProviderConfig{}}
	version, err := field(top, "", "format_version").str(true)
	if err != nil {
		return nil, err
	}
	if !formatVersion.MatchString(version) {
		return nil, planError("format_version", planUnsupported)
	}
	if p.Errored, err = field(top, "", "errored").boolean(false); err != nil {
		return nil, err
	}
	if p.Complete, err = field(top, "", "complete").boolean(true); err != nil {
		return nil, err
	}
	for _, key := range []string{"deferred_changes", "deferred_action_invocations"} {
		a, err := field(top, "", key).array(false)
		if err != nil {
			return nil, err
		}
		p.Deferred = p.Deferred || len(a) > 0
	}
	invocations, paths, err := field(top, "", "action_invocations").objects(false)
	if err != nil {
		return nil, err
	}
	for i, inv := range invocations {
		var in Invocation
		if in.Address, err = field(inv, paths[i], "address").str(true); err != nil {
			return nil, err
		}
		if in.ProviderName, err = field(inv, paths[i], "provider_name").str(false); err != nil {
			return nil, err
		}
		p.Invocations = append(p.Invocations, in)
	}
	config, err := field(top, "", "configuration").object(true)
	if err != nil {
		return nil, err
	}
	if err := p.readProviderConfigs(config); err != nil {
		return nil, err
	}
	root, err := field(config, "configuration", "root_module").object(false)
	if err != nil {
		return nil, err
	}
	rootModule := &Module{Dir: rootDir, SourceOK: true}
	if err := p.walk(root, rootModule, "configuration.root_module"); err != nil {
		return nil, err
	}
	if err := p.readChanges(top); err != nil {
		return nil, err
	}
	if err := p.readPriorState(top); err != nil {
		return nil, err
	}
	return p, nil
}

// readProviderConfigs reads configuration.provider_config.
func (p *Plan) readProviderConfigs(config map[string]any) error {
	pcs, err := field(config, "configuration", "provider_config").object(false)
	if err != nil {
		return err
	}
	const path = "configuration.provider_config"
	for key, v := range pcs {
		entry, ok := v.(map[string]any)
		if !ok {
			return planError(path, planUnexpectedType)
		}
		pc := &ProviderConfig{Key: key}
		if pc.FullName, err = field(entry, path, "full_name").str(false); err != nil {
			return err
		}
		if pc.Expressions, err = field(entry, path, "expressions").object(false); err != nil {
			return err
		}
		p.Providers[key] = pc
		p.ProviderKeys = append(p.ProviderKeys, key)
	}
	sort.Strings(p.ProviderKeys)
	return nil
}

// walk reads a module of the configuration and, recursively, its module calls. fieldPath drops module call names.
func (p *Plan) walk(m map[string]any, mod *Module, fieldPath string) error {
	p.Modules = append(p.Modules, mod)
	resources, paths, err := field(m, fieldPath, "resources").objects(false)
	if err != nil {
		return err
	}
	for i, r := range resources {
		cr, err := readConfigResource(r, paths[i], mod)
		if err != nil {
			return err
		}
		mod.Resources = append(mod.Resources, cr)
		p.Resources = append(p.Resources, cr)
	}
	calls, err := field(m, fieldPath, "module_calls").object(false)
	if err != nil {
		return err
	}
	callsPath := fieldPath + ".module_calls"
	names := make([]string, 0, len(calls))
	for name := range calls {
		if !isIdentifier(name) {
			return planError(callsPath, planNotModuleAddr)
		}
		names = append(names, name)
	}
	sort.Strings(names)
	if len(names) > 0 && mod.Depth >= maxModuleDepth {
		return planError(callsPath, planTooDeep)
	}
	for _, name := range names {
		call, ok := calls[name].(map[string]any)
		if !ok {
			return planError(callsPath, planUnexpectedType)
		}
		source, err := field(call, callsPath, "source").str(false)
		if err != nil {
			return err
		}
		child := &Module{Path: joinModulePath(mod.Path, "module."+name), Depth: mod.Depth + 1}
		child.Dir, child.SourceOK = resolveSource(mod.Dir, source)
		body, err := field(call, callsPath, "module").object(false)
		if err != nil {
			return err
		}
		if err := p.walk(body, child, callsPath+".module"); err != nil {
			return err
		}
	}
	return nil
}

func joinModulePath(parent, call string) string {
	if parent == "" {
		return call
	}
	return parent + "." + call
}

// resolveSource resolves a module call's source from its caller's directory. It returns the call's directory, ""
// when the source isn't local or the caller's directory is unknown, and whether the source starts with ./ or ../
// and resolves under infra/ (3.8.1).
func resolveSource(callerDir, source string) (string, bool) {
	if callerDir == "" || !strings.HasPrefix(source, "./") && !strings.HasPrefix(source, "../") {
		return "", false
	}
	dir := filepath.ToSlash(filepath.Clean(filepath.Join(filepath.FromSlash(callerDir), filepath.FromSlash(source))))
	return dir, strings.HasPrefix(dir, "infra/")
}

// readConfigResource reads one entry of a module's resources.
func readConfigResource(r map[string]any, path string, mod *Module) (*ConfigResource, error) {
	cr := &ConfigResource{Module: mod}
	var err error
	for _, f := range []struct {
		key string
		to  *string
	}{{"address", &cr.Address}, {"mode", &cr.Mode}, {"type", &cr.Type}, {"name", &cr.Name}} {
		if *f.to, err = field(r, path, f.key).str(true); err != nil {
			return nil, err
		}
	}
	if mod.Path != "" {
		cr.Address = mod.Path + "." + cr.Address
	}
	if cr.ProviderConfigKey, err = field(r, path, "provider_config_key").str(false); err != nil {
		return nil, err
	}
	if cr.Expressions, err = field(r, path, "expressions").object(false); err != nil {
		return nil, err
	}
	provisioners, paths, err := field(r, path, "provisioners").objects(false)
	if err != nil {
		return nil, err
	}
	for i, pv := range provisioners {
		t, err := field(pv, paths[i], "type").str(false)
		if err != nil {
			return nil, err
		}
		cr.Provisioners = append(cr.Provisioners, t)
	}
	return cr, nil
}

// readChanges reads resource_changes, and for each checked change its planned values and configuration resource.
func (p *Plan) readChanges(top map[string]any) error {
	changes, paths, err := field(top, "", "resource_changes").objects(false)
	if err != nil {
		return err
	}
	for i, c := range changes {
		ch := &Change{Index: i}
		path := paths[i]
		for _, f := range []struct {
			key string
			to  *string
		}{{"address", &ch.Address}, {"mode", &ch.Mode}, {"type", &ch.Type}, {"name", &ch.Name},
			{"provider_name", &ch.ProviderName}} {
			if *f.to, err = field(c, path, f.key).str(true); err != nil {
				return err
			}
		}
		moduleAddr, err := field(c, path, "module_address").str(false)
		if err != nil {
			return err
		}
		var ok bool
		if ch.ModulePath, ok = moduleAddress(moduleAddr); !ok {
			return planError(path+".module_address", planNotModuleAddr)
		}
		change, err := field(c, path, "change").object(true)
		if err != nil {
			return err
		}
		actions, err := field(change, path+".change", "actions").array(true)
		if err != nil {
			return err
		}
		for _, a := range actions {
			s, ok := a.(string)
			if !ok {
				return planError(path+".change.actions", planUnexpectedType)
			}
			ch.Actions = append(ch.Actions, s)
		}
		joined := strings.Join(ch.Actions, ",")
		ch.ActionOK = validActions[joined]
		ch.Checked = ch.Mode == modeManaged && ch.ActionOK &&
			(joined == "no-op" || strings.Contains(joined, "create") || joined == "update")
		if ch.Checked {
			if err := p.readChecked(ch, change, path+".change"); err != nil {
				return err
			}
		}
		p.Changes = append(p.Changes, ch)
	}
	return nil
}

// readChecked reads a checked change's planned values and finds its configuration resource (3.7).
func (p *Plan) readChecked(ch *Change, change map[string]any, path string) error {
	var err error
	after := field(change, path, "after")
	if ch.After, err = after.object(true); err != nil {
		return err
	}
	if ch.AfterUnknown, err = field(change, path, "after_unknown").object(false); err != nil {
		return err
	}
	ch.Before = change["before"]
	replace := field(change, path, "replace_paths")
	paths, err := replace.array(false)
	if err != nil {
		return err
	}
	if replace.present {
		ch.ReplacePaths = [][]any{}
	}
	for _, rp := range paths {
		steps, ok := rp.([]any)
		if !ok {
			return replace.typeError()
		}
		for _, s := range steps {
			switch s.(type) {
			case string, json.Number:
			default:
				return replace.typeError()
			}
		}
		ch.ReplacePaths = append(ch.ReplacePaths, steps)
	}
	for _, m := range p.Modules {
		if m.Path != ch.ModulePath {
			continue
		}
		for _, r := range m.Resources {
			if r.Mode == ch.Mode && r.Type == ch.Type && r.Name == ch.Name {
				ch.Config = r
				return nil
			}
		}
	}
	return planError(fmt.Sprintf("resource_changes[%d]", ch.Index), planNoConfig)
}

// readPriorState reads the google_project data sources of prior_state, which Terraform reads during the plan
// [TF12]: of the resources of values.root_module and its child_modules, only mode and type, and of those data
// sources only values.project_id and values.billing_account (3.7, 3.8.3).
func (p *Plan) readPriorState(top map[string]any) error {
	prior, err := field(top, "", "prior_state").object(false)
	if err != nil || prior == nil {
		return err
	}
	values, err := field(prior, "prior_state", "values").object(false)
	if err != nil || values == nil {
		return err
	}
	root, err := field(values, "prior_state.values", "root_module").object(false)
	if err != nil || root == nil {
		return err
	}
	return p.readStateModule(root, "prior_state.values.root_module", 0)
}

func (p *Plan) readStateModule(m map[string]any, path string, depth int) error {
	resources, paths, err := field(m, path, "resources").objects(false)
	if err != nil {
		return err
	}
	for i, r := range resources {
		mode, err := field(r, paths[i], "mode").str(false)
		if err != nil {
			return err
		}
		t, err := field(r, paths[i], "type").str(false)
		if err != nil {
			return err
		}
		if mode != modeData || t != "google_project" {
			continue
		}
		values, err := field(r, paths[i], "values").object(false)
		if err != nil {
			return err
		}
		var dp DataProject
		for _, f := range []struct {
			key string
			to  **string
		}{{attrProjectID, &dp.ProjectID}, {attrBillingAccount, &dp.BillingAccount}} {
			v := field(values, paths[i]+".values", f.key)
			if v.present && v.v != nil {
				s, err := v.str(false)
				if err != nil {
					return err
				}
				*f.to = &s
			}
		}
		p.DataProjects = append(p.DataProjects, dp)
	}
	children, childPaths, err := field(m, path, "child_modules").objects(false)
	if err != nil {
		return err
	}
	for i, c := range children {
		if depth >= maxModuleDepth {
			return planError(childPaths[i], planTooDeep)
		}
		if err := p.readStateModule(c, childPaths[i], depth+1); err != nil {
			return err
		}
	}
	return nil
}

// checkedCount is the number of checked changes, for the success line (3.10).
func (p *Plan) checkedCount() int {
	n := 0
	for _, ch := range p.Changes {
		if ch.Checked {
			n++
		}
	}
	return n
}
