package render

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andreibadescu/polycloud/tools/cost-report/internal/contracts"
	"github.com/andreibadescu/polycloud/tools/cost-report/internal/cost"
	"github.com/andreibadescu/polycloud/tools/cost-report/internal/source"
)

// The fixture session of plan 3.17, read from the fixture files through the source readers, as the report command
// will: AWS's manifest was last modified at 2026-12-17T03:00:00Z and Azure's at 2026-12-17T06:00:00Z, and AWS's
// tags are final (the seven keys active, the backfill not needed).

const (
	repo       = "../../../../"
	testdata   = "../../testdata/"
	recordPath = testdata + "records/s-20261215-01/run.yaml"
)

func at(s string) time.Time {
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return v.UTC()
}

var baseRun = at("2026-12-17T06:30:00Z")

// variant changes the fixture's report.
type variant struct {
	run       time.Time
	record    string            // the record's path, the fixture's by default
	gcpSource string            // focus by default
	fallback  string            // the standard source's fallback reason
	status    map[string]string // a provider's status other than data
	awsTags   *cost.TagState
	currency  map[string]string // a provider's rows' currency
	asOf      map[string]time.Time
}

func build(t *testing.T, v variant) *Report {
	t.Helper()
	sh, err := contracts.LoadShared(repo)
	if err != nil {
		t.Fatal(err)
	}
	path := recordPath
	if v.record != "" {
		path = v.record
	}
	rec, err := contracts.ReadRecord(path, sh.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	run := baseRun
	if !v.run.IsZero() {
		run = v.run
	}
	end, src := rec.End()
	w, endSource := cost.SessionWindow(rec.StartedAt, end, src, run)
	tags := &cost.TagState{Read: true, KeysActive: true, Backfill: cost.BackfillNotNeeded}
	if v.awsTags != nil {
		tags = v.awsTags
	}
	r := &Report{Session: rec.ID, Start: rec.StartedAt, End: w.End, Ended: rec.HasEnded, EndedAt: rec.EndedAt,
		ExpiresAt: rec.ExpiresAt, EndSource: endSource, WrittenAt: run, PolicyCurrency: sh.Currency}
	for _, p := range cost.Providers {
		if !rec.HasCloud(p) {
			continue
		}
		if s := v.status[p]; s != "" {
			r.Providers = append(r.Providers, cost.Result{Provider: p, Status: s})
			continue
		}
		margin, has := sh.Margins[p]
		agg := cost.NewAggregate(p, cost.NewAttributor(rec.ID, sh), w, cost.MakeCutoffs(end, src == contracts.EndFromExpiresAt, margin, has, sh.MaxStalenessHours))
		emit := agg.Add
		if c := v.currency[p]; c != "" {
			emit = func(row *cost.Row) error { row.Currency = c; return agg.Add(row) }
		}
		var rd cost.Read
		switch p {
		case cost.AWS:
			readCSV(t, testdata+"aws/focus.csv", p, w, emit)
			rd = cost.Read{Source: "focus-1.2", DataAsOf: at("2026-12-17T03:00:00Z"), Tags: tags}
		case cost.Azure:
			readCSV(t, testdata+"azure/focus.csv", p, w, emit)
			rd = cost.Read{Source: "focus", DataAsOf: at("2026-12-17T06:00:00Z")}
		case cost.GCP:
			gs := source.SourceFocus
			if v.gcpSource != "" {
				gs = v.gcpSource
			}
			rows, err := os.ReadFile(testdata + "gcp/" + gs + "-rows.json")
			if err != nil {
				t.Fatal(err)
			}
			if err := source.ReadGCPRows(rows, gs, w.Start, w.RunTime, emit); err != nil {
				t.Fatal(err)
			}
			asOfData, err := os.ReadFile(testdata + "gcp/" + gs + "-as-of.json")
			if err != nil {
				t.Fatal(err)
			}
			asOf, ok, err := source.ReadGCPAsOf(asOfData, gs)
			if err != nil || !ok {
				t.Fatalf("as of: %v %v", ok, err)
			}
			rd = cost.Read{Source: gs, FallbackReason: v.fallback, DataAsOf: asOf}
		}
		if a, ok := v.asOf[p]; ok {
			rd.DataAsOf = a
		}
		r.Providers = append(r.Providers, agg.Result(rd, cost.ReportContext{RunTime: run, End: end, RecordSites: rec.Sites, Shared: sh}))
	}
	r.Totals = cost.ComputeTotals(r.Providers, sh.Currency)
	return r
}

func readCSV(t *testing.T, path, provider string, w cost.Window, emit func(*cost.Row) error) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := source.ReadFOCUSCSV(f, provider, provider+" data file 1 of 1, 2026-12", w.Start, w.RunTime, emit); err != nil {
		t.Fatal(err)
	}
}

// recordCopy writes the fixture record with edit applied, and returns its path.
func recordCopy(t *testing.T, edit func(string) string) string {
	t.Helper()
	data, err := os.ReadFile(recordPath)
	if err != nil {
		t.Fatal(err)
	}
	text := edit(string(data))
	if text == string(data) {
		t.Fatal("the edit changed nothing")
	}
	p := filepath.Join(t.TempDir(), "run.yaml")
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func golden(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(testdata + "golden/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func denylist(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile(testdata + "denylist.txt")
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
