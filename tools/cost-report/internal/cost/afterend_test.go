package cost

import (
	"strings"
	"testing"
	"time"

	"github.com/andreibadescu/polycloud/tools/cost-report/internal/contracts"
)

// prov is one provider's part of an after-end scenario.
type prov struct {
	status string // data, no-data or error
	asOf   time.Time
	extra  []*Row
	tags   *TagState // AWS only
	detail string    // the error's text
}

// scenario is the base fixture of plan 3.17 with changes.
type scenario struct {
	run   time.Time
	ended time.Time // zero: the record has no ended_at
	provs map[string]*prov
}

func base() *scenario {
	return &scenario{
		run:   baseRun,
		ended: endedAt,
		provs: map[string]*prov{
			AWS:   {status: StatusData, asOf: at("2026-12-17T03:00:00Z"), tags: &TagState{Read: true, KeysActive: true, Backfill: BackfillNotNeeded}},
			Azure: {status: StatusData, asOf: at("2026-12-17T06:00:00Z")},
			GCP:   {status: StatusData, asOf: at("2026-12-16T21:00:00Z")},
		},
	}
}

func (s *scenario) decide(t *testing.T) Decision {
	t.Helper()
	sh := shared(t)
	end, source, closeFrom := s.ended, contracts.EndFromEndedAt, s.ended
	if s.ended.IsZero() {
		end, source, closeFrom = expiresAt, contracts.EndFromExpiresAt, started
	}
	fromExpires := source == contracts.EndFromExpiresAt
	w, _ := SessionWindow(started, end, source, s.run)
	var states []ProviderState
	for _, p := range Providers {
		pr := s.provs[p]
		st := ProviderState{Provider: p, Status: pr.status, ErrorDetail: pr.detail, Tags: pr.tags}
		if pr.status == StatusData {
			st.DataAsOf = pr.asOf
			st.Agg = aggregate(t, p, append(fixtureRows(p), pr.extra...), w, end, fromExpires)
		}
		states = append(states, st)
	}
	return DecideAfterEnd(AfterEndContext{RunTime: s.run, End: end, FromExpires: fromExpires, CloseFrom: closeFrom,
		IdleDays: sh.IdlePeriodDays}, states)
}

// line returns the decision's line for provider, or the overall line for "".
func (d Decision) line(provider string) string {
	prefix := "after-end: "
	if provider != "" {
		prefix = "after-end " + provider + ": "
	}
	for i := len(d.Lines) - 1; i >= 0; i-- {
		l := d.Lines[i]
		if strings.HasPrefix(l, prefix) && !strings.HasPrefix(l, "after-end: no ended_at") {
			return l
		}
	}
	return ""
}

func check(t *testing.T, d Decision, want map[string]string, exit int) {
	t.Helper()
	for p, w := range want {
		if got := d.line(p); got != w {
			t.Errorf("line %q:\n got %s\nwant %s", p, got, w)
		}
	}
	if d.Exit != exit {
		t.Errorf("exit %d, want %d; lines:\n%s", d.Exit, exit, strings.Join(d.Lines, "\n"))
	}
}

const (
	closeBy        = "close by 2026-12-22T22:41:07Z"
	awsPassed      = "after-end aws: passed, 0 findings"
	gcpPassed      = "after-end gcp: passed, 0 findings"
	azureSettling  = "after-end azure: pending, 0 findings, data-settling until 2026-12-20T00:00:00Z"
	gcpCheckAgain  = "after-end gcp: pending, 0 findings, data-settling, check again after 24 h"
	azureBlobError = "after-end azure: error, az storage blob list failed, code AuthorizationPermissionMismatch"
)

var (
	awsLate = func() *Row {
		return awsRow(h("16", "01"), h("16", "02"), "Usage", kv("session", sid, "site", "aws1", "tenant", "platform"), "0.01")
	}
	azureLate = func() *Row {
		return azureRow("2026-12-16", kv("session", sid, "site", "az1", "tenant", "platform"), "0.05")
	}
	gcpLate = func() *Row { return gcpRow(h("16", "01"), h("16", "02"), sid, "gcp1", "platform", "0.01", "0") }
)

