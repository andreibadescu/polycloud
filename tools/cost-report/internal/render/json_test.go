package render

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/andreibadescu/polycloud/tools/cost-report/internal/cost"
	"github.com/andreibadescu/polycloud/tools/cost-report/internal/source"
)

// TestGoldenJSON: the fixture gives the hand-written golden cost.json byte for byte.
func TestGoldenJSON(t *testing.T) {
	got := string(JSON(build(t, variant{})))
	if want := golden(t, "cost.json"); got != want {
		t.Errorf("cost.json differs from the golden file:\n%s", got)
	}
}

// TestStandardSourceJSON: the standard export gives the same figures, with its source and fallback reason.
func TestStandardSourceJSON(t *testing.T) {
	got := string(JSON(build(t, variant{gcpSource: source.SourceStandard, fallback: "focus-missing"})))
	want := golden(t, "cost.json")
	i := strings.LastIndex(want, `"source": "focus",`)
	want = want[:i] + `"source": "standard",` + "\n      " + `"fallback_reason": "focus-missing",` + want[i+len(`"source": "focus",`):]
	if got != want {
		t.Errorf("standard source:\n%s", got)
	}
}

func decode(t *testing.T, data []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func providerOf(t *testing.T, m map[string]any, name string) map[string]any {
	t.Helper()
	for _, p := range m["providers"].([]any) {
		if pm := p.(map[string]any); pm["provider"] == name {
			return pm
		}
	}
	t.Fatalf("no provider %s", name)
	return nil
}

func TestJSONVariants(t *testing.T) {
	t.Run("a provider error", func(t *testing.T) {
		m := decode(t, JSON(build(t, variant{status: map[string]string{cost.Azure: cost.StatusError}})))
		az := providerOf(t, m, cost.Azure)
		if len(az) != 2 || az["status"] != "error" {
			t.Errorf("azure: %v", az)
		}
		if totals := m["totals"].(map[string]any); len(totals) != 1 || totals["omitted"] != "provider-error" {
			t.Errorf("totals: %v", totals)
		}
		if aws := providerOf(t, m, cost.AWS); aws["label"] != "measured" {
			t.Errorf("aws: %v", aws)
		}
	})
	t.Run("no data", func(t *testing.T) {
		m := decode(t, JSON(build(t, variant{status: map[string]string{cost.GCP: cost.StatusNoData}})))
		if gcp := providerOf(t, m, cost.GCP); len(gcp) != 2 || gcp["status"] != "no-data" {
			t.Errorf("gcp: %v", gcp)
		}
		totals := m["totals"].(map[string]any)
		if totals["label"] != "estimated" || totals["data_as_of"] != "2026-12-17T03:00:00Z" ||
			totals["total"].(map[string]any)["before_credits"] != "3.1700000000" {
			t.Errorf("totals: %v", totals)
		}
	})
	t.Run("aws tags not final", func(t *testing.T) {
		m := decode(t, JSON(build(t, variant{awsTags: &cost.TagState{Read: true, KeysActive: true, Backfill: cost.BackfillCompleted,
			CompletedAt: at("2026-12-16T12:00:00Z")}})))
		aws := providerOf(t, m, cost.AWS)
		if aws["label"] != "estimated" || aws["tags_final"] != false || aws["tags_reason"] != "backfill-settling" {
			t.Errorf("aws: %v", aws)
		}
	})
	t.Run("currencies differ", func(t *testing.T) {
		m := decode(t, JSON(build(t, variant{currency: map[string]string{cost.GCP: "EUR"}})))
		if totals := m["totals"].(map[string]any); totals["omitted"] != "currencies-differ" {
			t.Errorf("totals: %v", totals)
		}
		if gcp := providerOf(t, m, cost.GCP); gcp["currency"] != "EUR" {
			t.Errorf("gcp: %v", gcp)
		}
	})
	t.Run("expires_at stands in", func(t *testing.T) {
		path := recordCopy(t, func(s string) string { return strings.Replace(s, "ended_at: \"2026-12-15T22:41:07Z\"\n", "", 1) })
		m := decode(t, JSON(build(t, variant{record: path})))
		w := m["window"].(map[string]any)
		if w["ended"] != false || w["end_source"] != "expires_at" || w["end"] != "2026-12-16T02:00:00Z" {
			t.Errorf("window: %v", w)
		}
		if totals := m["totals"].(map[string]any); totals["total"].(map[string]any)["before_credits"] != "4.8700000000" {
			t.Errorf("totals: %v", totals)
		}
	})
	t.Run("run before the expiry", func(t *testing.T) {
		path := recordCopy(t, func(s string) string { return strings.Replace(s, "ended_at: \"2026-12-15T22:41:07Z\"\n", "", 1) })
		m := decode(t, JSON(build(t, variant{record: path, run: at("2026-12-16T01:00:00Z")})))
		w := m["window"].(map[string]any)
		if w["end_source"] != "run-time" || w["end"] != "2026-12-16T01:00:00Z" {
			t.Errorf("window: %v", w)
		}
		for _, p := range []string{cost.AWS, cost.Azure, cost.GCP} {
			if pm := providerOf(t, m, p); pm["label"] != "estimated" {
				t.Errorf("%s: %v", p, pm["label"])
			}
		}
	})
	t.Run("no clouds", func(t *testing.T) {
		path := recordCopy(t, func(s string) string { return strings.Replace(s, "clouds:\n  - aws\n  - azure\n  - gcp\n", "", 1) })
		m := decode(t, JSON(build(t, variant{record: path})))
		if ps := m["providers"].([]any); len(ps) != 0 {
			t.Errorf("providers: %v", ps)
		}
		totals := m["totals"].(map[string]any)
		if totals["data_as_of"] != nil || totals["currency"] != "USD" || totals["label"] != "estimated" {
			t.Errorf("totals: %v", totals)
		}
	})
}
