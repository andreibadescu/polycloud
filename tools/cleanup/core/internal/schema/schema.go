// Package schema checks documents against JSON Schemas of the Polycloud profile (docs/plans/naming-tags.md 3.4), in
// Go: the same keywords, the same refusal of any schema outside the profile, the same depth limit of four levels and
// the same error strings, de-duplicated and sorted in byte order (docs/plans/cleanup-core.md 3.6). It mirrors
// infra/modules/naming/schema-check/main.tf expression by expression, and its tests run naming-tags' own corpus, so
// the Go and Terraform checkers agree.
package schema

import (
	"math/big"
	"regexp"
	"sort"
	"strconv"
	"sync"
)

// Draft is the only $schema the profile allows.
const Draft = "https://json-schema.org/draft/2020-12/schema"

// maxDepth is the number of levels below the root that documents and schemas may nest.
const maxDepth = 4

func set(words ...string) map[string]bool {
	m := make(map[string]bool, len(words))
	for _, w := range words {
		m[w] = true
	}
	return m
}

var (
	nodeKeywords   = set("type", "title", "description", "$comment")
	rootKeywords   = set("$schema", "$id")
	stringKeywords = set("$id", "title", "description", "$comment")
	countKeywords  = set("minProperties", "minItems", "maxItems", "minLength", "maxLength")
	typeKeywords   = map[string]map[string]bool{
		"object":  set("properties", "required", "additionalProperties", "propertyNames", "minProperties", "allOf"),
		"array":   set("items", "minItems", "maxItems", "uniqueItems"),
		"string":  set("pattern", "enum", "const", "minLength", "maxLength"),
		"integer": set("minimum", "maximum", "enum", "const"),
		"boolean": set("const"),
	}
	leafKeywords = []string{"const", "enum", "pattern"}
	viaKinds     = map[string]string{"items": "array", "additionalProperties": "object"}
)

// snode is a schema node, by its JSON Pointer over the schema document.
type snode struct {
	ptr  string
	node any
}

// Schema is a schema of the profile, ready to check documents. A schema outside the profile still checks
// documents, and every result then holds its profile errors, as the Terraform module's does.
type Schema struct {
	nodes   map[string]snode // by schema path: "#", then the quoted name of each properties step, or "*"
	profile []string

	mu  sync.Mutex
	res map[string]*regexp.Regexp // nil for a pattern that doesn't compile
}

// New prepares a schema, given as generic values.
func New(root any) *Schema {
	s := &Schema{nodes: map[string]snode{}, res: map[string]*regexp.Regexp{}}
	errs := errSet{}
	s.flatten("#", "", root, 0, errs)
	s.nodeProfile(errs)
	s.condProfile(errs)
	s.profile = errs.sorted()
	return s
}

// ProfileErrors returns the schema's refusals by the profile (`schema <schema pointer> <keyword>`), sorted; none
// when the schema is inside the profile.
func (s *Schema) ProfileErrors() []string {
	return append([]string(nil), s.profile...)
}

// Validate checks a document, given as generic values, and returns its errors and the schema's profile errors,
// de-duplicated and sorted in byte order. A valid document of a valid schema gives none.
func (s *Schema) Validate(doc any) []string {
	errs := errSet{}
	for _, e := range s.profile {
		errs[e] = true
	}
	nodes := map[string]*dnode{}
	var order []*dnode
	s.walk(&dnode{id: "#", sp: "#", value: doc, kind: kind(doc)}, 0, nodes, &order, errs)
	for _, n := range order {
		s.check(n, nodes, errs)
	}
	return errs.sorted()
}

type errSet map[string]bool

func (e errSet) add(s string) { e[s] = true }