func TestAfterEndBase(t *testing.T) {
	d := base().decide(t)
	check(t, d, map[string]string{
		AWS:   awsPassed,
		Azure: azureSettling,
		GCP:   gcpCheckAgain,
		"":    "after-end: pending, next close after 2026-12-20T00:00:00Z, " + closeBy,
	}, ExitPending)
	if len(d.Lines) != 4 || d.State != StatePending {
		t.Errorf("lines %q, state %s", d.Lines, d.State)
	}
}

func TestAfterEndFindings(t *testing.T) {
	t.Run("aws row after the margin", func(t *testing.T) {
		s := base()
		s.provs[AWS].extra = []*Row{awsLate()}
		check(t, s.decide(t), map[string]string{
			AWS: "after-end aws: failed, 1 finding from 2026-12-16T01:00:00Z, sites aws1",
			"":  "after-end: failed, next close after 2026-12-20T00:00:00Z, " + closeBy,
		}, ExitFailed)
	})
	t.Run("azure row on the day after the end, while undecidable", func(t *testing.T) {
		s := base()
		s.provs[Azure].extra = []*Row{azureLate()}
		check(t, s.decide(t), map[string]string{Azure: "after-end azure: failed, 1 finding from 2026-12-16T00:00:00Z, sites az1"}, ExitFailed)
	})
	t.Run("google row after the margin, while undecidable", func(t *testing.T) {
		s := base()
		s.provs[GCP].extra = []*Row{gcpLate()}
		check(t, s.decide(t), map[string]string{GCP: "after-end gcp: failed, 1 finding from 2026-12-16T01:00:00Z, sites gcp1"}, ExitFailed)
	})
	t.Run("two findings, two sites", func(t *testing.T) {
		s := base()
		s.provs[AWS].extra = []*Row{
			awsRow(h("16", "03"), h("16", "04"), "Usage", kv("session", sid, "site", "aws9"), "0.01"),
			awsRow(h("16", "02"), h("16", "03"), "Usage", kv("session", sid, "site", "aws2"), "0.01"),
		}
		check(t, s.decide(t), map[string]string{AWS: "after-end aws: failed, 2 findings from 2026-12-16T02:00:00Z, sites aws2 unknown"}, ExitFailed)
	})
	t.Run("zero-cost and credit rows never fail", func(t *testing.T) {
		s := base()
		s.provs[AWS].extra = []*Row{
			awsRow(h("16", "01"), h("16", "02"), "Usage", kv("session", sid, "site", "aws1"), "0.00"),
			awsRow(h("16", "01"), h("16", "02"), "Credit", kv("session", sid, "site", "aws1"), "-0.01"),
		}
		check(t, s.decide(t), map[string]string{AWS: awsPassed}, ExitPending)
	})
	t.Run("ended at 23:00: a row at 01:00 fails", func(t *testing.T) {
		s := base()
		s.ended = at("2026-12-15T23:00:00Z")
		s.provs[AWS].extra = []*Row{awsLate()}
		check(t, s.decide(t), map[string]string{AWS: "after-end aws: failed, 1 finding from 2026-12-16T01:00:00Z, sites aws1"}, ExitFailed)
	})
	t.Run("ended at 23:00: a row at 00:00 passes", func(t *testing.T) {
		s := base()
		s.ended = at("2026-12-15T23:00:00Z")
		check(t, s.decide(t), map[string]string{AWS: awsPassed, "": "after-end: pending, next close after 2026-12-20T00:00:00Z, close by 2026-12-22T23:00:00Z"}, ExitPending)
	})
	t.Run("an aws finding fails while the tags aren't final", func(t *testing.T) {
		s := base()
		s.provs[AWS].tags = nil
		s.provs[AWS].extra = []*Row{awsLate()}
		check(t, s.decide(t), map[string]string{AWS: "after-end aws: failed, 1 finding from 2026-12-16T01:00:00Z, sites aws1"}, ExitFailed)
	})
}

