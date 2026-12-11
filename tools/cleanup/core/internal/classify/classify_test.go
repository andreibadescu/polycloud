package classify

import (
	"regexp"
	"testing"
	"time"

	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/adapter"
	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/contracts"
	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/marking"
)

var (
	now   = time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	grace = 3 * time.Hour
	c     = &contracts.Cleanup{
		Provider:      "fakea",
		BillableTypes: map[string]bool{"fake:vm": true, "fake:disk": true},
		Exclusions: []contracts.Exclusion{
			{ID: "service-roles", Type: "fake:service-role", Attribute: "path", Equals: []string{"/service-role/"}},
			{ID: "default-net", Type: "fake:net", IDPattern: regexp.MustCompile(`^net/default$`)},
			{ID: "managed", Type: "fake:policy", NamePattern: regexp.MustCompile(`^managed-.+$`),
				Attribute: "kind", Pattern: regexp.MustCompile(`^(builtin|managed)$`)},
			{ID: "owner", Type: "fake:assignment", Attribute: "principal_id", EqualsAccount: "owner_object_id",
				Account: "0000-owner"},
		},
	}
)

func lab(expires string) (marking.Marking, bool) {
	session := "s-20261215-01"
	if expires == "idle" {
		session = "persistent"
	}
	return marking.Marking{Project: "polycloud", Session: session, Site: "aws1", Tenant: "platform", Package: "p",
		Stack: "aws1-x", Expires: expires}, true
}

func rec(typ, scope string, created time.Duration, attrs map[string]string) adapter.Record {
	r := adapter.Record{ID: "id", Type: typ, Region: "global", Scope: scope, Name: "n", Step: 1, Attributes: attrs}
	if created != 0 {
		r.CreatedAt, r.HasCreated = now.Add(-created), true
	}
	return r
}

// TestClasses: the first matching row of 3.8 wins for each record.
func TestClasses(t *testing.T) {
	type mk = func() (marking.Marking, bool)
	unmarked := func() (marking.Marking, bool) { return marking.Marking{}, false }
	labAt := func(e string) mk { return func() (marking.Marking, bool) { return lab(e) } }
	cases := []struct {
		name string
		r    adapter.Record
		m    mk
		want Class
		rule string
	}{
		{"excluded_whatever_its_expiry", rec("fake:service-role", "session", 0, map[string]string{"path": "/service-role/"}), labAt("utc-20261201-0000"), Excluded, "service-roles"},
		{"excluded_by_id_pattern", func() adapter.Record { r := rec("fake:net", "session", 0, nil); r.ID = "net/default"; return r }(), unmarked, Excluded, "default-net"},
		{"excluded_by_name_and_attribute_pattern", func() adapter.Record {
			r := rec("fake:policy", "session", 0, map[string]string{"kind": "builtin"})
			r.Name = "managed-read"
			return r
		}(), unmarked, Excluded, "managed"},
		{"name_pattern_fails", func() adapter.Record {
			r := rec("fake:policy", "session", 0, map[string]string{"kind": "builtin"})
			r.Name = "custom"
			return r
		}(), unmarked, NotLab, ""},
		{"excluded_by_equals_account", rec("fake:assignment", "session", 0, map[string]string{"principal_id": "0000-owner"}), unmarked, Excluded, "owner"},
		{"other_account_not_excluded", rec("fake:assignment", "session", 0, map[string]string{"principal_id": "0000-other"}), unmarked, NotLab, ""},
		{"attribute_missing_not_excluded", rec("fake:service-role", "session", 0, nil), unmarked, NotLab, ""},
		{"attribute_differs_not_excluded", rec("fake:service-role", "session", 0, map[string]string{"path": "/"}), labAt("idle"), Persistent, ""},
		{"other_type_not_excluded", func() adapter.Record { r := rec("fake:vm", "session", 0, nil); r.ID = "net/default"; return r }(), unmarked, UnmarkedBillable, ""},
		{"unmarked_not_billable", rec("fake:role", "session", 0, nil), unmarked, NotLab, ""},
		{"idle_kept", rec("fake:vm", "session", 0, nil), labAt("idle"), Persistent, ""},
		{"idle_not_billable_kept", rec("fake:role", "persistent", 0, nil), labAt("idle"), Persistent, ""},
		{"expired_before_now", rec("fake:vm", "session", 0, nil), labAt("utc-20261215-1159"), Expired, ""},
		{"expired_at_now", rec("fake:vm", "session", 0, nil), labAt("utc-20261215-1200"), Expired, ""},
		{"expired_not_billable", rec("fake:role", "session", 0, nil), labAt("utc-20261215-1000"), Expired, ""},
		{"live", rec("fake:vm", "session", 0, nil), labAt("utc-20261215-1201"), Live, ""},
		{"unmarked_billable_no_created_at", rec("fake:disk", "session", 0, nil), unmarked, UnmarkedBillable, ""},
		{"unmarked_billable_at_grace", rec("fake:disk", "session", grace, nil), unmarked, UnmarkedBillable, ""},
		{"unmarked_billable_within_grace", rec("fake:disk", "session", grace-time.Second, nil), unmarked, WithinGrace, ""},
		{"unmarked_billable_created_in_future", rec("fake:disk", "session", -time.Hour, nil), unmarked, WithinGrace, ""},
		{"unmarked_billable_persistent_scope", rec("fake:disk", "persistent", 0, nil), unmarked, PersistentScope, ""},
		{"unmarked_billable_persistent_scope_old", rec("fake:disk", "persistent", 100*time.Hour, nil), unmarked, PersistentScope, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, marked := tc.m()
			got := Classify(tc.r, c, m, marked, now, grace)
			if got.Class != tc.want || got.Rule != tc.rule || got.Marked != marked {
				t.Errorf("got %+v, want class %d rule %q", got, tc.want, tc.rule)
			}
		})
	}
}

func TestClassNames(t *testing.T) {
	for class, want := range map[Class]string{
		Excluded: "excluded", NotLab: "not-lab", Persistent: "persistent", Expired: "expired", Live: "live",
		UnmarkedBillable: "unmarked-billable", WithinGrace: "unmarked-billable", PersistentScope: "unmarked-billable",
	} {
		if got := class.Name(); got != want {
			t.Errorf("%d: %q, want %q", class, got, want)
		}
		if class.Deleted() != (class == Expired || class == UnmarkedBillable) {
			t.Errorf("%d: Deleted() = %v", class, class.Deleted())
		}
	}
}

// TestEffectiveStep: a record keeps its step only when lab-marked with session=persistent.
func TestEffectiveStep(t *testing.T) {
	r := adapter.Record{Step: 4}
	persistent, _ := lab("idle")
	session, _ := lab("utc-20261215-1000")
	for _, tc := range []struct {
		res  Result
		want int
	}{
		{Result{Marking: persistent, Marked: true}, 4},
		{Result{Marking: session, Marked: true}, 1},
		{Result{}, 1},
	} {
		if got := EffectiveStep(r, tc.res); got != tc.want {
			t.Errorf("%+v: %d, want %d", tc.res, got, tc.want)
		}
	}
}