func (e errSet) sorted() []string {
	out := make([]string, 0, len(e))
	for s := range e {
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

// re compiles a pattern once, as Terraform's regex functions do (Go's RE2), or returns nil when it doesn't compile.
func (s *Schema) re(pattern string) *regexp.Regexp {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.res[pattern]
	if !ok {
		r, _ = regexp.Compile(pattern)
		s.res[pattern] = r
	}
	return r
}

// matches mirrors length(regexall(pattern, value)) > 0; ok is false when that would be an error.
func (s *Schema) matches(pattern any, value string) (matched, ok bool) {
	p, ok := tfString(pattern)
	if !ok {
		return false, false
	}
	r := s.re(p)
	if r == nil {
		return false, false
	}
	return r.MatchString(value), true
}

func (s *Schema) compiles(pattern any) bool {
	p, ok := pattern.(string)
	return ok && s.re(p) != nil
}

func enc(k string) string { return strconv.Quote(k) }

func pointer(ptr string) string {
	if ptr == "" {
		return "(root)"
	}
	return ptr
}

// stype is a schema node's type as text, or "".
func stype(node any) string {
	t, ok := get(node, "type")
	if !ok {
		return ""
	}
	s, _ := tfString(t)
	return s
}

// flatten records the schema's nodes, the root and everything reached through properties, items and
// additionalProperties, down to the depth limit; a node one level deeper is a depth error.
func (s *Schema) flatten(sp, ptr string, node any, depth int, errs errSet) {
	if depth > maxDepth {
		errs.add("schema " + ptr + " depth")
		return
	}
	s.nodes[sp] = snode{ptr, node}
	t, _ := get(node, "type")
	if t == "object" {
		if props, ok := get(node, "properties"); ok && kind(props) == "object" {
			ps, _ := pairs(props)
			for _, p := range ps {
				s.flatten(sp+enc(p.key), ptr+"/properties/"+p.key, p.val, depth+1, errs)
			}
		}
		if ap, ok := get(node, "additionalProperties"); ok && kind(ap) == "object" {
			s.flatten(sp+"*", ptr+"/additionalProperties", ap, depth+1, errs)
		}
	}
	if t == "array" {
		if items, ok := get(node, "items"); ok && kind(items) == "object" {
			s.flatten(sp+"*", ptr+"/items", items, depth+1, errs)
		}
	}
}

// nodeProfile checks each schema node's keywords against its type, and each value's form.
func (s *Schema) nodeProfile(errs errSet) {
	for sp, sn := range s.nodes {
		p := pointer(sn.ptr)
		m, ok := sn.node.(map[string]any)
		if !ok {
			errs.add("schema " + p + " type")
			continue
		}
		bad := func(kw string) { errs.add("schema " + p + " " + kw) }
		t := stype(m)
		for k, v := range m {
			if !nodeKeywords[k] && !(sp == "#" && rootKeywords[k]) && !typeKeywords[t][k] {
				bad(k)
			}
			if stringKeywords[k] && kind(v) != "string" {
				bad(k)
			}
			if countKeywords[k] && !nonNegativeInteger(v) {
				bad(k)
			}
		}
		if typeKeywords[t] == nil {
			bad("type")
		}
		if v, ok := m["$schema"]; ok && v != Draft {
			bad("$schema")
		}
		if v, ok := m["properties"]; ok && kind(v) != "object" {
			bad("properties")
		}
		if v, ok := m["required"]; ok && !distinctStrings(v) {
			bad("required")
		}
		ap, hasAP := m["additionalProperties"]
		apNode := hasAP && kind(ap) == "object"
		if t == "object" && !(hasAP && (ap == false || apNode)) {
			bad("additionalProperties")
		}
		if pn, ok := m["propertyNames"]; ok || t == "object" && apNode {
			pat, hasPat := get(pn, "pattern")
			if l, _ := length(pn); kind(pn) != "object" || l != 1 || !hasPat || !s.compiles(pat) {
				bad("propertyNames")
			}
		}
		if v, ok := m["allOf"]; ok && !allObjects(v) {
			bad("allOf")
		}
		if v, ok := m["items"]; ok && kind(v) != "object" {
			bad("items")
		}
		if v, ok := m["uniqueItems"]; ok && v != true {
			bad("uniqueItems")
		}
		if v, ok := m["pattern"]; ok && !s.compiles(v) {
			bad("pattern")
		}
		want := t
		if t == "integer" {
			want = "number"
		}
		fits := func(x any) bool { return kind(x) == want && (t != "integer" || integral(x)) }
		if v, ok := m["enum"]; ok {
			items, isArray := v.([]any)
			good := isArray && len(items) > 0
			for _, x := range items {
				good = good && fits(x)
			}
			if !good {
				bad("enum")
			}
		}
		if v, ok := m["const"]; ok && !fits(v) {
			bad("const")
		}
		for _, kw := range []string{"minimum", "maximum"} {
			if v, ok := m[kw]; ok && kind(v) != "number" {
				bad(kw)
			}
		}
	}
}

func distinctStrings(v any) bool {
	items, ok := v.([]any)
	if !ok {
		return false
	}
	seen := map[string]bool{}
	for _, x := range items {
		str, ok := x.(string)
		if !ok || seen[str] {
			return false
		}
		seen[str] = true
	}
	return true
}

func allObjects(v any) bool {
	items, ok := v.([]any)
	if !ok {
		return false
	}
	for _, x := range items {
		if kind(x) != "object" {
			return false
		}
	}
	return true
}

// part is one part of a conditional, with the keywords it may and must hold.
type part struct {
	ptr, owner, kw  string
	obj             any
	allowed, needed []string
}

// condProfile checks each conditional (an allOf item) against its own row of the profile.
func (s *Schema) condProfile(errs errSet) {
	var items, ifs, branches, ifEntries, entries, vias, viaEntries []part
	for _, sn := range s.nodes {
		allOf, ok := get(sn.node, "allOf")
		arr, isArray := allOf.([]any)
		if !ok || !isArray {
			continue
		}
		for i, c := range arr {
			if kind(c) != "object" {
				continue
			}
			ptr := sn.ptr + "/allOf/" + strconv.Itoa(i)
			items = append(items, part{ptr, ptr, "allOf", c, []string{"if", "then", "else"}, []string{"if"}})
			cps, _ := pairs(c)
			for _, cp := range cps {
				switch cp.key {
				case "if":
					ifs = append(ifs, part{ptr + "/if", ptr, "if", cp.val, []string{"properties", "required"}, []string{"properties", "required"}})
				case "then", "else":
					branches = append(branches, part{ptr + "/" + cp.key, ptr, cp.key, cp.val, []string{"required", "not", "properties"}, nil})
				}
			}
		}
	}
	for _, x := range ifs {
		props, _ := get(x.obj, "properties")
		ps, _ := pairs(props)
		for _, p := range ps {
			ifEntries = append(ifEntries, part{x.ptr + "/properties/" + p.key, x.ptr + "/properties", p.key, p.val, []string{"const"}, []string{"const"}})
		}
	}
	for _, b := range branches {
		props, _ := get(b.obj, "properties")
		ps, _ := pairs(props)
		for _, p := range ps {
			allowed := leafKeywords
			if has(p.val, "items") {
				allowed = []string{"items"}
			} else if has(p.val, "additionalProperties") {
				allowed = []string{"additionalProperties"}
			}
			entries = append(entries, part{b.ptr + "/properties/" + p.key, b.ptr + "/properties", p.key, p.val, allowed, nil})
		}
	}
	for _, e := range entries {
		for _, via := range []string{"additionalProperties", "items"} {
			v, ok := get(e.obj, via)
			if !ok {
				continue
			}
			allowed := []string{"pattern", "enum"}
			if has(v, "properties") {
				allowed = []string{"properties"}
			}
			vias = append(vias, part{e.ptr + "/" + via, e.ptr, via, v, allowed, nil})
		}
	}
	for _, v := range vias {
		props, _ := get(v.obj, "properties")
		ps, _ := pairs(props)
		for _, p := range ps {
			viaEntries = append(viaEntries, part{v.ptr + "/properties/" + p.key, v.ptr + "/properties", p.key, p.val, leafKeywords, nil})
		}
	}

	var all []part
	for _, group := range [][]part{items, ifs, branches, ifEntries, entries, vias, viaEntries} {
		all = append(all, group...)
	}
	for _, x := range all {
		m, ok := x.obj.(map[string]any)
		if !ok {
			errs.add("schema " + x.owner + " " + x.kw)
			continue
		}
		for k := range m {
			if !contains(x.allowed, k) {
				errs.add("schema " + x.ptr + " " + k)
			}
		}
		for _, k := range x.needed {
			if _, ok := m[k]; !ok {
				errs.add("schema " + x.ptr + " " + k)
			}
		}
	}

	for _, x := range ifs {
		if pv, ok := get(x.obj, "properties"); ok {
			if l, _ := length(pv); kind(pv) != "object" || l == 0 {
				errs.add("schema " + x.ptr + " properties")
			}
		}
		if rv, ok := get(x.obj, "required"); ok && !ifRequiredOK(x.obj, rv) {
			errs.add("schema " + x.ptr + " required")
		}
	}
	for _, x := range branches {
		if rv, ok := get(x.obj, "required"); ok {
			vs, ok := elems(rv)
			for _, v := range vs {
				ok = ok && kind(v) == "string"
			}
			if !ok {
				errs.add("schema " + x.ptr + " required")
			}
		}
		if nv, ok := get(x.obj, "not"); ok && !notOK(nv) {
			errs.add("schema " + x.ptr + " not")
		}
		if pv, ok := get(x.obj, "properties"); ok && kind(pv) != "object" {
			errs.add("schema " + x.ptr + " properties")
		}
	}

	var leaves []part
	for _, x := range entries {
		if !contains(x.allowed, "items") && !contains(x.allowed, "additionalProperties") {
			leaves = append(leaves, x)
		}
	}
	for _, x := range vias {
		if !contains(x.allowed, "properties") {
			leaves = append(leaves, x)
		}
	}
	leaves = append(leaves, viaEntries...)
	for _, x := range leaves {
		if ev, ok := get(x.obj, "enum"); ok {
			if l, _ := length(ev); kind(ev) != "array" || l == 0 {
				errs.add("schema " + x.ptr + " enum")
			}
		}
		if pv, ok := get(x.obj, "pattern"); ok && !s.compiles(pv) {
			errs.add("schema " + x.ptr + " pattern")
		}
	}
}

// ifRequiredOK: an if's required holds only strings, and every one of its properties.
func ifRequiredOK(obj, required any) bool {
	vs, ok := elems(required)
	if !ok {
		return false
	}
	names := map[string]bool{}
	for _, v := range vs {
		str, ok := v.(string)
		if !ok {
			return false
		}
		names[str] = true
	}
	props, _ := get(obj, "properties")
	ps, ok := pairs(props)
	if !ok {
		return false
	}
	for _, p := range ps {
		if !names[p.key] {
			return false
		}
	}
	return true
}

// notOK: a not is {"anyOf": [{"required": [<k>]}, …]} with at least one item.
func notOK(v any) bool {
	m, ok := v.(map[string]any)
	if !ok || len(m) != 1 {
		return false
	}
	anyOf, ok := m["anyOf"]
	if l, _ := length(anyOf); !ok || l == 0 {
		return false
	}
	rs, ok := elems(anyOf)
	if !ok {
		return false
	}
	for _, r := range rs {
		rm, ok := r.(map[string]any)
		if !ok || len(rm) != 1 {
			return false
		}
		req, _ := rm["required"].([]any)
		if len(req) != 1 || kind(req[0]) != "string" {
			return false
		}
	}
	return true
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// dnode is a document node: its ID (the quoted keys of its path), JSON Pointer, schema path, value and kind.
type dnode struct {
	id, ptr, sp string
	value       any
	kind        string
}

// walk records the document's nodes. A level's children are taken only from containers whose schema node exists
// and whose type matches, and only where the parent allows them: every array item, and a key in properties or one
// that an additionalProperties node takes, if it passes propertyNames. A node beyond the depth limit is a depth
// error.
func (s *Schema) walk(n *dnode, depth int, nodes map[string]*dnode, order *[]*dnode, errs errSet) {
	nodes[n.id] = n
	*order = append(*order, n)
	sn, ok := s.nodes[n.sp]
	if !ok || stype(sn.node) != n.kind || n.kind != "object" && n.kind != "array" {
		return
	}
	props := map[string]bool{}
	if pv, ok := get(sn.node, "properties"); ok && kind(pv) == "object" {
		for k := range pv.(map[string]any) {
			props[k] = true
		}
	}
	apv, _ := get(sn.node, "additionalProperties")
	apNode := kind(apv) == "object"
	pn, _ := get(sn.node, "propertyNames")
	pat, hasPat := get(pn, "pattern")
	if _, ok := tfString(pat); !ok {
		hasPat = false
	}
	cps, _ := pairs(n.value)
	for _, cp := range cps {
		sp := n.sp + "*"
		if n.kind == "object" {
			if props[cp.key] {
				sp = n.sp + enc(cp.key)
			}
			nameOK := true
			if hasPat {
				nameOK, _ = s.matches(pat, cp.key)
			}
			if !(props[cp.key] || apNode) || !nameOK {
				continue
			}
		}
		c := &dnode{id: n.id + enc(cp.key), ptr: n.ptr + "/" + cp.key, sp: sp, value: cp.val, kind: kind(cp.val)}
		if depth+1 > maxDepth {
			errs.add(c.ptr + " depth")
			continue
		}
		s.walk(c, depth+1, nodes, order, errs)
	}
}

// typeOK reports whether a document node has a schema node and passes its type check.
func (s *Schema) typeOK(n *dnode) bool {
	sn, ok := s.nodes[n.sp]
	if !ok {
		return false
	}
	t := stype(sn.node)
	return t == n.kind || t == "integer" && n.kind == "number" && integral(n.value)
}

func lessThan(a, b any) bool {
	x, ok1 := number(a)
	y, ok2 := number(b)
	return ok1 && ok2 && x.Cmp(y) < 0
}

func count(n int) *big.Rat { return new(big.Rat).SetInt64(int64(n)) }

func ratLess(x *big.Rat, b any) bool {
	y, ok := number(b)
	return ok && x.Cmp(y) < 0
}

func ratMore(x *big.Rat, b any) bool {
	y, ok := number(b)
	return ok && x.Cmp(y) > 0
}

// check applies a document node's own keywords and its schema node's conditionals.
func (s *Schema) check(n *dnode, nodes map[string]*dnode, errs errSet) {
	sn, ok := s.nodes[n.sp]
	if !ok {
		return
	}
	p := pointer(n.ptr)
	if !s.typeOK(n) {
		errs.add(p + " type")
		return
	}
	sch := sn.node
	t := stype(sch)
	bad := func(kw string) { errs.add(p + " " + kw) }
	kwv := func(kw string) any { v, _ := get(sch, kw); return v }

	switch t {
	case "object":
		if ratLess(count(len(n.value.(map[string]any))), kwv("minProperties")) {
			bad("minProperties")
		}
	case "array":
		l := len(n.value.([]any))
		if ratLess(count(l), kwv("minItems")) {
			bad("minItems")
		}
		if ratMore(count(l), kwv("maxItems")) {
			bad("maxItems")
		}
		if kwv("uniqueItems") == true {
			seen := map[string]bool{}
			for _, x := range n.value.([]any) {
				seen[canon(x)] = true
			}
			if len(seen) < l {
				bad("uniqueItems")
			}
		}
	case "string":
		str := n.value.(string)
		if pat, ok := get(sch, "pattern"); ok {
			if matched, ok := s.matches(pat, str); ok && !matched {
				bad("pattern")
			}
		}
		l, _ := length(str)
		if ratLess(count(l), kwv("minLength")) {
			bad("minLength")
		}
		if ratMore(count(l), kwv("maxLength")) {
			bad("maxLength")
		}
	case "integer":
		if lessThan(n.value, kwv("minimum")) {
			bad("minimum")
		}
		if lessThan(kwv("maximum"), n.value) {
			bad("maximum")
		}
	}
	if ev, ok := get(sch, "enum"); ok {
		if vs, ok := elems(ev); ok && !containsValue(vs, n.value) {
			bad("enum")
		}
	}
	if cv, ok := get(sch, "const"); ok && canon(cv) != canon(n.value) {
		bad("const")
	}
	if t != "object" {
		return
	}

	value := n.value.(map[string]any)
	if rv, ok := get(sch, "required"); ok {
		if ks, ok := stringsOf(rv); ok {
			for _, k := range ks {
				if _, ok := value[k]; !ok {
					bad("required " + k)
				}
			}
		}
	}
	props, _ := get(sch, "properties")
	pn, hasPN := get(sch, "propertyNames")
	pat, hasPat := get(pn, "pattern")
	for _, k := range sortedKeys(value) {
		if apv, ok := get(sch, "additionalProperties"); ok && apv == false && !(kind(props) == "object" && has(props, k)) {
			errs.add(n.ptr + "/" + k + " additionalProperties")
		}
		if hasPN && hasPat {
			if matched, ok := s.matches(pat, k); !ok || !matched {
				errs.add(n.ptr + "/" + k + " propertyNames")
			}
		}
	}

	allOf, _ := get(sch, "allOf")
	conds, _ := elems(allOf)
	for _, c := range conds {
		if kind(c) != "object" {
			continue
		}
		branch := "else"
		if ifHolds(c, value) {
			branch = "then"
		}
		b, ok := get(c, branch)
		if !ok {
			b = map[string]any{}
		}
		s.branch(n, p, value, b, nodes, errs)
	}
}

// ifHolds reports whether a conditional's if holds: every required property present, and every const matching where
// its property is present.
func ifHolds(c any, value map[string]any) bool {
	iv, ok := get(c, "if")
	if !ok {
		return false
	}
	rv, _ := get(iv, "required")
	ks, ok := stringsOf(rv)
	if !ok {
		return false
	}
	for _, k := range ks {
		if _, ok := value[k]; !ok {
			return false
		}
	}
	pv, _ := get(iv, "properties")
	ps, ok := pairs(pv)
	if !ok {
		return false
	}
	for _, p := range ps {
		v, present := value[p.key]
		if !present {
			continue
		}
		cv, ok := get(p.val, "const")
		if !ok || canon(v) != canon(cv) {
			return false
		}
	}
	return true
}

func containsValue(vs []any, v any) bool {
	c := canon(v)
	for _, x := range vs {
		if canon(x) == c {
			return true
		}
	}
	return false
}

// leaf is a const, enum or pattern rule a branch places on a document node.
type leaf struct {
	id, ptr string
	rule    any
}

// branch applies the then or else that holds: its required, its not, and the const, enum and pattern rules its
// properties place on document nodes, directly or through items or additionalProperties and their properties.
func (s *Schema) branch(n *dnode, p string, value map[string]any, b any, nodes map[string]*dnode, errs errSet) {
	if rv, ok := get(b, "required"); ok {
		if ks, ok := stringsOf(rv); ok {
			for _, k := range ks {
				if _, ok := value[k]; !ok {
					errs.add(p + " required " + k)
				}
			}
		}
	}
	nv, _ := get(b, "not")
	av, _ := get(nv, "anyOf")
	if rs, ok := elems(av); ok {
		var found []string
		good := true
		for _, r := range rs {
			rq, _ := get(r, "required")
			ks, ok := stringsOf(rq)
			if !ok {
				good = false
				break
			}
			for _, k := range ks {
				if _, ok := value[k]; ok {
					found = append(found, p+" not "+k)
				}
			}
		}
		if good {
			for _, f := range found {
				errs.add(f)
			}
		}
	}

	childKind := func(k string) string {
		c, ok := nodes[n.id+enc(k)]
		if !ok {
			return ""
		}
		if _, ok := s.nodes[c.sp]; !ok {
			return ""
		}
		return c.kind
	}
	var leaves []leaf
	bp, _ := get(b, "properties")
	bps, _ := pairs(bp)
	for _, bpe := range bps {
		k, e := bpe.key, bpe.val
		em, ok := e.(map[string]any)
		if !ok {
			continue
		}
		if !has(em, "items") && !has(em, "additionalProperties") {
			leaves = append(leaves, leaf{n.id + enc(k), n.ptr + "/" + k, e})
		}
		for _, via := range []string{"items", "additionalProperties"} {
			ve, ok := em[via]
			if !ok || childKind(k) != viaKinds[via] {
				continue
			}
			cps, _ := pairs(value[k])
			for _, cp := range cps {
				id, ptr := n.id+enc(k)+enc(cp.key), n.ptr+"/"+k+"/"+cp.key
				vp, _ := get(ve, "properties")
				vps, _ := pairs(vp)
				for _, vpe := range vps {
					leaves = append(leaves, leaf{id + enc(vpe.key), ptr + "/" + vpe.key, vpe.val})
				}
				if kind(ve) == "object" && !has(ve, "properties") {
					leaves = append(leaves, leaf{id, ptr, ve})
				}
			}
		}
	}
	for _, l := range leaves {
		d, ok := nodes[l.id]
		if !ok || !s.typeOK(d) {
			continue
		}
		if cv, ok := get(l.rule, "const"); ok && canon(d.value) != canon(cv) {
			errs.add(l.ptr + " const")
		}
		if ev, ok := get(l.rule, "enum"); ok {
			if vs, ok := elems(ev); ok && !containsValue(vs, d.value) {
				errs.add(l.ptr + " enum")
			}
		}
		if pv, ok := get(l.rule, "pattern"); ok && d.kind == "string" {
			if matched, ok := s.matches(pv, d.value.(string)); ok && !matched {
				errs.add(l.ptr + " pattern")
			}
		}
	}
}
