package cost

import (
	"strings"

	"github.com/andreibadescu/polycloud/tools/cost-report/internal/contracts"
)

// Unknown is the site or tenant of a session row whose tag isn't a known code.
const Unknown = "unknown"

// Persistent is the session tag value of persistent resources.
const Persistent = "persistent"

// KV is one key and value of a row's tags, in the order read. Value is a string, or anything else when the source
// held another type, which is ignored.
type KV struct {
	Key   string
	Value any
}

// tagNames are the three tags the report reads.
var tagNames = [3]string{"session", "site", "tenant"}

// accepts reports whether key names the tag k on provider (plan 3.6): on AWS k, user:k or user_k in exact case; on
// Azure k in any case; on Google Cloud k exactly.
func accepts(provider, key, k string) bool {
	switch provider {
	case AWS:
		return key == k || key == "user:"+k || key == "user_"+k
	case Azure:
		return strings.EqualFold(key, k)
	}
	return key == k
}

// ReadTags reads the session, site and tenant values of a row's tags. Values that aren't strings are ignored. When
// accepted keys hold more than one value, the tag is a conflict.
func ReadTags(provider string, tags []KV) (session, site, tenant Tag) {
	var out [3]Tag
	for i, k := range tagNames {
		for _, kv := range tags {
			v, ok := kv.Value.(string)
			if !ok || !accepts(provider, kv.Key, k) {
				continue
			}
			switch {
			case !out[i].Set:
				out[i] = Tag{Value: v, Set: true}
			case out[i].Value != v:
				out[i].Conflict = true
			}
		}
	}
	return out[0], out[1], out[2]
}

// Class is how a row counts for the session (plan 3.6).
type Class int

const (
	// SessionRow is tagged with the session's ID, with no conflict.
	SessionRow Class = iota
	// OtherRow belongs to persistent resources or another session, and is ignored.
	OtherRow
	// Candidate is unattributed when its period overlaps the session window.
	Candidate
)

// Attributor classifies and attributes rows for one session.
type Attributor struct {
	sessionID string
	shared    *contracts.Shared
}

// NewAttributor returns an attributor for the session sessionID.
func NewAttributor(sessionID string, shared *contracts.Shared) *Attributor {
	return &Attributor{sessionID: sessionID, shared: shared}
}

// Classify gives the row's class.
func (a *Attributor) Classify(r *Row) Class {
	s := r.Session
	switch {
	case !s.Set || s.Conflict:
		return Candidate
	case s.Value == a.sessionID:
		return SessionRow
	case s.Value == Persistent || a.shared.SessionID.MatchString(s.Value):
		return OtherRow
	}
	return Candidate
}

// Site gives a session row's site: its value when that is an active site of the row's provider, else unknown.
func (a *Attributor) Site(r *Row) string {
	if r.Site.Set && !r.Site.Conflict && a.shared.ActiveSite(r.Provider, r.Site.Value) {
		return r.Site.Value
	}
	return Unknown
}

// Tenant gives a session row's tenant: its value when that is a tenant code, else unknown.
func (a *Attributor) Tenant(r *Row) string {
	if r.Tenant.Set && !r.Tenant.Conflict && a.shared.Tenant(r.Tenant.Value) {
		return r.Tenant.Value
	}
	return Unknown
}
