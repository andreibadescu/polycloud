package plancheck

import (
	"encoding/json"
	"strings"
	"time"
)

// The marking, class and expiry rules (3.8.4, 3.8.5).

// effectiveTagAttrs are, per family, the tag maps a type may have, in order: the first one the type has is its
// effective map, the one the provider applies (3.8.4). tags_all merges the provider's default tags into tags, and
// terraform_labels its default labels into labels [G1], so checking the effective map covers the configured one too,
// and naming-tags 3.11's key-set rule on tags, tags_all, labels and terraform_labels. GKE clusters keep their labels
// in resource_labels [G2].
var effectiveTagAttrs = map[string][]string{
	familyAWS:   {attrTagsAll, attrTags},
	familyAzure: {attrTags},
	familyGCP:   {attrTerraformLabels, attrLabels, attrResourceLabels},
}

// Marking keys and values the rules name (design 3.4; naming-tags 3.11).
const (
	tagStack   = "stack"
	tagSite    = "site"
	tagPackage = "package"
	tagSession = "session"
	tagExpires = "expires"
	// nameTag is the extra key AWS types carry, checked as a name by 3.8.6, and scopeTag the one every google_project
	// carries and no other type may.
	nameTag   = "Name"
	scopeTag  = "scope"
	scopeType = "google_project"
	// googPrefix starts the labels Google adds to effective_labels itself.
	googPrefix = "goog-"

	sessionPersistent = "persistent"
	expiresIdle       = "idle"
	classSession      = "session"
	// An expires value other than idle is expiresPrefix, then a UTC time in expiresLayout.
	expiresPrefix = "utc-"
	expiresLayout = "20060102-1504"
)

// marking is a marking of a checked change that could be read (an effective tag map, a decoded description or
// metadata), its attribute, and the pairs whose key the type allows and whose value passed the tag-value probe: the
// only values the class rules compare (3.8.5).
type marking struct {
	attr  string
	valid map[string]string
}

// markingRules are tags-missing, tags-unknown, tag-key, label-external, tag-value and marking-missing on a checked
// change's tag maps, description and metadata (3.8.4).
func markingRules(cx *checkContext, ch *Change, f *findings) error {
	_, err := cx.markings(ch, f)
	return err
}

// classRules compare a checked change's markings, and a fallback type's name, with the instance and the run record:
// stack-mismatch, site-mismatch, package-mismatch, session-mismatch, idle-in-session, expiry-in-persistent,
// expiry-record and expiry-cap (3.8.4, 3.8.5). They are class rules.
func classRules(cx *checkContext, ch *Change, f *findings) error {
	// markingRules has reported what the markings hold already; here they are only read.
	markings, err := cx.markings(ch, newFindings())
	if err != nil {
		return err
	}
	for _, m := range markings {
		cx.compareMarking(ch, m, f)
	}
	return cx.fallbackStack(ch, f)
}

