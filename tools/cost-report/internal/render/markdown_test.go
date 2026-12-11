package render

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/andreibadescu/polycloud/tools/cost-report/internal/cost"
	"github.com/andreibadescu/polycloud/tools/cost-report/internal/source"
)

// TestGoldenMarkdown: the fixture gives the hand-written golden cost.md byte for byte.
func TestGoldenMarkdown(t *testing.T) {
	got := string(Markdown(build(t, variant{})))
	if want := golden(t, "cost.md"); got != want {
		t.Errorf("cost.md differs from the golden file:\n%s", got)
	}
	std := string(Markdown(build(t, variant{gcpSource: source.SourceStandard, fallback: "focus-missing"})))
	want := strings.Replace(golden(t, "cost.md"), "## gcp\n\nSource: focus.", "## gcp\n\nSource: standard, fallback reason focus-missing.", 1)
	if std != want {
		t.Errorf("standard source:\n%s", std)
	}
}

var (
	amountRe = regexp.MustCompile(`^-?[0-9]+\.[0-9]{2}$`)
	tsRe     = regexp.MustCompile(`^20[0-9]{2}-(0[1-9]|1[0-2])-(0[1-9]|[12][0-9]|3[01])T([01][0-9]|2[0-3]):[0-5][0-9]:[0-5][0-9]Z$`)
)

// everyFigureLabelled parses a cost.md and checks that every table row holding an amount has a label and a
// timestamp (D2). It returns the number of such rows.
func everyFigureLabelled(t *testing.T, md string) int {
	t.Helper()
	rows := 0
	for i, line := range strings.Split(md, "\n") {
		if !strings.HasPrefix(line, "|") || strings.HasPrefix(line, "|---") {
			continue
		}
		cells := strings.Split(strings.Trim(line, "|"), "|")
		for j := range cells {
			cells[j] = strings.TrimSpace(cells[j])
		}
		hasAmount := false
		for _, c := range cells {
			if amountRe.MatchString(c) {
				hasAmount = true
			}
		}
		if !hasAmount {
			if cells[len(cells)-1] != "Data as of" {
				t.Errorf("line %d: a table row with no amount that isn't a header: %q", i+1, line)
			}
			continue
		}
		rows++
		label, ts := false, false
		for _, c := range cells {
			label = label || c == cost.LabelMeasured || c == cost.LabelEstimated
			ts = ts || tsRe.MatchString(c)
		}
		if !label || !ts {
			t.Errorf("line %d: an amount without a label and a timestamp: %q", i+1, line)
		}
	}
	return rows
}

func TestEveryFigureLabelled(t *testing.T) {
	if n := everyFigureLabelled(t, golden(t, "cost.md")); n != 28 {
		t.Errorf("the golden cost.md has %d figure rows, want 28", n)
	}
	for name, v := range variants(t) {
		t.Run(name, func(t *testing.T) {
			everyFigureLabelled(t, string(Markdown(build(t, v))))
		})
	}
}

// variants are the report's other forms, for the checks that hold for every report.
func variants(t *testing.T) map[string]variant {
	final := variant{run: at("2026-12-20T02:00:00Z"), asOf: map[string]time.Time{cost.Azure: at("2026-12-20T01:00:00Z"), cost.GCP: at("2026-12-17T03:00:00Z")}}
	noEnd := recordCopy(t, func(s string) string { return strings.Replace(s, "ended_at: \"2026-12-15T22:41:07Z\"\n", "", 1) })
	return map[string]variant{
		"base":             {},
		"standard source":  {gcpSource: source.SourceStandard, fallback: "focus-schema-changed"},
		"provider error":   {status: map[string]string{cost.Azure: cost.StatusError}},
		"no data":          {status: map[string]string{cost.AWS: cost.StatusNoData, cost.Azure: cost.StatusNoData, cost.GCP: cost.StatusNoData}},
		"aws not final":    {awsTags: &cost.TagState{Read: true, KeysActive: true, Backfill: cost.BackfillWaiting}},
		"currencies":       {currency: map[string]string{cost.Azure: "EUR"}},
		"all in one":       {currency: map[string]string{cost.AWS: "EUR", cost.Azure: "EUR", cost.GCP: "EUR"}},
		"no ended_at":      {record: noEnd},
		"before expiry":    {record: noEnd, run: at("2026-12-16T01:00:00Z")},
		"everything final": final,
	}
}

