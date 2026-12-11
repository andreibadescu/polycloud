package cost

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/andreibadescu/polycloud/tools/cost-report/internal/contracts"
)

var recordSites = []string{"aws1", "aws2", "az1", "gcp1"}

func baseWindow(t *testing.T) Window {
	t.Helper()
	w, source := SessionWindow(started, endedAt, contracts.EndFromEndedAt, baseRun)
	if source != contracts.EndFromEndedAt || !w.End.Equal(endedAt) {
		t.Fatalf("window %+v from %s", w, source)
	}
	return w
}

// TestExpected checks the expected table of plan 3.17, both Google sources giving the same figures.
func TestExpected(t *testing.T) {
	w := baseWindow(t)
	cases := []struct {
		provider, sites, tenants, total, unattributed, period string
	}{
		{AWS, "aws1 1.52/1.32; aws2 0.25/0.25; unknown 0.10/0.10", "platform 1.22/1.02; shop 0.55/0.55; unknown 0.10/0.10",
			"1.87/1.67", "0.09/0.08", "0.40/0.25"},
		{Azure, "az1 1.30/1.30", "platform 0.80/0.80; stream 0.50/0.50", "1.30/1.30", "0.06/0.06", "0.00/0.00"},
		{GCP, "gcp1 1.65/1.35; unknown 0.05/0.05", "platform 1.20/0.90; shop 0.05/0.05; social 0.45/0.45",
			"1.70/1.40", "0.03/0.02", "0.12/0.12"},
	}
	for _, c := range cases {
		a := aggregate(t, c.provider, fixtureRows(c.provider), w, endedAt, false)
		if got := show(a.SiteLines(recordSites)...); got != c.sites {
			t.Errorf("%s sites: %s, want %s", c.provider, got, c.sites)
		}
		if got := show(a.TenantLines()...); got != c.tenants {
			t.Errorf("%s tenants: %s, want %s", c.provider, got, c.tenants)
		}
		if got := showSum(&a.Total); got != c.total {
			t.Errorf("%s total: %s, want %s", c.provider, got, c.total)
		}
		if got := showSum(&a.Unattributed); got != c.unattributed {
			t.Errorf("%s unattributed: %s, want %s", c.provider, got, c.unattributed)
		}
		if got := showSum(&a.PeriodCharges); got != c.period {
			t.Errorf("%s period charges: %s, want %s", c.provider, got, c.period)
		}
		if a.Currency != "USD" || a.Findings != 0 || a.HourlyWithoutMargin {
			t.Errorf("%s: currency %q, %d findings, hourly without margin %v", c.provider, a.Currency, a.Findings, a.HourlyWithoutMargin)
		}
	}
	// The standard export's rows: gross is cost, with the same credits.
	std := gcpRows()
	gross := []string{"1.20", "0.45", "0.03", "0.01", "0.05", "0.12"}
	for i, r := range std {
		r.Gross = money(gross[i])
	}
	a := aggregate(t, GCP, std, w, endedAt, false)
	if got := show(a.SiteLines(recordSites)...) + " | " + showSum(&a.Total) + " | " + showSum(&a.Unattributed) + " | " +
		showSum(&a.PeriodCharges); got != "gcp1 1.65/1.35; unknown 0.05/0.05 | 1.70/1.40 | 0.03/0.02 | 0.12/0.12" {
		t.Errorf("standard source: %s", got)
	}
}

