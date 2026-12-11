package source

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/andreibadescu/polycloud/tools/cost-report/internal/cost"
)

func readFixture(t *testing.T, path, provider string) (*cost.Aggregate, []*cost.Row) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	a := newAggregate(t, provider)
	var rows []*cost.Row
	err = ReadFOCUSCSV(f, provider, provider+" data file 1 of 1, 2026-12", started, baseRun, func(r *cost.Row) error {
		rows = append(rows, r)
		return a.Add(r)
	})
	if err != nil {
		t.Fatalf("ReadFOCUSCSV: %v", err)
	}
	return a, rows
}

func TestFOCUSFixtures(t *testing.T) {
	t.Run("aws", func(t *testing.T) {
		a, rows := readFixture(t, "../../testdata/aws/focus.csv", cost.AWS)
		if len(rows) != 13 {
			t.Errorf("%d rows emitted, want 13: A9 is before the read range", len(rows))
		}
		want := "aws1 1.52/1.32; aws2 0.25/0.25; unknown 0.10/0.10 | platform 1.22/1.02; shop 0.55/0.55; unknown 0.10/0.10 | " +
			"1.87/1.67 | 0.09/0.08 | 0.40/0.25"
		if got := figures(a); got != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
		a2 := rows[1]
		if a2.Session.Value != sid || a2.Site.Value != "aws1" || a2.Tenant.Value != "shop" {
			t.Errorf("A2 with prefixed keys: %+v %+v %+v", a2.Session, a2.Site, a2.Tenant)
		}
		a4 := rows[3]
		if a4.Gross.Sign() != 0 || cost.FormatAmount(a4.Credit, 2) != "-0.20" {
			t.Errorf("A4, a credit: gross %v credit %v", a4.Gross, a4.Credit)
		}
		if !rows[0].Start.Equal(at("2026-12-15T18:00:00Z")) || !rows[0].End.Equal(at("2026-12-15T19:00:00Z")) || rows[0].Currency != "USD" {
			t.Errorf("A1: %+v", rows[0])
		}
		if cost.FormatAmount(rows[6].Gross, 4) != "0.0030" {
			t.Errorf("A7's exponent form: %v", rows[6].Gross)
		}
		if !rows[9].Session.Conflict { // A11: A9 was skipped
			t.Error("A11 isn't a conflict")
		}
	})
	t.Run("azure", func(t *testing.T) {
		a, rows := readFixture(t, "../../testdata/azure/focus.csv", cost.Azure)
		if len(rows) != 5 {
			t.Errorf("%d rows emitted, want 5: Z5 is before the read range", len(rows))
		}
		want := "az1 1.30/1.30 | platform 0.80/0.80; stream 0.50/0.50 | 1.30/1.30 | 0.06/0.06 | 0.00/0.00"
		if got := figures(a); got != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
		if z2 := rows[1]; z2.Session.Value != sid || z2.Tenant.Value != "stream" {
			t.Errorf("Z2 without braces: %+v", z2)
		}
		if z3 := rows[2]; z3.Site.Value != "az1" || z3.Tenant.Value != "stream" {
			t.Errorf("Z3 with capitalised keys: %+v", z3)
		}
	})
}

const header = "ChargePeriodStart,ChargePeriodEnd,ChargeCategory,BilledCost,BillingCurrency,Tags\n"

func read(provider, text string) ([]*cost.Row, error) {
	var rows []*cost.Row
	err := ReadFOCUSCSV(strings.NewReader(text), provider, provider+" data file 2 of 3, 2026-12", started, baseRun, func(r *cost.Row) error {
		rows = append(rows, r)
		return nil
	})
	return rows, err
}

