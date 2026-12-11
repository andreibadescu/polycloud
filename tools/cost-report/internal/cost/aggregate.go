package cost

import (
	"errors"
	"math/big"
	"time"

	"github.com/andreibadescu/polycloud/tools/cost-report/internal/contracts"
)

// ErrSecondCurrency is returned for a row whose currency differs from the provider's earlier rows.
var ErrSecondCurrency = errors.New("a second billing currency")

// Day is the longest charge period counted in the unattributed line; longer untagged rows are untagged period
// charges (plan 3.6).
const Day = 24 * time.Hour

// Sum is a gross amount and a credit amount, exact.
type Sum struct {
	Gross  big.Rat
	Credit big.Rat
}

func (s *Sum) add(r *Row) {
	s.Gross.Add(&s.Gross, r.Gross)
	s.Credit.Add(&s.Credit, r.Credit)
}

// Before is the amount before credits.
func (s *Sum) Before() *big.Rat {
	return new(big.Rat).Set(&s.Gross)
}

// After is the amount after credits: gross plus credit.
func (s *Sum) After() *big.Rat {
	return new(big.Rat).Add(&s.Gross, &s.Credit)
}

// Window holds the session's times for one run (plan 3.4, 3.5): the read range is [Start, RunTime), and the
// session window is [Start, End), End being the earlier of the session's end and the run's time.
type Window struct {
	Start   time.Time
	End     time.Time
	RunTime time.Time
}

// EndSourceRunTime is the window end's source when the run's time is earlier than the session's end.
const EndSourceRunTime = "run-time"

// SessionWindow gives the run's window (plan 3.4): the read range from start to the run's time, and the session
// window from start to the earlier of end and the run's time. The returned source is endSource (ended_at or
// expires_at), or run-time when the run's time is the earlier.
func SessionWindow(start, end time.Time, endSource string, runTime time.Time) (Window, string) {
	w := Window{Start: start, End: end, RunTime: runTime}
	if runTime.Before(end) {
		w.End = runTime
		endSource = EndSourceRunTime
	}
	return w, endSource
}

// Cutoffs are the after-end cutoffs (plan 3.9): rows of at most an hour fail from Hourly on, which exists only
// when the provider has a margin in the cost policy; longer rows of at most a day fail from Longer on.
type Cutoffs struct {
	Hourly    time.Time
	HasHourly bool
	Longer    time.Time
}

// Aggregate streams one provider's rows into the session's sums and after-end findings. Only the sums and the
// findings are kept.
type Aggregate struct {
	Provider string
	att      *Attributor
	window   Window
	cut      Cutoffs

	// Currency is the single billing currency of the rows counted, or empty when none was.
	Currency string

	sites   map[string]*Sum
	tenants map[string]*Sum
	// Total is the session's own cost; Unattributed the untagged cost in the session window, in rows of at most a
	// day; PeriodCharges the untagged rows that overlap the window and last longer than a day.
	Total, Unattributed, PeriodCharges Sum

	// Findings counts session rows with gross > 0 that start at or after their cutoff; FirstFinding is the
	// earliest one's period start.
	Findings     int
	FirstFinding time.Time
	findingSites map[string]bool
	// HourlyWithoutMargin is set when the provider has rows of at most an hour in the read range but no margin.
	HourlyWithoutMargin bool
}

// NewAggregate starts the sums of provider for the window, with the after-end cutoffs.
func NewAggregate(provider string, att *Attributor, w Window, cut Cutoffs) *Aggregate {
	return &Aggregate{
		Provider:     provider,
		att:          att,
		window:       w,
		cut:          cut,
		sites:        map[string]*Sum{},
		tenants:      map[string]*Sum{},
		findingSites: map[string]bool{},
	}
}