func TestAfterEndTimes(t *testing.T) {
	t.Run("a second before the gcp time", func(t *testing.T) {
		s := base()
		s.run = at("2026-12-17T01:59:59Z")
		check(t, s.decide(t), map[string]string{GCP: "after-end gcp: pending, 0 findings, data-settling until 2026-12-17T02:00:00Z"}, ExitPending)
	})
	t.Run("at exactly the gcp time", func(t *testing.T) {
		s := base()
		s.run = at("2026-12-17T02:00:00Z")
		check(t, s.decide(t), map[string]string{GCP: gcpCheckAgain}, ExitPending)
	})
	t.Run("deferred until a time that has passed", func(t *testing.T) {
		s := base()
		s.provs[AWS].tags = &TagState{Read: true, KeysActive: true, Backfill: BackfillDeferred, EffectiveBy: at("2026-12-17T00:00:00Z")}
		check(t, s.decide(t), map[string]string{AWS: "after-end aws: pending, 0 findings, backfill-deferred, check again after 24 h"}, ExitPending)
	})
	t.Run("every provider measured", func(t *testing.T) {
		s := base()
		s.run = at("2026-12-20T02:00:00Z")
		s.provs[Azure].asOf = at("2026-12-20T01:00:00Z")
		s.provs[GCP].asOf = at("2026-12-17T03:00:00Z")
		check(t, s.decide(t), map[string]string{AWS: awsPassed, Azure: "after-end azure: passed, 0 findings", GCP: gcpPassed,
			"": "after-end: passed"}, ExitPassed)
	})
}

func TestAfterEndWithoutEndedAt(t *testing.T) {
	t.Run("past the expiry", func(t *testing.T) {
		s := base()
		s.ended = time.Time{}
		d := s.decide(t)
		check(t, d, map[string]string{
			AWS:   "after-end aws: pending, 0 findings, data-settling until 2026-12-17T08:00:00Z",
			Azure: "after-end azure: pending, 0 findings, data-settling until 2026-12-21T00:00:00Z",
			GCP:   "after-end gcp: pending, 0 findings, data-settling until 2026-12-17T08:00:00Z",
			"":    "after-end: pending, next close after 2026-12-21T00:00:00Z, close by 2026-12-22T18:00:00Z",
		}, ExitPending)
		if d.Lines[0] != "after-end: no ended_at, end from expires_at 2026-12-16T02:00:00Z" {
			t.Errorf("first line %q", d.Lines[0])
		}
	})
	findings := []struct {
		name     string
		provider string
		row      *Row
		want     string
	}{
		{"aws row after the margin and the cleanup lag", AWS, awsRow(h("16", "07"), h("16", "08"), "Usage", kv("session", sid, "site", "aws1"), "0.01"),
			"after-end aws: failed, 1 finding from 2026-12-16T07:00:00Z, sites aws1"},
		{"aws row within the cleanup lag", AWS, awsRow(h("16", "06"), h("16", "07"), "Usage", kv("session", sid, "site", "aws1"), "0.01"),
			"after-end aws: pending, 0 findings, data-settling until 2026-12-17T08:00:00Z"},
		{"azure row the day after the cutoff", Azure, azureRow("2026-12-17", kv("session", sid, "site", "az1"), "0.05"),
			"after-end azure: failed, 1 finding from 2026-12-17T00:00:00Z, sites az1"},
		{"azure row on the cutoff's day", Azure, azureRow("2026-12-16", kv("session", sid, "site", "az1"), "0.05"),
			"after-end azure: pending, 0 findings, data-settling until 2026-12-21T00:00:00Z"},
	}
	for _, c := range findings {
		t.Run(c.name, func(t *testing.T) {
			s := base()
			s.ended = time.Time{}
			s.provs[c.provider].extra = []*Row{c.row}
			if got := s.decide(t).line(c.provider); got != c.want {
				t.Errorf("got %s, want %s", got, c.want)
			}
		})
	}
	t.Run("before the expiry", func(t *testing.T) {
		s := base()
		s.ended = time.Time{}
		s.run = at("2026-12-16T01:00:00Z")
		d := s.decide(t)
		for _, pd := range d.Providers {
			if pd.State != StatePending {
				t.Errorf("%s: %s", pd.Provider, pd.Line)
			}
		}
		if d.Exit != ExitPending {
			t.Errorf("exit %d", d.Exit)
		}
	})
}