func TestFOCUSForms(t *testing.T) {
	t.Run("byte-order mark, extra columns, column order, space timestamps", func(t *testing.T) {
		text := "\xef\xbb\xbfTags,Extra,BillingCurrency,BilledCost,ChargeCategory,ChargePeriodEnd,ChargePeriodStart,More\n" +
			`"{""session"":""` + sid + `""}",x,USD,1.5,Usage,2026-12-15 19:00:00,2026-12-15 18:00:00,y` + "\n"
		rows, err := read(cost.Azure, text)
		if err != nil || len(rows) != 1 || rows[0].Session.Value != sid || cost.FormatAmount(rows[0].Gross, 1) != "1.5" ||
			!rows[0].Start.Equal(at("2026-12-15T18:00:00Z")) {
			t.Fatalf("got %+v, %v", rows, err)
		}
	})
	t.Run("tags without braces", func(t *testing.T) {
		rows, err := read(cost.Azure, header+`2026-12-15T18:00:00Z,2026-12-15T19:00:00Z,Usage,1,USD,"""site"": ""az1"""`+"\n")
		if err != nil || rows[0].Site.Value != "az1" {
			t.Fatalf("got %+v, %v", rows, err)
		}
	})
	t.Run("empty tags", func(t *testing.T) {
		rows, err := read(cost.AWS, header+"2026-12-15T18:00:00Z,2026-12-15T19:00:00Z,Usage,1,USD,\n")
		if err != nil || rows[0].Session.Set {
			t.Fatalf("got %+v, %v", rows, err)
		}
	})
	t.Run("repeated tag key", func(t *testing.T) {
		rows, err := read(cost.AWS, header+`2026-12-15T18:00:00Z,2026-12-15T19:00:00Z,Usage,1,USD,"{""session"":""`+sid+`"",""session"":""persistent""}"`+"\n")
		if err != nil || !rows[0].Session.Conflict {
			t.Fatalf("got %+v, %v", rows, err)
		}
	})
	t.Run("nested and non-string tag values", func(t *testing.T) {
		rows, err := read(cost.AWS, header+`2026-12-15T18:00:00Z,2026-12-15T19:00:00Z,Usage,1,USD,"{""a"":{""b"":[1,2]},""session"":7,""site"":""aws1""}"`+"\n")
		if err != nil || rows[0].Session.Set || rows[0].Site.Value != "aws1" {
			t.Fatalf("got %+v, %v", rows, err)
		}
	})
	t.Run("rows outside the read range are skipped", func(t *testing.T) {
		rows, err := read(cost.AWS, header+"2026-12-15T17:00:00Z,2026-12-15T18:00:00Z,Usage,1,USD,\n"+
			"2026-12-17T06:30:00Z,2026-12-17T07:30:00Z,Usage,1,USD,\n")
		if err != nil || len(rows) != 0 {
			t.Fatalf("got %d rows, %v", len(rows), err)
		}
	})
	t.Run("credit category", func(t *testing.T) {
		rows, err := read(cost.AWS, header+"2026-12-15T18:00:00Z,2026-12-15T19:00:00Z,Credit,-2,USD,\n"+
			"2026-12-15T18:00:00Z,2026-12-15T19:00:00Z,credit,3,USD,\n")
		if err != nil || rows[0].Gross.Sign() != 0 || rows[0].Credit.Sign() >= 0 || rows[1].Credit.Sign() != 0 {
			t.Fatalf("got %+v, %v", rows, err)
		}
	})
}