// Add counts one row. Rows outside the read range are skipped. It returns ErrSecondCurrency for a row in the read
// range whose currency differs from the earlier ones'.
func (a *Aggregate) Add(r *Row) error {
	w := a.window
	if !r.Start.Before(w.RunTime) || !r.End.After(w.Start) {
		return nil
	}
	if a.Currency == "" {
		a.Currency = r.Currency
	} else if r.Currency != a.Currency {
		return ErrSecondCurrency
	}
	length := r.Length()
	if length <= time.Hour && !a.cut.HasHourly {
		a.HourlyWithoutMargin = true
	}
	switch a.att.Classify(r) {
	case SessionRow:
		site, tenant := a.att.Site(r), a.att.Tenant(r)
		bucket(a.sites, site).add(r)
		bucket(a.tenants, tenant).add(r)
		a.Total.add(r)
		if r.Gross.Sign() > 0 && a.after(r, length) {
			if a.Findings == 0 || r.Start.Before(a.FirstFinding) {
				a.FirstFinding = r.Start
			}
			a.Findings++
			a.findingSites[site] = true
		}
	case Candidate:
		if r.Start.Before(w.End) && r.End.After(w.Start) {
			if length <= Day {
				a.Unattributed.add(r)
			} else {
				a.PeriodCharges.add(r)
			}
		}
	}
	return nil
}

// after reports whether a session row starts at or after its cutoff. Rows longer than a day never do.
func (a *Aggregate) after(r *Row, length time.Duration) bool {
	switch {
	case length <= time.Hour:
		return a.cut.HasHourly && !r.Start.Before(a.cut.Hourly)
	case length <= Day:
		return !r.Start.Before(a.cut.Longer)
	}
	return false
}

func bucket(m map[string]*Sum, key string) *Sum {
	s, ok := m[key]
	if !ok {
		s = &Sum{}
		m[key] = s
	}
	return s
}

// FindingSites lists the findings' sites: the provider's active sites in sites.yaml's order, then unknown.
func (a *Aggregate) FindingSites() []string {
	var out []string
	for _, s := range a.att.shared.Sites[a.Provider] {
		if a.findingSites[s] {
			out = append(out, s)
		}
	}
	if a.findingSites[Unknown] {
		out = append(out, Unknown)
	}
	return out
}

// Line is one figure row: a name and the amounts before and after credits.
type Line struct {
	Name          string
	Before, After *big.Rat
}

func line(name string, s *Sum) Line {
	if s == nil {
		s = &Sum{}
	}
	return Line{Name: name, Before: s.Before(), After: s.After()}
}

// SiteLines lists the sites (plan 3.15): the record's sites of this provider, zero when nothing was billed, then
// any other site seen, in sites.yaml's order, then unknown when seen.
func (a *Aggregate) SiteLines(recordSites []string) []Line {
	var out []Line
	listed := map[string]bool{}
	for _, s := range recordSites {
		if a.att.shared.SiteProvider[s] == a.Provider && !listed[s] {
			out = append(out, line(s, a.sites[s]))
			listed[s] = true
		}
	}
	for _, s := range a.att.shared.Sites[a.Provider] {
		if sum, ok := a.sites[s]; ok && !listed[s] {
			out = append(out, line(s, sum))
		}
	}
	if sum, ok := a.sites[Unknown]; ok {
		out = append(out, line(Unknown, sum))
	}
	return out
}

// TenantLines lists the tenants seen, in tenants.yaml's order, then unknown when seen.
func (a *Aggregate) TenantLines() []Line {
	var out []Line
	for _, t := range a.att.shared.Tenants {
		if sum, ok := a.tenants[t]; ok {
			out = append(out, line(t, sum))
		}
	}
	if sum, ok := a.tenants[Unknown]; ok {
		out = append(out, line(Unknown, sum))
	}
	return out
}

// Statuses of a provider in a report (plan 3.8, 3.15).
const (
	StatusData   = "data"
	StatusNoData = "no-data"
	StatusError  = "error"
)

// Result is one provider's section of the report.
type Result struct {
	Provider string
	Status   string
	// The fields below are set only with data.
	Source         string // focus-1.2, focus-1.0, focus or standard
	FallbackReason string // for a standard source: focus-missing, focus-schema-changed or forced
	Currency       string
	Measured       bool
	DataAsOf       time.Time
	CreditsInData  bool
	TagsFinal      bool   // AWS only
	TagsReason     string // AWS only, when the tags aren't final
	Sites          []Line
	Tenants        []Line
	Total          Line
	Unattributed   Line
	PeriodCharges  Line
}

