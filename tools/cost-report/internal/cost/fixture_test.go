package cost

import (
	"math/big"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/andreibadescu/polycloud/tools/cost-report/internal/contracts"
)

// The fixture session of plan 3.17, built as rows. The source package's tests read the same rows from the fixture
// files, and the render package's tests turn them into the golden files.

const sid = "s-20261215-01"

var (
	started   = at("2026-12-15T18:00:00Z")
	endedAt   = at("2026-12-15T22:41:07Z")
	expiresAt = at("2026-12-16T02:00:00Z")
	baseRun   = at("2026-12-17T06:30:00Z")
)

var (
	sharedOnce sync.Once
	sharedVal  *contracts.Shared
	sharedErr  error
)

// shared loads the repository's own shared contracts.
func shared(t *testing.T) *contracts.Shared {
	t.Helper()
	sharedOnce.Do(func() { sharedVal, sharedErr = contracts.LoadShared("../../../../") })
	if sharedErr != nil {
		t.Fatalf("LoadShared: %v", sharedErr)
	}
	return sharedVal
}

func at(s string) time.Time {
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return v.UTC()
}

func money(s string) *big.Rat {
	r, ok := ParseAmount(s)
	if !ok {
		panic(s)
	}
	return r
}

// kv builds tags from key, value pairs.
func kv(pairs ...string) []KV {
	var out []KV
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, KV{pairs[i], pairs[i+1]})
	}
	return out
}

// csvRow builds an AWS or Azure row as the FOCUS reader does: a Credit row's amount is its credit.
func csvRow(provider, start, end, category string, tags []KV, amount string) *Row {
	r := &Row{Provider: provider, Start: at(start), End: at(end), Currency: "USD", Gross: money(amount), Credit: new(big.Rat)}
	if category == "Credit" {
		r.Gross, r.Credit = r.Credit, r.Gross
	}
	r.Session, r.Site, r.Tenant = ReadTags(provider, tags)
	return r
}

func awsRow(start, end, category string, tags []KV, amount string) *Row {
	return csvRow(AWS, start, end, category, tags, amount)
}

// azureRow is a daily row for the UTC day given as YYYY-MM-DD.
func azureRow(day string, tags []KV, amount string) *Row {
	start := at(day + "T00:00:00Z")
	return csvRow(Azure, day+"T00:00:00Z", FormatTime(start.Add(Day)), "Usage", tags, amount)
}

// gcpRow builds a Google FOCUS row as the query output gives it: gross is net minus credits. An empty label is
// null.
func gcpRow(start, end, session, site, tenant, net, credits string) *Row {
	tag := func(v string) Tag { return Tag{Value: v, Set: v != ""} }
	return &Row{Provider: GCP, Start: at(start), End: at(end), Currency: "USD",
		Session: tag(session), Site: tag(site), Tenant: tag(tenant),
		Gross: new(big.Rat).Sub(money(net), money(credits)), Credit: money(credits)}
}

func h(day, hour string) string { return "2026-12-" + day + "T" + hour + ":00:00Z" }