func TestWindowsAndPeriods(t *testing.T) {
	w := baseWindow(t)
	cases := []struct {
		name                        string
		row                         *Row
		total, unattributed, period string
	}{
		{"untagged hour ending at started_at, outside the read range", awsRow(h("15", "17"), h("15", "18"), "Usage", nil, "1"), "0.00/0.00", "0.00/0.00", "0.00/0.00"},
		{"untagged hour starting at the window end", awsRow("2026-12-15T22:41:07Z", "2026-12-15T23:41:07Z", "Usage", nil, "1"), "0.00/0.00", "0.00/0.00", "0.00/0.00"},
		{"untagged hour overlapping the window end", awsRow(h("15", "22"), h("15", "23"), "Usage", nil, "1"), "0.00/0.00", "1.00/1.00", "0.00/0.00"},
		{"untagged hour after the window, in the read range", awsRow(h("16", "03"), h("16", "04"), "Usage", nil, "1"), "0.00/0.00", "0.00/0.00", "0.00/0.00"},
		{"untagged row of exactly 24 hours", awsRow(h("15", "12"), h("16", "12"), "Usage", nil, "1"), "0.00/0.00", "1.00/1.00", "0.00/0.00"},
		{"untagged row of 24 hours and a second", awsRow("2026-12-15T12:00:00Z", "2026-12-16T12:00:01Z", "Usage", nil, "1"), "0.00/0.00", "0.00/0.00", "1.00/1.00"},
		{"untagged credit over the month", awsRow("2026-12-01T00:00:00Z", "2027-01-01T00:00:00Z", "Credit", nil, "-1"), "0.00/0.00", "0.00/0.00", "0.00/-1.00"},
		{"session row starting at the run's time, outside the read range", awsRow("2026-12-17T06:30:00Z", "2026-12-17T07:30:00Z", "Usage", kv("session", sid), "1"), "0.00/0.00", "0.00/0.00", "0.00/0.00"},
		{"session row after the end, in the read range", awsRow(h("17", "05"), h("17", "06"), "Usage", kv("session", sid), "1"), "1.00/1.00", "0.00/0.00", "0.00/0.00"},
		{"session row longer than a day", awsRow("2026-12-01T00:00:00Z", "2027-01-01T00:00:00Z", "Usage", kv("session", sid, "site", "aws1"), "1"), "1.00/1.00", "0.00/0.00", "0.00/0.00"},
		{"another session's row", awsRow(h("15", "18"), h("15", "19"), "Usage", kv("session", "s-20261215-02"), "1"), "0.00/0.00", "0.00/0.00", "0.00/0.00"},
		{"an invalid session value", awsRow(h("15", "18"), h("15", "19"), "Usage", kv("session", "S-1"), "1"), "0.00/0.00", "1.00/1.00", "0.00/0.00"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a := aggregate(t, AWS, []*Row{c.row}, w, endedAt, false)
			if got := showSum(&a.Total) + " " + showSum(&a.Unattributed) + " " + showSum(&a.PeriodCharges); got != c.total+" "+c.unattributed+" "+c.period {
				t.Errorf("got %s, want %s %s %s", got, c.total, c.unattributed, c.period)
			}
			wantFindings := 0
			if strings.HasPrefix(c.name, "session row after the end") {
				wantFindings = 1
			}
			if a.Findings != wantFindings {
				t.Errorf("%d findings, want %d", a.Findings, wantFindings)
			}
		})
	}
	t.Run("session row longer than a day counts in its site and tenant", func(t *testing.T) {
		row := awsRow("2026-12-16T00:00:00Z", "2027-01-01T00:00:00Z", "Usage", kv("session", sid, "site", "aws2", "tenant", "bank"), "2")
		a := aggregate(t, AWS, []*Row{row}, w, endedAt, false)
		if got := show(a.SiteLines(recordSites)...) + " | " + show(a.TenantLines()...); got != "aws1 0.00/0.00; aws2 2.00/2.00 | bank 2.00/2.00" {
			t.Errorf("got %s", got)
		}
		if a.Findings != 0 {
			t.Errorf("a row longer than a day failed after-end")
		}
	})
	t.Run("azure's day overlapping the window counts whole", func(t *testing.T) {
		a := aggregate(t, Azure, []*Row{azureRow("2026-12-15", nil, "2.40"), azureRow("2026-12-16", nil, "1")}, w, endedAt, false)
		if got := showSum(&a.Unattributed); got != "2.40/2.40" {
			t.Errorf("got %s", got)
		}
	})
}

func TestSecondCurrency(t *testing.T) {
	w := baseWindow(t)
	a := aggregate(t, AWS, awsRows()[:1], w, endedAt, false)
	r := awsRow(h("15", "19"), h("15", "20"), "Usage", nil, "1")
	r.Currency = "EUR"
	if err := a.Add(r); !errors.Is(err, ErrSecondCurrency) {
		t.Errorf("got %v", err)
	}
	// Outside the read range the row is skipped, its currency included.
	r.Start, r.End = at(h("15", "10")), at(h("15", "11"))
	if err := a.Add(r); err != nil {
		t.Errorf("got %v", err)
	}
}

