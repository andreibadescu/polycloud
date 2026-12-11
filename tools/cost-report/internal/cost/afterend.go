package cost

import (
	"fmt"
	"strings"
	"time"

	"github.com/andreibadescu/polycloud/tools/cost-report/internal/contracts"
)

// StaleAfter is the longest gap a healthy export can leave between two deliveries, with room to spare (plan 3.9).
var StaleAfter = map[string]time.Duration{
	AWS:   48 * time.Hour,
	GCP:   48 * time.Hour,
	Azure: 72 * time.Hour,
}

// Period is each export's granularity (plan 3.9): hourly on AWS and Google Cloud, daily on Azure.
var Period = map[string]time.Duration{
	AWS:   time.Hour,
	GCP:   time.Hour,
	Azure: Day,
}

// After-end states, of a provider and overall.
const (
	StatePassed  = "passed"
	StateFailed  = "failed"
	StatePending = "pending"
	StateError   = "error"
)

// Exit codes of a check (plan 3.3).
const (
	ExitPassed  = 0
	ExitFailed  = 1
	ExitError   = 2
	ExitPending = 3
)

// Recheck is how far ahead "check again after 24 h" and "check the export" put a pending provider's time.
const Recheck = 24 * time.Hour

// MakeCutoffs gives the after-end cutoffs (plan 3.9): rows of at most an hour fail from end + margin, longer rows
// from end. When expires_at stands in for the end, both add the cleanup's accepted lag, stalenessHours. hasMargin
// is false when the cost policy has no margin for the provider.
func MakeCutoffs(end time.Time, fromExpires bool, marginHours int, hasMargin bool, stalenessHours int) Cutoffs {
	lag := time.Duration(0)
	if fromExpires {
		lag = time.Duration(stalenessHours) * time.Hour
	}
	c := Cutoffs{Longer: end.Add(lag)}
	if hasMargin {
		c.Hourly = end.Add(time.Duration(marginHours)*time.Hour + lag)
		c.HasHourly = true
	}
	return c
}

// CheckEnd gives the end of the first period that could hold a finding: the provider's cutoff rounded up to its
// period, plus one period. It is false for an hourly provider without a margin.
func CheckEnd(provider string, c Cutoffs) (time.Time, bool) {
	p := Period[provider]
	cut := c.Longer
	if p == time.Hour {
		if !c.HasHourly {
			return time.Time{}, false
		}
		cut = c.Hourly
	}
	t := cut.Truncate(p)
	if t.Before(cut) {
		t = t.Add(p)
	}
	return t.Add(p), true
}

// ProviderState is one provider's input to the after-end check.
type ProviderState struct {
	Provider string
	Status   string // data, no-data or error
	// ErrorDetail is the error's fixed text, such as "az storage blob list failed, code AuthorizationPermissionMismatch".
	ErrorDetail string
	DataAsOf    time.Time  // with data
	Agg         *Aggregate // with data
	Tags        *TagState  // AWS: aws-tags.json as read, or nil
}

// AfterEndContext is what the check needs from the record, the cost policy and the run.
type AfterEndContext struct {
	RunTime     time.Time
	End         time.Time // ended_at, or expires_at
	FromExpires bool      // the record has no ended_at
	CloseFrom   time.Time // ended_at, or started_at for a record without it
	IdleDays    int       // the cost policy's idle.period_days
}

// ProviderDecision is one provider's result.
type ProviderDecision struct {
	Provider string
	State    string
	Line     string
	Time     time.Time // a pending provider's time: the latest time on its line
}

// Decision is the after-end check's result: its stdout lines, overall state and exit code.
type Decision struct {
	State     string
	Exit      int
	Lines     []string
	Providers []ProviderDecision
}

// reason is one unmet condition of a pending provider.
type reason struct {
	text string
	time time.Time
}

// timed prints a reason with its time when that is still ahead, and "check again after 24 h" otherwise.
func timed(name string, until, run time.Time) reason {
	if !until.IsZero() && until.After(run) {
		return reason{name + " until " + FormatTime(until), until}
	}
	return reason{name + ", check again after 24 h", run.Add(Recheck)}
}