// markings reads a checked change's markings, adds what 3.8.4 finds in them to f, and returns those that could be
// read.
func (cx *checkContext) markings(ch *Change, f *findings) ([]marking, error) {
	var out []marking
	add := func(m *marking, err error) error {
		if m != nil {
			out = append(out, *m)
		}
		return err
	}
	if attr := effectiveTagAttr(ch); attr != "" {
		if err := add(cx.tagMap(ch, attr, f)); err != nil {
			return nil, err
		}
	}
	if typeFamily(ch.Type) == familyGCP {
		if err := cx.labelExternal(ch, f); err != nil {
			return nil, err
		}
	}
	if descriptionTypes[ch.Type] {
		if err := add(cx.description(ch, f)); err != nil {
			return nil, err
		}
	}
	if metadataTypes[ch.Type] {
		if err := add(cx.metadata(ch, f)); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// has reports whether a checked change's type has a top-level attribute: a key of after or after_unknown (3.8.4).
func (ch *Change) has(name string) bool {
	_, inAfter := ch.After[name]
	_, inUnknown := ch.AfterUnknown[name]
	return inAfter || inUnknown
}

// effectiveTagAttr is a cloud type's effective tag map, or "" when the type has no tag map.
func effectiveTagAttr(ch *Change) string {
	for _, attr := range effectiveTagAttrs[typeFamily(ch.Type)] {
		if ch.has(attr) {
			return attr
		}
	}
	return ""
}

// stringMap reads a top-level attribute that must be a map of strings when known. Anything else is an input error
// whose path ends at the attribute, never at a key from the plan (3.7).
func (ch *Change) stringMap(name string) (attrState, map[string]string, error) {
	st, v, err := ch.attr(name)
	if err != nil || st != attrKnown {
		return st, nil, err
	}
	typeErr := planError(ch.path("change", "after", name), planUnexpectedType)
	o, ok := v.(map[string]any)
	if !ok {
		return st, nil, typeErr
	}
	m := make(map[string]string, len(o))
	for k, e := range o {
		s, ok := e.(string)
		if !ok {
			return st, nil, typeErr
		}
		m[k] = s
	}
	return st, m, nil
}

// tagMap checks an effective tag map: tags-unknown, tags-missing, tag-key and tag-value. Name isn't checked here but
// by 3.8.6.
func (cx *checkContext) tagMap(ch *Change, attr string, f *findings) (*marking, error) {
	st, tags, err := ch.stringMap(attr)
	if err != nil {
		return nil, err
	}
	if st == attrUnknown {
		f.add(ch.Address, reasonTagsUnknown(attr))
		return nil, nil
	}
	// A null map lacks every key.
	required := cx.c.rules.TagKeys
	if ch.Type == scopeType {
		required = append(append([]string{}, required...), scopeTag)
	}
	if missing := missingKeys(required, func(k string) bool { _, ok := tags[k]; return ok }); len(missing) > 0 {
		f.add(ch.Address, reasonTagsMissing(attr, missing))
	}
	m := &marking{attr: attr, valid: map[string]string{}}
	for k, v := range tags {
		switch {
		case !cx.tagKeyAllowed(ch.Type, k):
			f.add(ch.Address, cx.tagKeyReason(attr, k))
		case k == nameTag:
			// 3.8.6 checks Name as a name.
		case !cx.probes.tagValue(k, v):
			f.add(ch.Address, reasonTagValue(attr, k))
		default:
			m.valid[k] = v
		}
	}
	return m, nil
}

// missingKeys are the keys of required, in order, that has reports absent.
func missingKeys(required []string, has func(string) bool) []string {
	var missing []string
	for _, k := range required {
		if !has(k) {
			missing = append(missing, k)
		}
	}
	return missing
}

// tagKeyAllowed reports a key of tag_keys, or an extra key allowed on type t (rules.yaml's extra_keys).
func (cx *checkContext) tagKeyAllowed(t, key string) bool {
	for _, k := range cx.c.rules.TagKeys {
		if k == key {
			return true
		}
	}
	return cx.c.rules.extraKeyAllowed(key, t)
}

// tagKeyReason is tag-key's reason for a key the type doesn't allow: Name and scope have their own.
func (cx *checkContext) tagKeyReason(attr, key string) reason {
	if _, extra := cx.c.rules.ExtraKeys[key]; extra {
		switch key {
		case nameTag:
			return reasonTagKeyName(attr)
		case scopeTag:
			return reasonTagKeyScope(attr)
		}
	}
	return reasonTagKeyOutside(attr)
}

// labelExternal is label-external: a known effective_labels may hold only the keys of terraform_labels and the
// goog- labels Google adds itself (naming-tags 3.11). An unknown terraform_labels is tags-unknown's finding.
func (cx *checkContext) labelExternal(ch *Change, f *findings) error {
	st, effective, err := ch.stringMap(attrEffectiveLabels)
	if err != nil || st != attrKnown {
		return err
	}
	cst, configured, err := ch.stringMap(attrTerraformLabels)
	if err != nil || cst == attrUnknown {
		return err
	}
	for k := range effective {
		if _, ok := configured[k]; !ok && !strings.HasPrefix(k, googPrefix) {
			f.add(ch.Address, reasonLabelExternal)
		}
	}
	return nil
}

// description checks a description type's description, decoded by the description pattern alone: tags-unknown,
// marking-missing and tag-value (3.8.4). The tag-set check of 3.6 isn't applied: tag-value checks each pair, and the
// class rules compare them with the instance.
func (cx *checkContext) description(ch *Change, f *findings) (*marking, error) {
	s, ok, err := cx.markingString(ch, attrDescription, f)
	if err != nil || !ok {
		return nil, err
	}
	pairs, ok := cx.probes.decodeDescription(s)
	if !ok {
		f.add(ch.Address, reasonMarkingEncoding(attrDescription))
		return nil, nil
	}
	return cx.checkPairs(ch, attrDescription, pairs, f), nil
}

// metadata checks a metadata type's metadata, a JSON string that must decode to an object holding the seven keys,
// checked like a tag map; other keys, null values included, are ignored (3.8.4). A key of the seven whose value isn't
// a string fails tag-value.
func (cx *checkContext) metadata(ch *Change, f *findings) (*marking, error) {
	s, ok, err := cx.markingString(ch, attrMetadata, f)
	if err != nil || !ok {
		return nil, err
	}
	obj, ok := jsonObject(s)
	if !ok {
		f.add(ch.Address, reasonMetadataNotObject)
		return nil, nil
	}
	pairs := map[string]string{}
	for _, k := range cx.c.rules.TagKeys {
		v, present := obj[k]
		if !present {
			continue
		}
		if str, isString := v.(string); isString {
			pairs[k] = str
		} else {
			f.add(ch.Address, reasonTagValue(attrMetadata, k))
		}
	}
	if missing := missingKeys(cx.c.rules.TagKeys, func(k string) bool { _, ok := obj[k]; return ok }); len(missing) > 0 {
		f.add(ch.Address, reasonTagsMissing(attrMetadata, missing))
	}
	return cx.checkPairs(ch, attrMetadata, pairs, f), nil
}

// markingString reads a description or metadata attribute, which must be a string when known. It reports
// tags-unknown when unknown and marking-missing when null, absent or empty, and returns the string and whether it is
// set.
func (cx *checkContext) markingString(ch *Change, attr string, f *findings) (string, bool, error) {
	st, s, err := ch.attrString(attr)
	if err != nil {
		return "", false, err
	}
	switch {
	case st == attrUnknown:
		f.add(ch.Address, reasonTagsUnknown(attr))
		return "", false, nil
	case st != attrKnown || s == "":
		f.add(ch.Address, reasonMarkingNotSet(attr))
		return "", false, nil
	}
	return s, true, nil
}

// checkPairs runs the tag-value probe on a decoded description's or metadata's pairs, and returns the marking with
// those that passed.
func (cx *checkContext) checkPairs(ch *Change, attr string, pairs map[string]string, f *findings) *marking {
	m := &marking{attr: attr, valid: map[string]string{}}
	for k, v := range pairs {
		if cx.probes.tagValue(k, v) {
			m.valid[k] = v
		} else {
			f.add(ch.Address, reasonTagValue(attr, k))
		}
	}
	return m
}

// jsonObject decodes s as exactly one JSON object with nothing but white space after it.
func jsonObject(s string) (map[string]any, bool) {
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	var v any
	if dec.Decode(&v) != nil || strings.TrimLeft(s[dec.InputOffset():], " \t\r\n") != "" {
		return nil, false
	}
	o, ok := v.(map[string]any)
	return o, ok
}

// compareMarking compares a marking's valid pairs with the instance, the stack's class and the run record (3.8.5).
// The rules never read the clock, so the tests don't age and a destroy plan at session end passes.
func (cx *checkContext) compareMarking(ch *Change, m marking, f *findings) {
	run, class := cx.run, cx.stack.Class
	inSession := class == classSession
	// One stack instance's state tracks the resource, so its stack tag names that instance (CON-5); a resource of
	// another instance or class in this plan is "mixed classes" (design 2.7).
	if v, ok := m.valid[tagStack]; ok && v != cx.instance {
		f.add(ch.Address, reasonStackMismatch(m.attr, cx.instance))
	}
	if v, ok := m.valid[tagSite]; ok && v != cx.site {
		f.add(ch.Address, reasonSiteMismatch(m.attr, cx.site))
	}
	// The instance rules have checked the record's package and id before any class rule runs (3.8.2).
	if v, ok := m.valid[tagPackage]; ok && run.Package != nil && v != *run.Package {
		f.add(ch.Address, reasonPackageMismatch(m.attr, *run.Package))
	}
	if v, ok := m.valid[tagSession]; ok {
		switch {
		case inSession && run.ID != nil && v != *run.ID:
			f.add(ch.Address, reasonSessionNotID(m.attr, *run.ID))
		case !inSession && v != sessionPersistent:
			f.add(ch.Address, reasonSessionNotPersistent(m.attr))
		}
	}
	if v, ok := m.valid[tagExpires]; ok {
		switch {
		case inSession && v == expiresIdle:
			// design 3.4, decision 0003: expires=idle only in bootstrap and baseline stacks.
			f.add(ch.Address, reasonIdleInSession(m.attr))
		case inSession:
			cx.compareExpiry(ch, m.attr, v, f)
		case v != expiresIdle:
			f.add(ch.Address, reasonExpiryInPersistent(m.attr, class))
		}
	}
}

// compareExpiry is expiry-record and expiry-cap for a session stack's utc- expiry, which passed the tag-value probe,
// so it is a real time. The instance rules have checked the record's times are RFC 3339 in UTC (3.8.2).
func (cx *checkContext) compareExpiry(ch *Change, attr, v string, f *findings) {
	expires, err := time.Parse(expiresLayout, strings.TrimPrefix(v, expiresPrefix))
	expiresAt, okExpiresAt := recordTime(cx.run.ExpiresAt)
	startedAt, okStarted := recordTime(cx.run.StartedAt)
	plannedEnd, okPlanned := recordTime(cx.run.PlannedEnd)
	if err != nil || !okExpiresAt || !okStarted || !okPlanned {
		return
	}
	// design 3.4: taken from the run record; design 5: fixed per session.
	if v != expiresPrefix+expiresAt.UTC().Format(expiresLayout) {
		f.add(ch.Address, reasonExpiryRecord(attr))
	}
	// design 2.7, naming-tags 3.9: no later than the planned end plus the margin, nor the start plus the cap.
	limit := plannedEnd.Add(time.Duration(cx.c.policy.MarginHours) * time.Hour)
	if byCap := startedAt.Add(time.Duration(cx.c.policy.CapHours) * time.Hour); byCap.Before(limit) {
		limit = byCap
	}
	if expires.After(limit) {
		f.add(ch.Address, reasonExpiryCap(attr))
	}
}

// recordTime parses a run record time the instance rules have checked.
func recordTime(s *string) (time.Time, bool) {
	if !utcTime(s) {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339, *s)
	return t, err == nil
}

// fallbackStack is stack-mismatch on a fallback type's name, through its registry attribute, once the name passes
// the name probe: it must decode to the instance (3.8.4, 3.8.5). A name that fails the probe, or isn't known, is
// 3.8.6's finding.
func (cx *checkContext) fallbackStack(ch *Change, f *findings) error {
	if rule, ok := cx.c.rules.Types[ch.Type]; !ok || rule.Form != "fallback" {
		return nil
	}
	attr := nameAttributes[ch.Type]
	st, name, err := ch.attrString(attr)
	if err != nil || st != attrKnown {
		return err
	}
	if res := cx.probes.name(ch.Type, name, ""); res.Check == namePass && res.Site+"-"+res.Stack != cx.instance {
		f.add(ch.Address, reasonFallbackStack(attr, cx.instance))
	}
	return nil
}
