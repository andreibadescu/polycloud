package source

import (
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/andreibadescu/polycloud/tools/cost-report/internal/contracts"
	"github.com/andreibadescu/polycloud/tools/cost-report/internal/cost"
)

// Shared helpers for this package's tests: the fixture session's times (plan 3.17), the repository's contracts and
// the deny list.

const sid = "s-20261215-01"

func at(s string) time.Time {
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return v.UTC()
}

var (
	started = at("2026-12-15T18:00:00Z")
	endedAt = at("2026-12-15T22:41:07Z")
	baseRun = at("2026-12-17T06:30:00Z")
)

var (
	sharedOnce sync.Once
	sharedVal  *contracts.Shared
	sharedErr  error
)

func shared(t *testing.T) *contracts.Shared {
	t.Helper()
	sharedOnce.Do(func() { sharedVal, sharedErr = contracts.LoadShared("../../../../") })
	if sharedErr != nil {
		t.Fatalf("LoadShared: %v", sharedErr)
	}
	return sharedVal
}

// newAggregate starts the fixture session's sums for provider at the base run's time.
func newAggregate(t *testing.T, provider string) *cost.Aggregate {
	t.Helper()
	sh := shared(t)
	w, _ := cost.SessionWindow(started, endedAt, contracts.EndFromEndedAt, baseRun)
	margin, has := sh.Margins[provider]
	return cost.NewAggregate(provider, cost.NewAttributor(sid, sh), w, cost.MakeCutoffs(endedAt, false, margin, has, sh.MaxStalenessHours))
}

func show(lines ...cost.Line) string {
	var parts []string
	for _, l := range lines {
		parts = append(parts, l.Name+" "+cost.FormatAmount(l.Before, 2)+"/"+cost.FormatAmount(l.After, 2))
	}
	return strings.Join(parts, "; ")
}

func showSum(s *cost.Sum) string {
	return cost.FormatAmount(s.Before(), 2) + "/" + cost.FormatAmount(s.After(), 2)
}

// figures prints an aggregate's sites, tenants, total, unattributed and period charges.
func figures(a *cost.Aggregate) string {
	return show(a.SiteLines([]string{"aws1", "aws2", "az1", "gcp1"})...) + " | " + show(a.TenantLines()...) + " | " +
		showSum(&a.Total) + " | " + showSum(&a.Unattributed) + " | " + showSum(&a.PeriodCharges)
}

func denylist(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile("../../testdata/denylist.txt")
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, l := range strings.Split(string(data), "\n") {
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

// public fails when text holds any deny-list entry.
func public(t *testing.T, what, text string) {
	t.Helper()
	for _, d := range denylist(t) {
		if strings.Contains(text, d) {
			t.Errorf("%s holds the deny-list entry %q", what, d)
		}
	}
}
