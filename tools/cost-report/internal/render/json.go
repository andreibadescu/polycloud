// Package render writes the session's cost report as cost.json and cost.md (cost-report plan 3.15). Both hold only
// provider names, site and tenant codes from the contracts, unknown, amounts, currency codes, labels, timestamps,
// the session ID, source names, fallback reasons, end sources and tag reasons.
package render

import (
	"encoding/json"
	"time"

	"github.com/andreibadescu/polycloud/tools/cost-report/internal/cost"
)

// Report is everything the two files show.
type Report struct {
	Session        string
	Start          time.Time // the session's started_at
	End            time.Time // the window end: the earlier of the session's end and the run's time
	Ended          bool      // the record has ended_at
	EndedAt        time.Time
	ExpiresAt      time.Time
	EndSource      string // ended_at, expires_at or run-time
	WrittenAt      time.Time
	PolicyCurrency string        // the cost policy's currency, in which COST-1's cap is set
	Providers      []cost.Result // in the order aws, azure, gcp, those in the record's clouds only
	Totals         cost.Totals
}

// amountPlaces are the decimal places of each file's amounts.
const (
	jsonPlaces     = 10
	markdownPlaces = 2
)

type jsonAmounts struct {
	Before string `json:"before_credits"`
	After  string `json:"after_credits"`
}

type jsonSite struct {
	Site   string `json:"site"`
	Before string `json:"before_credits"`
	After  string `json:"after_credits"`
}

type jsonTenant struct {
	Tenant string `json:"tenant"`
	Before string `json:"before_credits"`
	After  string `json:"after_credits"`
}

type jsonProvider struct {
	Provider       string        `json:"provider"`
	Status         string        `json:"status"`
	Source         string        `json:"source,omitempty"`
	FallbackReason string        `json:"fallback_reason,omitempty"`
	Currency       string        `json:"currency,omitempty"`
	Label          string        `json:"label,omitempty"`
	DataAsOf       string        `json:"data_as_of,omitempty"`
	CreditsInData  *bool         `json:"credits_in_data,omitempty"`
	TagsFinal      *bool         `json:"tags_final,omitempty"`
	TagsReason     string        `json:"tags_reason,omitempty"`
	Sites          *[]jsonSite   `json:"sites,omitempty"`
	Tenants        *[]jsonTenant `json:"tenants,omitempty"`
	Total          *jsonAmounts  `json:"total,omitempty"`
	Unattributed   *jsonAmounts  `json:"unattributed,omitempty"`
	PeriodCharges  *jsonAmounts  `json:"period_charges,omitempty"`
}

type jsonWindow struct {
	Start     string `json:"start"`
	End       string `json:"end"`
	Ended     bool   `json:"ended"`
	EndSource string `json:"end_source"`
}

type jsonTotals struct {
	Currency     string      `json:"currency"`
	Label        string      `json:"label"`
	DataAsOf     *string     `json:"data_as_of"`
	Total        jsonAmounts `json:"total"`
	Unattributed jsonAmounts `json:"unattributed"`
}

type jsonOmitted struct {
	Omitted string `json:"omitted"`
}

type jsonReport struct {
	Version   int            `json:"version"`
	Session   string         `json:"session"`
	Window    jsonWindow     `json:"window"`
	WrittenAt string         `json:"written_at"`
	Providers []jsonProvider `json:"providers"`
	Totals    any            `json:"totals"`
}

func amounts(l cost.Line) jsonAmounts {
	return jsonAmounts{Before: cost.FormatAmount(l.Before, jsonPlaces), After: cost.FormatAmount(l.After, jsonPlaces)}
}

func provider(r cost.Result) jsonProvider {
	p := jsonProvider{Provider: r.Provider, Status: r.Status}
	if r.Status != cost.StatusData {
		return p
	}
	p.Source = r.Source
	p.FallbackReason = r.FallbackReason
	p.Currency = r.Currency
	p.Label = cost.Label(r.Measured)
	p.DataAsOf = cost.FormatTime(r.DataAsOf)
	credits := r.CreditsInData
	p.CreditsInData = &credits
	if r.Provider == cost.AWS {
		final := r.TagsFinal
		p.TagsFinal = &final
		p.TagsReason = r.TagsReason
	}
	sites := make([]jsonSite, 0, len(r.Sites))
	for _, l := range r.Sites {
		a := amounts(l)
		sites = append(sites, jsonSite{Site: l.Name, Before: a.Before, After: a.After})
	}
	tenants := make([]jsonTenant, 0, len(r.Tenants))
	for _, l := range r.Tenants {
		a := amounts(l)
		tenants = append(tenants, jsonTenant{Tenant: l.Name, Before: a.Before, After: a.After})
	}
	total, unattributed, period := amounts(r.Total), amounts(r.Unattributed), amounts(r.PeriodCharges)
	p.Sites, p.Tenants = &sites, &tenants
	p.Total, p.Unattributed, p.PeriodCharges = &total, &unattributed, &period
	return p
}

// JSON renders cost.json, version 1, with amounts as decimal strings to 10 places.
func JSON(r *Report) []byte {
	out := jsonReport{
		Version: 1,
		Session: r.Session,
		Window: jsonWindow{
			Start:     cost.FormatTime(r.Start),
			End:       cost.FormatTime(r.End),
			Ended:     r.Ended,
			EndSource: r.EndSource,
		},
		WrittenAt: cost.FormatTime(r.WrittenAt),
		Providers: make([]jsonProvider, 0, len(r.Providers)),
	}
	for _, p := range r.Providers {
		out.Providers = append(out.Providers, provider(p))
	}
	t := r.Totals
	if t.Omitted != "" {
		out.Totals = jsonOmitted{Omitted: t.Omitted}
	} else {
		totals := jsonTotals{Currency: t.Currency, Label: cost.Label(t.Measured), Total: amounts(t.Total),
			Unattributed: amounts(t.Unattributed)}
		if t.HasData {
			asOf := cost.FormatTime(t.DataAsOf)
			totals.DataAsOf = &asOf
		}
		out.Totals = totals
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		// Every value is a string, a number or a bool, so marshalling can't fail.
		panic("render: cost.json: " + err.Error())
	}
	return append(data, '\n')
}
