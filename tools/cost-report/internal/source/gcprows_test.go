package source

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/andreibadescu/polycloud/tools/cost-report/internal/cost"
)

func TestGCPFixtures(t *testing.T) {
	want := "gcp1 1.65/1.35; unknown 0.05/0.05 | platform 1.20/0.90; shop 0.05/0.05; social 0.45/0.45 | 1.70/1.40 | 0.03/0.02 | 0.12/0.12"
	for _, source := range []string{SourceFocus, SourceStandard} {
		t.Run(source, func(t *testing.T) {
			data, err := os.ReadFile("../../testdata/gcp/" + source + "-rows.json")
			if err != nil {
				t.Fatal(err)
			}
			a := newAggregate(t, cost.GCP)
			var rows []*cost.Row
			err = ReadGCPRows(data, source, started, baseRun, func(r *cost.Row) error {
				rows = append(rows, r)
				return a.Add(r)
			})
			if err != nil {
				t.Fatal(err)
			}
			if len(rows) != 6 {
				t.Errorf("%d rows", len(rows))
			}
			if got := figures(a); got != want {
				t.Errorf("got  %s\nwant %s", got, want)
			}
			g1 := rows[0]
			if cost.FormatAmount(g1.Gross, 2) != "1.20" || cost.FormatAmount(g1.Credit, 2) != "-0.30" || g1.Provider != cost.GCP {
				t.Errorf("G1: gross %v credit %v", g1.Gross, g1.Credit)
			}
			if rows[2].Session.Set || rows[5].Site.Set {
				t.Error("null and absent labels read as values")
			}
			asOfData, err := os.ReadFile("../../testdata/gcp/" + source + "-as-of.json")
			if err != nil {
				t.Fatal(err)
			}
			asOf, ok, err := ReadGCPAsOf(asOfData, source)
			if err != nil || !ok || !asOf.Equal(at("2026-12-16T21:00:00Z")) {
				t.Errorf("as of %v %v %v", asOf, ok, err)
			}
		})
	}
}

func TestGCPRowsForms(t *testing.T) {
	collect := func(data, source string) ([]*cost.Row, error) {
		var rows []*cost.Row
		err := ReadGCPRows([]byte(data), source, started, baseRun, func(r *cost.Row) error { rows = append(rows, r); return nil })
		return rows, err
	}
	for _, empty := range []string{"", " \n", "[]"} {
		if rows, err := collect(empty, SourceFocus); err != nil || len(rows) != 0 {
			t.Errorf("%q: %d rows, %v", empty, len(rows), err)
		}
	}
	row := `{"period_start":"2026-12-15T18:00:00Z","period_end":"2026-12-15T19:00:00Z","currency":"USD","session":"s-20261215-01,s-20261215-01","net":"1","credits":"-0.5","extra":"x"}`
	rows, err := collect("["+row+"]", SourceFocus)
	if err != nil || len(rows) != 1 || rows[0].Session.Value != "s-20261215-01,s-20261215-01" || cost.FormatAmount(rows[0].Gross, 1) != "1.5" {
		t.Errorf("a duplicated label: %+v %v", rows, err)
	}
	out := `{"period_start":"2026-12-17T06:30:00Z","period_end":"2026-12-17T07:30:00Z","currency":"USD","net":"1","credits":"0"}`
	if rows, err := collect("["+out+"]", SourceFocus); err != nil || len(rows) != 0 {
		t.Errorf("a row after the read range: %d rows, %v", len(rows), err)
	}
}