// awsRows are A1 to A14.
func awsRows() []*Row {
	std := func(site, tenant string) []KV { return kv("session", sid, "site", site, "tenant", tenant) }
	return []*Row{
		awsRow(h("15", "18"), h("15", "19"), "Usage", std("aws1", "platform"), "1.20"),
		awsRow(h("15", "19"), h("15", "20"), "Usage", kv("user:session", sid, "user:site", "aws1", "user:tenant", "shop"), "0.30"),
		awsRow(h("15", "20"), h("15", "21"), "Usage", std("aws2", "shop"), "0.25"),
		awsRow(h("15", "19"), h("15", "20"), "Credit", std("aws1", "platform"), "-0.20"),
		awsRow(h("15", "18"), h("15", "19"), "Usage", nil, "0.04"),
		awsRow(h("15", "21"), h("15", "22"), "Credit", nil, "-0.01"),
		awsRow(h("15", "19"), h("15", "20"), "Usage", kv("session", "persistent", "site", "aws0", "tenant", "platform"), "0.003"),
		awsRow(h("15", "19"), h("15", "20"), "Usage", kv("session", "s-20261214-01", "site", "aws1", "tenant", "shop"), "0.50"),
		awsRow(h("15", "10"), h("15", "11"), "Usage", nil, "0.07"),
		awsRow(h("15", "20"), h("15", "21"), "Usage", std("gcp1", "marketing"), "0.10"),
		awsRow(h("15", "21"), h("15", "22"), "Usage", kv("session", sid, "user_session", "s-20261214-01", "site", "aws1", "tenant", "platform"), "0.05"),
		awsRow(h("16", "00"), h("16", "01"), "Usage", std("aws1", "platform"), "0.02"),
		awsRow("2026-12-01T00:00:00Z", "2027-01-01T00:00:00Z", "Tax", nil, "0.40"),
		awsRow("2026-12-01T00:00:00Z", "2027-01-01T00:00:00Z", "Credit", nil, "-0.15"),
	}
}

// azureRows are Z1 to Z6.
func azureRows() []*Row {
	return []*Row{
		azureRow("2026-12-15", kv("session", sid, "site", "az1", "tenant", "platform"), "0.80"),
		azureRow("2026-12-15", kv("session", sid, "site", "az1", "tenant", "stream"), "0.40"),
		azureRow("2026-12-15", kv("Session", sid, "Site", "az1", "Tenant", "stream"), "0.10"),
		azureRow("2026-12-15", nil, "0.06"),
		azureRow("2026-12-14", nil, "0.30"),
		azureRow("2026-12-15", kv("session", "persistent", "site", "az0", "tenant", "platform"), "0.01"),
	}
}

// gcpRows are G1 to G6.
func gcpRows() []*Row {
	return []*Row{
		gcpRow(h("15", "18"), h("15", "19"), sid, "gcp1", "platform", "0.90", "-0.30"),
		gcpRow(h("15", "19"), h("15", "20"), sid, "gcp1", "social", "0.45", "0"),
		gcpRow(h("15", "18"), h("15", "19"), "", "", "", "0.02", "-0.01"),
		gcpRow(h("15", "19"), h("15", "20"), "persistent", "gcp0", "platform", "0.01", "0"),
		gcpRow(h("15", "20"), h("15", "21"), sid, "aws1", "shop", "0.05", "0"),
		gcpRow("2026-12-01T00:00:00Z", "2027-01-01T00:00:00Z", "", "", "", "0.12", "0"),
	}
}

func fixtureRows(provider string) []*Row {
	switch provider {
	case AWS:
		return awsRows()
	case Azure:
		return azureRows()
	}
	return gcpRows()
}

// aggregate adds rows for provider over the window, with the cutoffs of the session's end.
func aggregate(t *testing.T, provider string, rows []*Row, w Window, end time.Time, fromExpires bool) *Aggregate {
	t.Helper()
	sh := shared(t)
	margin, has := sh.Margins[provider]
	a := NewAggregate(provider, NewAttributor(sid, sh), w, MakeCutoffs(end, fromExpires, margin, has, sh.MaxStalenessHours))
	for _, r := range rows {
		if err := a.Add(r); err != nil {
			t.Fatalf("Add: %v", err)
		}
	}
	return a
}

// show prints lines as "name before/after; ...", to the cent.
func show(lines ...Line) string {
	var parts []string
	for _, l := range lines {
		parts = append(parts, l.Name+" "+FormatAmount(l.Before, 2)+"/"+FormatAmount(l.After, 2))
	}
	return strings.Join(parts, "; ")
}

func showSum(s *Sum) string {
	return FormatAmount(s.Before(), 2) + "/" + FormatAmount(s.After(), 2)
}
