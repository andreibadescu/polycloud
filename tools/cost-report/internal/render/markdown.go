package render

import (
	"strings"

	"github.com/andreibadescu/polycloud/tools/cost-report/internal/cost"
)

// tagsSentence explains, for each reason, why AWS's figures are estimated (plan 3.8).
var tagsSentence = map[string]string{
	cost.ReasonNoTagRecord:       "its tag activation record is missing or unreadable",
	cost.ReasonKeysNotActive:     "not every cost allocation tag key is active yet",
	cost.ReasonBackfillDeferred:  "the tag backfill waits until the tags' activation has taken effect",
	cost.ReasonBackfillWaiting:   "the tag backfill waits for AWS's limit of one request a day",
	cost.ReasonBackfillFailed:    "AWS's last tag backfill failed",
	cost.ReasonBackfillRequested: "the tag backfill hasn't finished yet",
	cost.ReasonBackfillError:     "the last tag backfill call failed",
	cost.ReasonBackfillSettling:  "the tag backfill hasn't reached the data yet",
}

type markdown struct {
	b strings.Builder
}

func (m *markdown) para(parts ...string) {
	m.b.WriteString(strings.Join(parts, " "))
	m.b.WriteString("\n\n")
}

// table writes a figure table: every row carries the label and the data timestamp (D2).
func (m *markdown) table(first, label, asOf string, lines []cost.Line) {
	m.b.WriteString("| " + first + " | Before credits | After credits | Label | Data as of |\n|---|---|---|---|---|\n")
	for _, l := range lines {
		m.b.WriteString("| " + l.Name + " | " + cost.FormatAmount(l.Before, markdownPlaces) + " | " +
			cost.FormatAmount(l.After, markdownPlaces) + " | " + label + " | " + asOf + " |\n")
	}
	m.b.WriteString("\n")
}

// currency gives the currency sentence, with COST-1's cap's currency when it differs.
func currency(code, policy string) string {
	s := "Currency: " + code + "."
	if code != policy {
		s += " COST-1's cap is in " + policy + "."
	}
	return s
}

// Markdown renders cost.md.
func Markdown(r *Report) []byte {
	m := &markdown{}
	m.para("# Cost report: session " + r.Session)
	end := "The session ended at " + cost.FormatTime(r.EndedAt) + "."
	if !r.Ended {
		end = "The record has no end, so its expiry, " + cost.FormatTime(r.ExpiresAt) + ", stands in for it."
	}
	m.para("Window "+cost.FormatTime(r.Start)+" to "+cost.FormatTime(r.End)+".", end,
		"Written at "+cost.FormatTime(r.WrittenAt)+".")
	m.para("Before credits is the cost before any credit is applied, refunds and tax included.",
		"After credits adds the credits in the provider's data.")
	m.para("Untagged period charges are untagged charges for periods longer than a day, such as monthly tax or fees,",
		"which every session in that period sees, so no total includes them.")
	for _, p := range r.Providers {
		m.para("## " + p.Provider)
		switch p.Status {
		case cost.StatusError:
			m.para("Its data couldn't be read in this run; the run's output says why.")
			continue
		case cost.StatusNoData:
			m.para("No export data has been delivered yet.")
			continue
		}
		source := "Source: " + p.Source + "."
		if p.FallbackReason != "" {
			source = "Source: " + p.Source + ", fallback reason " + p.FallbackReason + "."
		}
		m.para(source, currency(p.Currency, r.PolicyCurrency))
		if p.Provider == cost.Azure {
			m.para("Azure's cost data leaves out credits, so its figures after credits equal those before.",
				"Its unattributed line covers whole UTC days.")
		}
		if p.Provider == cost.AWS && !p.TagsFinal {
			m.para("AWS's figures are estimated because " + tagsSentence[p.TagsReason] + ".")
		}
		label, asOf := cost.Label(p.Measured), cost.FormatTime(p.DataAsOf)
		m.table("Site", label, asOf, append(append([]cost.Line(nil), p.Sites...), p.Total, p.Unattributed, p.PeriodCharges))
		m.table("Tenant", label, asOf, append(append([]cost.Line(nil), p.Tenants...), p.Total))
	}
	m.para("## All providers")
	t := r.Totals
	switch {
	case t.Omitted == cost.OmittedProviderError:
		m.para("No totals: a provider's data couldn't be read in this run.")
	case t.Omitted == cost.OmittedCurrenciesDiffer:
		m.para("No totals: the providers bill in different currencies.")
	case !t.HasData:
		m.para("No totals: no provider in this report has data.")
	default:
		m.para(currency(t.Currency, r.PolicyCurrency))
		m.table("Total", cost.Label(t.Measured), cost.FormatTime(t.DataAsOf), []cost.Line{t.Total, t.Unattributed})
	}
	m.b.WriteString("Figures are rounded from exact sums, so rows may not add up to the cent.\n")
	return []byte(m.b.String())
}