func TestGCPRowsErrors(t *testing.T) {
	good := map[string]string{"period_start": `"2026-12-15T18:00:00Z"`, "period_end": `"2026-12-15T19:00:00Z"`, "currency": `"USD"`,
		"net": `"1"`, "credits": `"0"`, "session": `"s-20261215-01"`}
	build := func(change map[string]string) string {
		var parts []string
		for _, k := range []string{"period_start", "period_end", "currency", "net", "credits", "session"} {
			v, ok := change[k]
			if !ok {
				v = good[k]
			}
			if v != "-" {
				parts = append(parts, `"`+k+`":`+v)
			}
		}
		return "[{" + strings.Join(parts, ",") + "}]"
	}
	cases := []struct {
		name, data, want string
	}{
		{"not a list", `{"a":1}`, "gcp focus query output: not a JSON list of rows"},
		{"not JSON", `[{"a":`, "gcp focus query output: not a JSON list of rows"},
		{"missing column", build(map[string]string{"net": "-"}), "gcp focus query output, row 1, column net: missing"},
		{"null amount", build(map[string]string{"credits": "null"}), "gcp focus query output, row 1, column credits: missing"},
		{"a number, not a string", build(map[string]string{"net": "1.5"}), "gcp focus query output, row 1, column net: not a string"},
		{"a label not a string", build(map[string]string{"session": "5"}), "gcp focus query output, row 1, column session: not a string"},
		{"bad start", build(map[string]string{"period_start": `"2026-12-15 18:00:00 UTC"`}), "gcp focus query output, row 1, column period_start: not a timestamp"},
		{"end not after start", build(map[string]string{"period_end": `"2026-12-15T18:00:00Z"`}), "gcp focus query output, row 1, column period_end: not after period_start"},
		{"bad currency", build(map[string]string{"currency": `"US$"`}), "gcp focus query output, row 1, column currency: not a three-letter currency code"},
		{"bad amount", build(map[string]string{"net": `"1e"`}), "gcp focus query output, row 1, column net: not a decimal amount"},
		{"bad credits", build(map[string]string{"credits": `"-"`}), "gcp focus query output, row 1, column credits: not a decimal amount"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := ReadGCPRows([]byte(c.data), SourceFocus, started, baseRun, func(*cost.Row) error { return nil })
			var pe *ParseError
			if !errors.As(err, &pe) || err.Error() != c.want {
				t.Errorf("got %v, want %s", err, c.want)
			}
		})
	}
	t.Run("standard reads gross", func(t *testing.T) {
		err := ReadGCPRows([]byte(build(nil)), SourceStandard, started, baseRun, func(*cost.Row) error { return nil })
		if err == nil || err.Error() != "gcp standard query output, row 1, column gross: missing" {
			t.Errorf("got %v", err)
		}
	})
	t.Run("a second currency", func(t *testing.T) {
		a := newAggregate(t, cost.GCP)
		data := strings.TrimSuffix(build(nil), "]") + "," + strings.TrimPrefix(build(map[string]string{"currency": `"EUR"`}), "[")
		err := ReadGCPRows([]byte(data), SourceFocus, started, baseRun, a.Add)
		if err == nil || err.Error() != "gcp focus query output, row 2, column currency: a second billing currency" {
			t.Errorf("got %v", err)
		}
	})
	t.Run("100000 rows", func(t *testing.T) {
		row := strings.TrimSuffix(strings.TrimPrefix(build(nil), "["), "]")
		data := "[" + strings.TrimSuffix(strings.Repeat(row+",", MaxRows), ",") + "]"
		err := ReadGCPRows([]byte(data), SourceFocus, started, baseRun, func(*cost.Row) error { return nil })
		if err == nil || err.Error() != "gcp focus query output: 100000 rows, possibly truncated" {
			t.Errorf("got %v", err)
		}
		data = "[" + strings.TrimSuffix(strings.Repeat(row+",", MaxRows-1), ",") + "]"
		if err := ReadGCPRows([]byte(data), SourceFocus, started, baseRun, func(*cost.Row) error { return nil }); err != nil {
			t.Errorf("99999 rows: %v", err)
		}
	})
	t.Run("messages are public", func(t *testing.T) {
		data := build(map[string]string{"net": `"111122223333-x"`})
		err := ReadGCPRows([]byte(data), SourceFocus, started, baseRun, func(*cost.Row) error { return nil })
		if err == nil {
			t.Fatal("no error")
		}
		public(t, err.Error(), err.Error())
		_, _, err = ReadGCPAsOf([]byte(`[{"as_of":"polycloud-persist-fx01"}]`), SourceFocus)
		if err == nil || err.Error() != "gcp focus query output, row 1, column as_of: not a timestamp" {
			t.Errorf("got %v", err)
		}
	})
}

func TestGCPAsOf(t *testing.T) {
	if _, ok, err := ReadGCPAsOf([]byte(`[{"as_of":null}]`), SourceStandard); ok || err != nil {
		t.Errorf("null: %v %v", ok, err)
	}
	for _, bad := range []string{"", "[]", `[{"as_of":"2026-12-16T21:00:00Z"},{"as_of":null}]`, `[{"as_of":5}]`, "x"} {
		if _, ok, err := ReadGCPAsOf([]byte(bad), SourceFocus); ok || err == nil {
			t.Errorf("%q: %v %v", bad, ok, err)
		}
	}
}