// DecideAfterEnd runs the after-end check (plan 3.9) over the providers, in the order given.
func DecideAfterEnd(ctx AfterEndContext, providers []ProviderState) Decision {
	var d Decision
	if ctx.FromExpires {
		d.Lines = append(d.Lines, "after-end: no ended_at, end from expires_at "+FormatTime(ctx.End))
	}
	var failed, erred, pending bool
	var next, closeBy, lastUseful time.Time
	for _, p := range providers {
		pd := decide(ctx, p)
		d.Providers = append(d.Providers, pd)
		d.Lines = append(d.Lines, pd.Line)
		switch pd.State {
		case StateFailed:
			failed = true
		case StateError:
			erred = true
		case StatePending:
			pending = true
			if pd.Time.After(next) {
				next = pd.Time
			}
		}
	}
	switch {
	case failed:
		d.State, d.Exit = StateFailed, ExitFailed
	case erred:
		d.State, d.Exit = StateError, ExitError
	case pending:
		d.State, d.Exit = StatePending, ExitPending
	default:
		d.State, d.Exit = StatePassed, ExitPassed
	}
	overall := "after-end: " + d.State
	if pending {
		overall += ", next close after " + FormatTime(next)
	}
	if pending || erred {
		closeBy = ctx.CloseFrom.Add(time.Duration(ctx.IdleDays) * Day)
		overall += ", close by " + FormatTime(closeBy)
	}
	if pending && !next.Before(closeBy) {
		overall += ", beyond-close-by"
		for _, pd := range d.Providers {
			if pd.State == StatePending && pd.Time.Before(closeBy) && pd.Time.After(lastUseful) {
				lastUseful = pd.Time
			}
		}
		if !lastUseful.IsZero() {
			overall += ", last useful close after " + FormatTime(lastUseful)
		}
	}
	d.Lines = append(d.Lines, overall)
	return d
}

func decide(ctx AfterEndContext, p ProviderState) ProviderDecision {
	pd := ProviderDecision{Provider: p.Provider}
	prefix := "after-end " + p.Provider + ": "
	fail := func(detail string) ProviderDecision {
		pd.State, pd.Line = StateError, prefix+"error, "+detail
		return pd
	}
	if p.Status == StatusError {
		detail := p.ErrorDetail
		if detail == "" {
			detail = "read failed"
		}
		return fail(detail)
	}
	hasData := p.Status == StatusData
	dataOK := false
	var settled time.Time
	if hasData {
		checkEnd, ok := CheckEnd(p.Provider, p.Agg.cut)
		if !ok || p.Agg.HourlyWithoutMargin {
			return fail(contracts.CostPolicyFile + " field cost_report.after_end_margin_hours." + p.Provider +
				" missing for hourly rows")
		}
		if n := p.Agg.Findings; n > 0 {
			word := "findings"
			if n == 1 {
				word = "finding"
			}
			pd.State = StateFailed
			pd.Line = fmt.Sprintf("%sfailed, %d %s from %s, sites %s", prefix, n, word, FormatTime(p.Agg.FirstFinding),
				strings.Join(p.Agg.FindingSites(), " "))
			return pd
		}
		settled = checkEnd.Add(Settle[p.Provider])
		dataOK = !p.DataAsOf.Before(settled)
	}
	tags := TagVerdict{Final: true}
	if p.Provider == AWS {
		tags = TagsOf(p.Tags).Verdict(p.DataAsOf, hasData)
	}
	if hasData && dataOK && tags.Final {
		pd.State, pd.Line = StatePassed, prefix+"passed, 0 findings"
		return pd
	}

	run := ctx.RunTime
	var stale bool
	if hasData {
		stale = run.Sub(p.DataAsOf) > StaleAfter[p.Provider]
	} else {
		stale = run.Sub(ctx.End) > StaleAfter[p.Provider]
	}
	var reasons []reason
	switch {
	case stale && hasData:
		reasons = append(reasons, reason{"data-stale, data as of " + FormatTime(p.DataAsOf) + ", check the export", run.Add(Recheck)})
	case stale:
		reasons = append(reasons, reason{"data-stale, no data delivered, check the export", run.Add(Recheck)})
	case !hasData:
		reasons = append(reasons, timed("no-data", time.Time{}, run))
	}
	if !tags.Final && !(tags.Reason == ReasonBackfillSettling && stale) {
		reasons = append(reasons, timed(tags.Reason, tags.Until, run))
	}
	if hasData && !dataOK && !stale {
		reasons = append(reasons, timed("data-settling", settled, run))
	}
	texts := make([]string, len(reasons))
	for i, r := range reasons {
		texts[i] = r.text
		if r.time.After(pd.Time) {
			pd.Time = r.time
		}
	}
	pd.State = StatePending
	pd.Line = prefix + "pending, 0 findings, " + strings.Join(texts, ", ")
	return pd
}
