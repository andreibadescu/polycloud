// Package marking decides whether a live resource is lab-marked (docs/plans/cleanup-core.md 3.7; naming-tags plan
// 3.11 and 3.12): the cleanup's copy of decision 0003's one parser, tested against contracts/tag-examples.yaml. Only
// the seven pairs count; every other key is ignored.
package marking

import (
	"regexp"
	"strings"
	"time"
)

// Keys are the seven mandatory keys, in the order of rules.yaml's tag_keys and of the description encoding.
var Keys = []string{"project", "session", "site", "tenant", "package", "stack", "expires"}

// Config holds what the check reads from infra/modules/naming/rules.yaml, contracts/sites.yaml and
// contracts/tenants.yaml.
type Config struct {
	TagValue, SessionID, Expires, Token, Qualifier, Index *regexp.Regexp // patterns
	TagValueMax                                           int            // limits.tag_value
	DescriptionPrefix                                     string
	Sites, Tenants                                        []string // the codes
}

// Checker checks markings.
type Checker struct {
	c           Config
	sites       map[string]bool
	tenants     map[string]bool
	description *regexp.Regexp
}

// New builds a checker. The description pattern is ^ + the quoted prefix + the seven keys, each as
// <key>=([a-z0-9-]+), joined by single spaces, + $.
func New(c Config) *Checker {
	k := &Checker{c: c, sites: map[string]bool{}, tenants: map[string]bool{}}
	for _, s := range c.Sites {
		k.sites[s] = true
	}
	for _, t := range c.Tenants {
		k.tenants[t] = true
	}
	parts := make([]string, len(Keys))
	for i, key := range Keys {
		parts[i] = regexp.QuoteMeta(key) + "=([a-z0-9-]+)"
	}
	k.description = regexp.MustCompile("^" + regexp.QuoteMeta(c.DescriptionPrefix) + strings.Join(parts, " ") + "$")
	return k
}

// Input is where a record's marking would be: its marking's source, pairs and text, and its name.
type Input struct {
	Source string            // tags, metadata, description, name or none
	Pairs  map[string]string // tags and metadata: every pair the adapter listed
	Text   string            // description: the whole field
	Name   string            // name: the record's name, for the fallback-name types
}

// Marking is a valid lab marking: the seven values. A marking decoded from a fallback name has only the session,
// site, stack and expiry: it is persistent, and its stack is <site>-<stack>.
type Marking struct {
	Project, Session, Site, Tenant, Package, Stack, Expires string
	FromName                                                bool
}

// Persistent reports whether the marking's expiry is idle.
func (m Marking) Persistent() bool { return m.Expires == "idle" }

// ExpiresAt returns the time of a utc- expiry; ok is false for idle.
func (m Marking) ExpiresAt() (time.Time, bool) {
	return expiryTime(m.Expires)
}

func expiryTime(v string) (time.Time, bool) {
	if len(v) != len("utc-20060102-1504") || !strings.HasPrefix(v, "utc-") {
		return time.Time{}, false
	}
	t, err := time.ParseInLocation("20060102-1504", v[4:], time.UTC)
	return t, err == nil
}

// Check returns the record's marking and whether it is lab-marked. A marking that fails any check is unmarked, which
// is how a malformed expiry is treated.
func (k *Checker) Check(in Input) (Marking, bool) {
	var values map[string]string
	switch in.Source {
	case "tags", "metadata":
		values = in.Pairs
	case "description":
		sub := k.description.FindStringSubmatch(in.Text)
		if sub == nil {
			return Marking{}, false
		}
		values = map[string]string{}
		for i, key := range Keys {
			values[key] = sub[i+1]
		}
	case "name":
		site, stack, ok := k.DecodeFallbackName(in.Name)
		if !ok {
			return Marking{}, false
		}
		return Marking{Session: "persistent", Site: site, Stack: site + "-" + stack, Expires: "idle", FromName: true}, true
	default:
		return Marking{}, false
	}
	for _, key := range Keys {
		v, ok := values[key]
		if !ok || !k.KeyValid(key, v) {
			return Marking{}, false
		}
	}
	m := Marking{
		Project: values["project"], Session: values["session"], Site: values["site"], Tenant: values["tenant"],
		Package: values["package"], Stack: values["stack"], Expires: values["expires"],
	}
	if !k.SetValid(m) {
		return Marking{}, false
	}
	return m, true
}

// KeyValid is the key check of one of the seven keys (naming-tags plan 3.12's tag probes); false for any other key.
func (k *Checker) KeyValid(key, v string) bool {
	if !k.c.TagValue.MatchString(v) || len(v) > k.c.TagValueMax {
		return false
	}
	switch key {
	case "project":
		return v == "polycloud"
	case "session":
		return v == "persistent" || k.SessionID(v)
	case "site":
		return k.sites[v]
	case "tenant":
		return k.tenants[v]
	case "package":
		return k.c.Token.MatchString(v)
	case "stack":
		return k.c.Token.MatchString(v) && (strings.HasPrefix(v, "k8s-") || k.startsWithSite(v))
	case "expires":
		return v == "idle" || k.c.Expires.MatchString(v) && validExpiry(v)
	}
	return false
}

func validExpiry(v string) bool {
	_, ok := expiryTime(v)
	return ok
}

// SetValid is the set check: the stack starts with <site>- or k8s-, and the session is persistent exactly when the
// expiry is idle.
func (k *Checker) SetValid(m Marking) bool {
	return (strings.HasPrefix(m.Stack, m.Site+"-") || strings.HasPrefix(m.Stack, "k8s-")) &&
		(m.Session == "persistent") == (m.Expires == "idle")
}

// SessionID reports whether v matches patterns.session_id and holds a real date.
func (k *Checker) SessionID(v string) bool {
	if !k.c.SessionID.MatchString(v) || len(v) < len("s-20060102") {
		return false
	}
	_, err := time.Parse("20060102", v[2:10])
	return err == nil
}

func (k *Checker) startsWithSite(v string) bool {
	for s := range k.sites {
		if strings.HasPrefix(v, s+"-") {
			return true
		}
	}
	return false
}

// DecodeFallbackName decodes pc-<site>-<stack>-<qualifier> (naming-tags plan 3.10): the site ends at the first
// hyphen after pc- and is a code in sites.yaml; the qualifier follows the last hyphen, matches patterns.qualifier and
// isn't an index; the stack between them is a token.
func (k *Checker) DecodeFallbackName(name string) (site, stack string, ok bool) {
	rest, found := strings.CutPrefix(name, "pc-")
	if !found {
		return "", "", false
	}
	i, j := strings.IndexByte(rest, '-'), strings.LastIndexByte(rest, '-')
	if i < 0 || j <= i {
		return "", "", false
	}
	site, stack, qualifier := rest[:i], rest[i+1:j], rest[j+1:]
	if !k.sites[site] || !k.c.Token.MatchString(stack) || !k.c.Qualifier.MatchString(qualifier) ||
		k.c.Index.MatchString(qualifier) {
		return "", "", false
	}
	return site, stack, true
}