func TestFOCUSErrors(t *testing.T) {
	good := "2026-12-15T18:00:00Z,2026-12-15T19:00:00Z,Usage,1,USD,"
	cases := []struct {
		name, text, want string
	}{
		{"empty file", "", "aws data file 2 of 3, 2026-12, row 1: no header"},
		{"missing column", "ChargePeriodStart,ChargePeriodEnd,ChargeCategory,BilledCost,Tags\n", "aws data file 2 of 3, 2026-12, row 1, column BillingCurrency: missing"},
		{"repeated column", strings.TrimSuffix(header, "\n") + ",BilledCost\n", "aws data file 2 of 3, 2026-12, row 1, column BilledCost: repeated"},
		{"bad header", "\"Charge\"Period\n", "aws data file 2 of 3, 2026-12, row 1: not a valid CSV row"},
		{"bad row", header + good + "\n" + "2026-12-15T18:00:00Z,x\n", "aws data file 2 of 3, 2026-12, row 3: not a valid CSV row"},
		{"bare quote", header + `2026-12-15T18:00:00Z,2026-12-15T19:00:00Z,Usage,1,US"D,` + "\n", "aws data file 2 of 3, 2026-12, row 2: not a valid CSV row"},
		{"bad start", header + "2026-12-15T18:00:00+01:00,2026-12-15T19:00:00Z,Usage,1,USD,\n", "aws data file 2 of 3, 2026-12, row 2, column ChargePeriodStart: not a timestamp"},
		{"bad end", header + "2026-12-15T18:00:00Z,12/15/2026,Usage,1,USD,\n", "aws data file 2 of 3, 2026-12, row 2, column ChargePeriodEnd: not a timestamp"},
		{"end not after start", header + "2026-12-15T18:00:00Z,2026-12-15T18:00:00Z,Usage,1,USD,\n", "aws data file 2 of 3, 2026-12, row 2, column ChargePeriodEnd: not after ChargePeriodStart"},
		{"thousands separator", header + `2026-12-15T18:00:00Z,2026-12-15T19:00:00Z,Usage,"1,000",USD,` + "\n", "aws data file 2 of 3, 2026-12, row 2, column BilledCost: not a decimal amount"},
		{"NaN", header + "2026-12-15T18:00:00Z,2026-12-15T19:00:00Z,Usage,NaN,USD,\n", "aws data file 2 of 3, 2026-12, row 2, column BilledCost: not a decimal amount"},
		{"empty amount", header + "2026-12-15T18:00:00Z,2026-12-15T19:00:00Z,Usage,,USD,\n", "aws data file 2 of 3, 2026-12, row 2, column BilledCost: not a decimal amount"},
		{"lowercase currency", header + "2026-12-15T18:00:00Z,2026-12-15T19:00:00Z,Usage,1,usd,\n", "aws data file 2 of 3, 2026-12, row 2, column BillingCurrency: not a three-letter currency code"},
		{"currency with markup", header + "2026-12-15T18:00:00Z,2026-12-15T19:00:00Z,Usage,1,<b>,\n", "aws data file 2 of 3, 2026-12, row 2, column BillingCurrency: not a three-letter currency code"},
		{"tags not an object", header + good + "[1]\n", "aws data file 2 of 3, 2026-12, row 2, column Tags: not a JSON object"},
		{"tags with trailing text", header + good + `"{""a"":""b""} x"` + "\n", "aws data file 2 of 3, 2026-12, row 2, column Tags: not a JSON object"},
		{"tags unterminated", header + good + `"{""a"":""b"""` + "\n", "aws data file 2 of 3, 2026-12, row 2, column Tags: not a JSON object"},
		{"bad row out of range", header + "2026-12-15T10:00:00Z,2026-12-15T11:00:00Z,Usage,x,USD,\n", "aws data file 2 of 3, 2026-12, row 2, column BilledCost: not a decimal amount"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := read(cost.AWS, c.text)
			var pe *ParseError
			if !errors.As(err, &pe) || err.Error() != c.want {
				t.Errorf("got %v, want %s", err, c.want)
			}
		})
	}
}

func TestFOCUSMixedCurrency(t *testing.T) {
	a := newAggregate(t, cost.AWS)
	text := header + "2026-12-15T18:00:00Z,2026-12-15T19:00:00Z,Usage,1,USD,\n2026-12-15T19:00:00Z,2026-12-15T20:00:00Z,Usage,1,EUR,\n"
	err := ReadFOCUSCSV(strings.NewReader(text), cost.AWS, "aws data file 1 of 1, 2026-12", started, baseRun, a.Add)
	if err == nil || err.Error() != "aws data file 1 of 1, 2026-12, row 3, column BillingCurrency: a second billing currency" {
		t.Errorf("got %v", err)
	}
	other := errors.New("stop")
	if err := ReadFOCUSCSV(strings.NewReader(text), cost.AWS, "f", started, baseRun, func(*cost.Row) error { return other }); err != other {
		t.Errorf("an emit error: got %v", err)
	}
}

// TestFOCUSMessagesArePublic: a parse error names the column and row only, never the value or a library's text,
// even when the value holds a fixture ID or name.
func TestFOCUSMessagesArePublic(t *testing.T) {
	values := []string{
		"2026-12-15T18:00:00Z,2026-12-15T19:00:00Z,Usage,111122223333x,USD,",
		"2026-12-15T18:00:00Z,2026-12-15T19:00:00Z,Usage,1,111,",
		"0f1e2d3c-4b5a-6978-8796-a5b4c3d2e1f0,2026-12-15T19:00:00Z,Usage,1,USD,",
		`2026-12-15T18:00:00Z,2026-12-15T19:00:00Z,Usage,1,USD,"{""marketing"": pc-az1-vm-fixture}"`,
		`2026-12-15T18:00:00Z,2026-12-15T19:00:00Z,Usage,1,USD,"""s-20261214-01"`,
	}
	for i, v := range values {
		_, err := read(cost.AWS, header+v+"\n")
		if err == nil {
			t.Fatalf("value %d: no error", i)
		}
		public(t, err.Error(), err.Error())
		for _, lib := range []string{"invalid character", "parsing time", "strconv", "unexpected", "json:", "record on line"} {
			if strings.Contains(err.Error(), lib) {
				t.Errorf("value %d: %q holds library text", i, err.Error())
			}
		}
	}
}