func TestAfterEndStale(t *testing.T) {
	cases := []struct {
		name string
		edit func(*scenario)
		want map[string]string
	}{
		{"azure 48 hours on is still settling", func(s *scenario) { s.run = at("2026-12-19T06:00:01Z") },
			map[string]string{Azure: azureSettling}},
		{"azure at exactly 72 hours", func(s *scenario) { s.run = at("2026-12-20T06:00:00Z") },
			map[string]string{Azure: "after-end azure: pending, 0 findings, data-settling, check again after 24 h"}},
		{"azure a second past 72 hours", func(s *scenario) { s.run = at("2026-12-20T06:00:01Z") },
			map[string]string{
				Azure: "after-end azure: pending, 0 findings, data-stale, data as of 2026-12-17T06:00:00Z, check the export",
				GCP:   "after-end gcp: pending, 0 findings, data-stale, data as of 2026-12-16T21:00:00Z, check the export",
				AWS:   awsPassed,
				"":    "after-end: pending, next close after 2026-12-21T06:00:01Z, " + closeBy,
			}},
		{"azure without data at 72 hours", func(s *scenario) { s.provs[Azure].status = StatusNoData; s.run = at("2026-12-18T22:41:07Z") },
			map[string]string{Azure: "after-end azure: pending, 0 findings, no-data, check again after 24 h"}},
		{"azure without data past 72 hours", func(s *scenario) { s.provs[Azure].status = StatusNoData; s.run = at("2026-12-18T22:41:08Z") },
			map[string]string{Azure: "after-end azure: pending, 0 findings, data-stale, no data delivered, check the export"}},
		{"aws past 48 hours", func(s *scenario) { s.provs[AWS].asOf = at("2026-12-16T01:00:00Z"); s.run = at("2026-12-18T01:00:01Z") },
			map[string]string{AWS: "after-end aws: pending, 0 findings, data-stale, data as of 2026-12-16T01:00:00Z, check the export"}},
		{"aws at exactly 48 hours", func(s *scenario) { s.provs[AWS].asOf = at("2026-12-16T01:00:00Z"); s.run = at("2026-12-18T01:00:00Z") },
			map[string]string{AWS: "after-end aws: pending, 0 findings, data-settling, check again after 24 h"}},
		{"aws without data", func(s *scenario) { s.provs[AWS].status = StatusNoData },
			map[string]string{AWS: "after-end aws: pending, 0 findings, no-data, check again after 24 h"}},
		{"aws without data at 48 hours", func(s *scenario) { s.provs[AWS].status = StatusNoData; s.run = at("2026-12-17T22:41:07Z") },
			map[string]string{AWS: "after-end aws: pending, 0 findings, no-data, check again after 24 h"}},
		{"aws without data past 48 hours", func(s *scenario) { s.provs[AWS].status = StatusNoData; s.run = at("2026-12-17T22:41:08Z") },
			map[string]string{AWS: "after-end aws: pending, 0 findings, data-stale, no data delivered, check the export"}},
		{"stale replaces backfill-settling but not keys-not-active", func(s *scenario) {
			s.provs[AWS].asOf = at("2026-12-16T01:00:00Z")
			s.provs[AWS].tags = &TagState{Read: true, Backfill: BackfillNotNeeded}
			s.run = at("2026-12-18T01:00:01Z")
		}, map[string]string{AWS: "after-end aws: pending, 0 findings, data-stale, data as of 2026-12-16T01:00:00Z, check the export, keys-not-active, check again after 24 h"}},
		{"stale replaces backfill-settling", func(s *scenario) {
			s.provs[AWS].asOf = at("2026-12-16T01:00:00Z")
			s.provs[AWS].tags = &TagState{Read: true, KeysActive: true, Backfill: BackfillCompleted, CompletedAt: at("2026-12-16T00:00:00Z")}
			s.run = at("2026-12-18T01:00:01Z")
		}, map[string]string{AWS: "after-end aws: pending, 0 findings, data-stale, data as of 2026-12-16T01:00:00Z, check the export"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := base()
			c.edit(s)
			check(t, s.decide(t), c.want, ExitPending)
		})
	}
}