func TestSiteAndTenantLines(t *testing.T) {
	w := baseWindow(t)
	rows := []*Row{
		awsRow(h("15", "18"), h("15", "19"), "Usage", kv("session", sid, "site", "aws0", "tenant", "bank"), "1"),
		awsRow(h("15", "18"), h("15", "19"), "Usage", kv("session", sid, "site", "aws9", "tenant", "stream"), "1"),
		awsRow(h("15", "18"), h("15", "19"), "Usage", kv("session", sid, "site", "aws2", "tenant", "platform"), "1"),
	}
	a := aggregate(t, AWS, rows, w, endedAt, false)
	// The record's aws sites first, aws1 at zero; then other sites seen in sites.yaml's order; then unknown.
	if got := show(a.SiteLines([]string{"gcp1", "aws2", "aws1"})...); got != "aws2 1.00/1.00; aws1 0.00/0.00; aws0 1.00/1.00; unknown 1.00/1.00" {
		t.Errorf("sites: %s", got)
	}
	if got := show(a.TenantLines()...); got != "platform 1.00/1.00; stream 1.00/1.00; bank 1.00/1.00" {
		t.Errorf("tenants: %s", got)
	}
	if got := show(a.SiteLines(nil)...); got != "aws0 1.00/1.00; aws2 1.00/1.00; unknown 1.00/1.00" {
		t.Errorf("sites without a record site: %s", got)
	}
}

func TestSessionWindow(t *testing.T) {
	w, source := SessionWindow(started, expiresAt, contracts.EndFromExpiresAt, baseRun)
	if source != contracts.EndFromExpiresAt || !w.End.Equal(expiresAt) || !w.RunTime.Equal(baseRun) || !w.Start.Equal(started) {
		t.Errorf("past the expiry: %+v %s", w, source)
	}
	early := at("2026-12-16T01:00:00Z")
	w, source = SessionWindow(started, expiresAt, contracts.EndFromExpiresAt, early)
	if source != EndSourceRunTime || !w.End.Equal(early) {
		t.Errorf("before the expiry: %+v %s", w, source)
	}
	w, source = SessionWindow(started, endedAt, contracts.EndFromEndedAt, endedAt)
	if source != contracts.EndFromEndedAt || !w.End.Equal(endedAt) {
		t.Errorf("at the end: %+v %s", w, source)
	}
}

// TestEndFallbackFigures: without ended_at, the same figures as the base fixture, past the expiry or before it.
func TestEndFallbackFigures(t *testing.T) {
	for _, run := range []time.Time{baseRun, at("2026-12-16T01:00:00Z")} {
		w, _ := SessionWindow(started, expiresAt, contracts.EndFromExpiresAt, run)
		var got []string
		for _, p := range Providers {
			a := aggregate(t, p, fixtureRows(p), w, expiresAt, true)
			got = append(got, show(a.SiteLines(recordSites)...), showSum(&a.Total), showSum(&a.Unattributed), showSum(&a.PeriodCharges))
		}
		want := "aws1 1.52/1.32; aws2 0.25/0.25; unknown 0.10/0.10|1.87/1.67|0.09/0.08|0.40/0.25|" +
			"az1 1.30/1.30|1.30/1.30|0.06/0.06|0.00/0.00|" +
			"gcp1 1.65/1.35; unknown 0.05/0.05|1.70/1.40|0.03/0.02|0.12/0.12"
		if strings.Join(got, "|") != want {
			t.Errorf("run %s: %s", FormatTime(run), strings.Join(got, "|"))
		}
	}
}