// ReportContext is what every provider's result needs from the run.
type ReportContext struct {
	RunTime     time.Time
	End         time.Time // the session's end: ended_at, or expires_at
	RecordSites []string
	Shared      *contracts.Shared
}

// Read is what reading a provider's data gave, besides its rows.
type Read struct {
	Source         string
	FallbackReason string
	DataAsOf       time.Time
	Tags           *TagState // AWS only: aws-tags.json as read, or nil when it couldn't be
}

// Result gives the provider's section from its rows and read. A provider with no currency of its own, because no
// row fell in the read range, takes the cost policy's.
func (a *Aggregate) Result(rd Read, ctx ReportContext) Result {
	res := Result{
		Provider:       a.Provider,
		Status:         StatusData,
		Source:         rd.Source,
		FallbackReason: rd.FallbackReason,
		Currency:       a.Currency,
		DataAsOf:       rd.DataAsOf,
		CreditsInData:  a.Provider != Azure,
		Sites:          a.SiteLines(ctx.RecordSites),
		Tenants:        a.TenantLines(),
		Total:          line("Session total", &a.Total),
		Unattributed:   line("Unattributed (session window)", &a.Unattributed),
		PeriodCharges:  line("Untagged period charges", &a.PeriodCharges),
	}
	if res.Currency == "" {
		res.Currency = ctx.Shared.Currency
	}
	res.Measured = Measured(a.Provider, ctx.RunTime, ctx.End, rd.DataAsOf)
	if a.Provider == AWS {
		v := TagsOf(rd.Tags).Verdict(rd.DataAsOf, true)
		res.TagsFinal = v.Final
		if !v.Final {
			res.TagsReason = v.Reason
			res.Measured = false
		}
	}
	return res
}

// TagsOf gives the tag state to judge: the one read, or a missing record.
func TagsOf(t *TagState) TagState {
	if t == nil {
		return TagState{}
	}
	return *t
}

// Totals is the report's line across providers (plan 3.15).
type Totals struct {
	Omitted      string // provider-error or currencies-differ, when there are no totals
	Currency     string
	Measured     bool
	DataAsOf     time.Time
	HasData      bool // some provider has data, so DataAsOf is set
	Total        Line
	Unattributed Line
}

// Reasons totals are omitted.
const (
	OmittedProviderError    = "provider-error"
	OmittedCurrenciesDiffer = "currencies-differ"
)

// ComputeTotals adds the providers' session totals and unattributed lines. They are measured only when every
// provider has data and is measured; their data timestamp is the earliest provider's. With no provider data, the
// currency is the cost policy's.
func ComputeTotals(results []Result, policyCurrency string) Totals {
	var t Totals
	total, unattributed := new(big.Rat), new(big.Rat)
	totalAfter, unattributedAfter := new(big.Rat), new(big.Rat)
	t.Measured = len(results) > 0
	for _, r := range results {
		if r.Status == StatusError {
			return Totals{Omitted: OmittedProviderError}
		}
	}
	for _, r := range results {
		if r.Status != StatusData {
			t.Measured = false
			continue
		}
		if t.HasData && r.Currency != t.Currency {
			return Totals{Omitted: OmittedCurrenciesDiffer}
		}
		if !t.HasData || r.DataAsOf.Before(t.DataAsOf) {
			t.DataAsOf = r.DataAsOf
		}
		t.HasData = true
		t.Currency = r.Currency
		t.Measured = t.Measured && r.Measured
		total.Add(total, r.Total.Before)
		totalAfter.Add(totalAfter, r.Total.After)
		unattributed.Add(unattributed, r.Unattributed.Before)
		unattributedAfter.Add(unattributedAfter, r.Unattributed.After)
	}
	if !t.HasData {
		t.Currency = policyCurrency
		t.Measured = false
	}
	t.Total = Line{Name: "Session total", Before: total, After: totalAfter}
	t.Unattributed = Line{Name: "Unattributed (session window)", Before: unattributed, After: unattributedAfter}
	return t
}