func TestAfterEndCloseBy(t *testing.T) {
	t.Run("beyond close by", func(t *testing.T) {
		s := base()
		s.run = at("2026-12-22T00:00:00Z")
		check(t, s.decide(t), map[string]string{
			"": "after-end: pending, next close after 2026-12-23T00:00:00Z, " + closeBy + ", beyond-close-by",
		}, ExitPending)
	})
	t.Run("a provider still decidable before close by", func(t *testing.T) {
		s := base()
		s.run = at("2026-12-21T23:00:00Z")
		s.provs[AWS].tags = &TagState{Read: true, KeysActive: true, Backfill: BackfillCompleted, CompletedAt: at("2026-12-21T12:00:00Z")}
		s.provs[AWS].asOf = at("2026-12-21T20:00:00Z")
		s.provs[Azure].asOf = at("2026-12-19T23:00:00Z")
		s.provs[GCP].asOf = at("2026-12-21T20:00:00Z")
		check(t, s.decide(t), map[string]string{
			AWS:   "after-end aws: pending, 0 findings, backfill-settling until 2026-12-22T12:00:00Z",
			Azure: "after-end azure: pending, 0 findings, data-settling, check again after 24 h",
			GCP:   gcpPassed,
			"":    "after-end: pending, next close after 2026-12-22T23:00:00Z, " + closeBy + ", beyond-close-by, last useful close after 2026-12-22T12:00:00Z",
		}, ExitPending)
	})
}

func TestAfterEndErrors(t *testing.T) {
	blobError := func(s *scenario) {
		s.provs[Azure] = &prov{status: StatusError, detail: "az storage blob list failed, code AuthorizationPermissionMismatch"}
	}
	t.Run("only an error left undecided", func(t *testing.T) {
		s := base()
		s.run = at("2026-12-20T02:00:00Z")
		s.provs[GCP].asOf = at("2026-12-17T03:00:00Z")
		blobError(s)
		check(t, s.decide(t), map[string]string{AWS: awsPassed, GCP: gcpPassed, Azure: azureBlobError,
			"": "after-end: error, " + closeBy}, ExitError)
	})
	t.Run("one provider's read fails", func(t *testing.T) {
		s := base()
		blobError(s)
		check(t, s.decide(t), map[string]string{AWS: awsPassed, GCP: gcpCheckAgain, Azure: azureBlobError,
			"": "after-end: error, next close after 2026-12-18T06:30:00Z, " + closeBy}, ExitError)
	})
	t.Run("one provider's read fails beside a finding", func(t *testing.T) {
		s := base()
		blobError(s)
		s.provs[AWS].extra = []*Row{awsLate()}
		check(t, s.decide(t), map[string]string{"": "after-end: failed, next close after 2026-12-18T06:30:00Z, " + closeBy}, ExitFailed)
	})
	t.Run("hourly rows without a margin", func(t *testing.T) {
		s := base()
		s.provs[Azure].extra = []*Row{csvRow(Azure, h("15", "18"), h("15", "19"), "Usage", nil, "0.01")}
		check(t, s.decide(t), map[string]string{
			Azure: "after-end azure: error, contracts/cost-policy.yaml field cost_report.after_end_margin_hours.azure missing for hourly rows",
		}, ExitError)
	})
}