func TestResultAndTotals(t *testing.T) {
	sh := shared(t)
	w := baseWindow(t)
	ctx := ReportContext{RunTime: baseRun, End: endedAt, RecordSites: recordSites, Shared: sh}
	final := &TagState{Read: true, KeysActive: true, Backfill: BackfillNotNeeded}
	reads := map[string]Read{
		AWS:   {Source: "focus-1.2", DataAsOf: at("2026-12-17T03:00:00Z"), Tags: final},
		Azure: {Source: "focus", DataAsOf: at("2026-12-17T06:00:00Z")},
		GCP:   {Source: "focus", DataAsOf: at("2026-12-16T21:00:00Z")},
	}
	var results []Result
	for _, p := range Providers {
		results = append(results, aggregate(t, p, fixtureRows(p), w, endedAt, false).Result(reads[p], ctx))
	}
	aws, azure, gcp := results[0], results[1], results[2]
	if !aws.Measured || !aws.TagsFinal || aws.TagsReason != "" || !aws.CreditsInData || aws.Currency != "USD" {
		t.Errorf("aws: %+v", aws)
	}
	if azure.Measured || azure.CreditsInData || gcp.Measured || !gcp.CreditsInData {
		t.Errorf("azure %+v gcp %+v", azure, gcp)
	}
	if show(aws.Total, aws.Unattributed, aws.PeriodCharges) != "Session total 1.87/1.67; Unattributed (session window) 0.09/0.08; Untagged period charges 0.40/0.25" {
		t.Errorf("aws lines: %s", show(aws.Total, aws.Unattributed, aws.PeriodCharges))
	}
	tot := ComputeTotals(results, "USD")
	if tot.Omitted != "" || tot.Measured || tot.Currency != "USD" || !tot.HasData || !tot.DataAsOf.Equal(at("2026-12-16T21:00:00Z")) ||
		show(tot.Total, tot.Unattributed) != "Session total 4.87/4.37; Unattributed (session window) 0.18/0.16" {
		t.Errorf("totals: %+v %s", tot, show(tot.Total, tot.Unattributed))
	}

	t.Run("aws without its tag record is estimated", func(t *testing.T) {
		rd := reads[AWS]
		rd.Tags = nil
		r := aggregate(t, AWS, awsRows(), w, endedAt, false).Result(rd, ctx)
		if r.Measured || r.TagsFinal || r.TagsReason != ReasonNoTagRecord {
			t.Errorf("%+v", r)
		}
	})
	t.Run("a provider without rows in range takes the policy's currency", func(t *testing.T) {
		r := aggregate(t, Azure, nil, w, endedAt, false).Result(reads[Azure], ctx)
		if r.Currency != "USD" || show(r.Sites...) != "az1 0.00/0.00" {
			t.Errorf("%+v", r)
		}
	})
	t.Run("totals measured when every provider is", func(t *testing.T) {
		all := []Result{aws, aws}
		if tot := ComputeTotals(all, "USD"); !tot.Measured {
			t.Errorf("%+v", tot)
		}
	})
	t.Run("totals with a no-data provider are estimated", func(t *testing.T) {
		tot := ComputeTotals([]Result{aws, {Provider: Azure, Status: StatusNoData}}, "USD")
		if tot.Measured || tot.Omitted != "" || show(tot.Total) != "Session total 1.87/1.67" || !tot.DataAsOf.Equal(aws.DataAsOf) {
			t.Errorf("%+v", tot)
		}
	})
	t.Run("an error provider omits the totals", func(t *testing.T) {
		eur := gcp
		eur.Currency = "EUR"
		tot := ComputeTotals([]Result{aws, eur, {Provider: Azure, Status: StatusError}}, "USD")
		if tot.Omitted != OmittedProviderError {
			t.Errorf("%+v", tot)
		}
	})
	t.Run("different currencies omit the totals", func(t *testing.T) {
		eur := gcp
		eur.Currency = "EUR"
		if tot := ComputeTotals([]Result{aws, azure, eur}, "USD"); tot.Omitted != OmittedCurrenciesDiffer {
			t.Errorf("%+v", tot)
		}
	})
	t.Run("no provider data", func(t *testing.T) {
		for _, rs := range [][]Result{nil, {{Provider: AWS, Status: StatusNoData}}} {
			tot := ComputeTotals(rs, "USD")
			if tot.Omitted != "" || tot.HasData || tot.Measured || tot.Currency != "USD" || show(tot.Total) != "Session total 0.00/0.00" {
				t.Errorf("%+v", tot)
			}
		}
	})
}
