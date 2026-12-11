// Package classify puts each inventory record in its hourly class (docs/plans/cleanup-core.md 3.8; design 3.8). For
// each record the first matching row wins.
package classify

import (
	"time"

	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/adapter"
	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/contracts"
	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/marking"
)

// Class is a row of the table of 3.8.
type Class int

// The rows, in order.
const (
	Excluded         Class = iota + 1 // 1: matches an exclusion; class 1, never deleted
	NotLab                            // 2: unmarked, not billable; class 1, never deleted
	Persistent                        // 3: lab-marked, expires=idle; class 2, kept
	Expired                           // 4: lab-marked, utc- expiry at or before now; class 3, deleted
	Live                              // 5: lab-marked, utc- expiry after now; kept
	UnmarkedBillable                  // 6: unmarked, billable, session scope, past the grace period; class 4, deleted
	WithinGrace                       // 7: unmarked, billable, session scope, within the grace period; kept, reported
	PersistentScope                   // 8: unmarked, billable, persistent scope; reported, the wipe deletes it
)

// Name is the class's name in the report's counts: rows 6 to 8 are all unmarked-billable.
func (c Class) Name() string {
	switch c {
	case Excluded:
		return "excluded"
	case NotLab:
		return "not-lab"
	case Persistent:
		return "persistent"
	case Expired:
		return "expired"
	case Live:
		return "live"
	}
	return "unmarked-billable"
}

// Deleted reports whether an hourly run deletes the class: classes 3 and 4.
func (c Class) Deleted() bool { return c == Expired || c == UnmarkedBillable }

// Result is a record's class, the exclusion that matched, and its marking.
type Result struct {
	Class   Class
	Rule    string          // the exclusion's id, for Excluded
	Marking marking.Marking // valid only when Marked
	Marked  bool            // lab-marked
}

// Classify returns a record's class at now, with the contract of its cloud, its marking from the marking check and
// the cost policy's grace period. A record without created_at counts as older than the grace period.
func Classify(r adapter.Record, c *contracts.Cleanup, m marking.Marking, marked bool, now time.Time, grace time.Duration) Result {
	res := Result{Marking: m, Marked: marked}
	if rule, ok := Exclusion(r, c); ok {
		res.Class, res.Rule = Excluded, rule
		return res
	}
	billable := c.BillableTypes[r.Type]
	switch {
	case !marked && !billable:
		res.Class = NotLab
	case marked && m.Persistent():
		res.Class = Persistent
	case marked:
		if at, ok := m.ExpiresAt(); ok && !at.After(now) {
			res.Class = Expired
		} else {
			res.Class = Live
		}
	case r.Scope == "persistent":
		res.Class = PersistentScope
	case !r.HasCreated || !r.CreatedAt.After(now.Add(-grace)):
		res.Class = UnmarkedBillable
	default:
		res.Class = WithinGrace
	}
	return res
}

// Exclusion returns the id of the first exclusion of c that r matches: the same type, and every matcher the
// exclusion gives holds (id_pattern on the id, name_pattern on the name, and the attribute's equals, pattern or
// equals_account). A record without the attribute doesn't match.
func Exclusion(r adapter.Record, c *contracts.Cleanup) (string, bool) {
	for _, e := range c.Exclusions {
		if e.Type != r.Type {
			continue
		}
		if e.IDPattern != nil && !e.IDPattern.MatchString(r.ID) {
			continue
		}
		if e.NamePattern != nil && !e.NamePattern.MatchString(r.Name) {
			continue
		}
		if e.Attribute != "" && !attributeMatches(e, r.Attributes) {
			continue
		}
		return e.ID, true
	}
	return "", false
}

func attributeMatches(e contracts.Exclusion, attributes map[string]string) bool {
	v, ok := attributes[e.Attribute]
	if !ok {
		return false
	}
	switch {
	case e.Pattern != nil:
		return e.Pattern.MatchString(v)
	case e.EqualsAccount != "":
		return v == e.Account
	}
	for _, x := range e.Equals {
		if v == x {
			return true
		}
	}
	return false
}

// EffectiveStep is the step a record is deleted at in the wipe and destroy: its own step when it is lab-marked with
// session=persistent, step 1 for everything else, so a session resource never waits behind the guardrails.
func EffectiveStep(r adapter.Record, res Result) int {
	if res.Marked && res.Marking.Session == "persistent" {
		return r.Step
	}
	return 1
}