func TestAfterEndTagsNotFinal(t *testing.T) {
	active := func(st TagState) *TagState { st.Read, st.KeysActive = true, true; return &st }
	cases := []struct {
		name string
		tags *TagState
		want string
	}{
		{"no tag record", nil, "no-tag-record, check again after 24 h"},
		{"keys not active", &TagState{Read: true, Backfill: BackfillNotNeeded}, "keys-not-active, check again after 24 h"},
		{"deferred", active(TagState{Backfill: BackfillDeferred, EffectiveBy: at("2026-12-18T00:00:00Z")}), "backfill-deferred until 2026-12-18T00:00:00Z"},
		{"deferred without effective_by", active(TagState{Backfill: BackfillDeferred}), "backfill-deferred, check again after 24 h"},
		{"waiting", active(TagState{Backfill: BackfillWaiting, NextRequestAt: at("2026-12-18T01:00:00Z")}), "backfill-waiting until 2026-12-18T01:00:00Z"},
		{"waiting after a failure", active(TagState{Backfill: BackfillWaiting, NextRequestAt: at("2026-12-18T01:00:00Z"), PreviousFailed: true}),
			"backfill-failed until 2026-12-18T01:00:00Z"},
		{"requested", active(TagState{Backfill: BackfillRequested}), "backfill-requested, check again after 24 h"},
		{"requested after a failure", active(TagState{Backfill: BackfillRequested, PreviousFailed: true}), "backfill-failed, check again after 24 h"},
		{"error", active(TagState{Backfill: BackfillError}), "backfill-error, check again after 24 h"},
		{"completed, settling", active(TagState{Backfill: BackfillCompleted, CompletedAt: at("2026-12-16T12:00:00Z")}), "backfill-settling until 2026-12-17T12:00:00Z"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := base()
			s.provs[AWS].tags = c.tags
			check(t, s.decide(t), map[string]string{
				AWS: "after-end aws: pending, 0 findings, " + c.want,
				"":  "after-end: pending, next close after 2026-12-20T00:00:00Z, " + closeBy,
			}, ExitPending)
		})
	}
	t.Run("completed long enough before the data", func(t *testing.T) {
		s := base()
		s.provs[AWS].tags = active(TagState{Backfill: BackfillCompleted, CompletedAt: at("2026-12-16T02:00:00Z")})
		check(t, s.decide(t), map[string]string{AWS: awsPassed}, ExitPending)
	})
}

func TestCutoffs(t *testing.T) {
	c := MakeCutoffs(endedAt, false, 2, true, 3)
	if !c.HasHourly || !c.Hourly.Equal(at("2026-12-16T00:41:07Z")) || !c.Longer.Equal(endedAt) {
		t.Errorf("ended: %+v", c)
	}
	if e, ok := CheckEnd(AWS, c); !ok || !e.Equal(at("2026-12-16T02:00:00Z")) {
		t.Errorf("aws check end %v", e)
	}
	if e, ok := CheckEnd(Azure, c); !ok || !e.Equal(at("2026-12-17T00:00:00Z")) {
		t.Errorf("azure check end %v", e)
	}
	c = MakeCutoffs(expiresAt, true, 2, true, 3)
	if !c.Hourly.Equal(at("2026-12-16T07:00:00Z")) || !c.Longer.Equal(at("2026-12-16T05:00:00Z")) {
		t.Errorf("expired: %+v", c)
	}
	if e, _ := CheckEnd(GCP, c); !e.Equal(at("2026-12-16T08:00:00Z")) {
		t.Errorf("gcp check end on an hour boundary %v", e)
	}
	if e, _ := CheckEnd(Azure, c); !e.Equal(at("2026-12-18T00:00:00Z")) {
		t.Errorf("azure check end %v", e)
	}
	if e, _ := CheckEnd(Azure, MakeCutoffs(at("2026-12-16T00:00:00Z"), false, 0, false, 3)); !e.Equal(at("2026-12-17T00:00:00Z")) {
		t.Errorf("azure check end on a day boundary %v", e)
	}
	if _, ok := CheckEnd(AWS, MakeCutoffs(endedAt, false, 0, false, 3)); ok {
		t.Error("an hourly provider without a margin has a check end")
	}
}