func TestMarkdownVariants(t *testing.T) {
	cases := []struct {
		name  string
		v     variant
		wants []string
	}{
		{"provider error", variant{status: map[string]string{cost.Azure: cost.StatusError}}, []string{
			"## azure\n\nIts data couldn't be read in this run; the run's output says why.\n\n## gcp",
			"## All providers\n\nNo totals: a provider's data couldn't be read in this run.\n\n",
		}},
		{"no data", variant{status: map[string]string{cost.GCP: cost.StatusNoData}}, []string{
			"## gcp\n\nNo export data has been delivered yet.\n\n## All providers\n\nCurrency: USD.\n\n",
			"| Session total | 3.17 | 2.97 | estimated | 2026-12-17T03:00:00Z |",
		}},
		{"nothing delivered", variant{status: map[string]string{cost.AWS: cost.StatusNoData, cost.Azure: cost.StatusNoData, cost.GCP: cost.StatusNoData}}, []string{
			"## All providers\n\nNo totals: no provider in this report has data.\n\n",
		}},
		{"aws not final", variant{awsTags: &cost.TagState{Read: true, KeysActive: true, Backfill: cost.BackfillCompleted, CompletedAt: at("2026-12-16T12:00:00Z")}}, []string{
			"Source: focus-1.2. Currency: USD.\n\nAWS's figures are estimated because the tag backfill hasn't reached the data yet.\n\n",
			"| aws1 | 1.52 | 1.32 | estimated | 2026-12-17T03:00:00Z |",
		}},
		{"currencies differ", variant{currency: map[string]string{cost.GCP: "EUR"}}, []string{
			"Source: focus. Currency: EUR. COST-1's cap is in USD.",
			"No totals: the providers bill in different currencies.",
		}},
		{"expires_at stands in", variant{record: recordCopy(t, func(s string) string {
			return strings.Replace(s, "ended_at: \"2026-12-15T22:41:07Z\"\n", "", 1)
		})}, []string{
			"Window 2026-12-15T18:00:00Z to 2026-12-16T02:00:00Z. The record has no end, so its expiry, 2026-12-16T02:00:00Z, stands in for it. Written at 2026-12-17T06:30:00Z.",
		}},
		{"everything final", variants(t)["everything final"], []string{
			"| az1 | 1.30 | 1.30 | measured | 2026-12-20T01:00:00Z |",
			"| Session total | 4.87 | 4.37 | measured | 2026-12-17T03:00:00Z |",
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			md := string(Markdown(build(t, c.v)))
			for _, w := range c.wants {
				if !strings.Contains(md, w) {
					t.Errorf("cost.md lacks %q:\n%s", w, md)
				}
			}
		})
	}
	for reason, sentence := range tagsSentence {
		if sentence == "" || strings.ContainsAny(sentence, "|\n") {
			t.Errorf("reason %s: sentence %q", reason, sentence)
		}
	}
	for _, r := range []string{cost.ReasonNoTagRecord, cost.ReasonKeysNotActive, cost.ReasonBackfillDeferred, cost.ReasonBackfillWaiting,
		cost.ReasonBackfillFailed, cost.ReasonBackfillRequested, cost.ReasonBackfillError, cost.ReasonBackfillSettling} {
		if tagsSentence[r] == "" {
			t.Errorf("no sentence for %s", r)
		}
	}
}

// TestPublicOutput finds no deny-list entry in either file, for the fixture and every variant.
func TestPublicOutput(t *testing.T) {
	deny := denylist(t)
	if len(deny) == 0 {
		t.Fatal("empty deny list")
	}
	for name, v := range variants(t) {
		t.Run(name, func(t *testing.T) {
			r := build(t, v)
			for file, out := range map[string]string{"cost.json": string(JSON(r)), "cost.md": string(Markdown(r))} {
				for _, d := range deny {
					if strings.Contains(out, d) {
						t.Errorf("%s holds the deny-list entry %q", file, d)
					}
				}
			}
		})
	}
}
