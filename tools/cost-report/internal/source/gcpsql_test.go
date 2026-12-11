package source

import (
	"errors"
	"os"
	"strings"
	"testing"
)

var (
	focusTable    = Table{"polycloud-persist-fx01", "gcp_billing_immutable_01A2B3_C4D5E6_F7A8B9_us", "gcp_billing_export_focus_01A2B3_C4D5E6_F7A8B9"}
	standardTable = Table{"polycloud-persist-fx01", "pc_gcp0_billing_fixture", "gcp_billing_export_v1_01A2B3_C4D5E6_F7A8B9"}
)

// TestQueryText compares each query's exact text with its golden file, written by hand from plan 3.12.
func TestQueryText(t *testing.T) {
	cases := []struct {
		golden string
		query  func(Table) (string, error)
		table  Table
		params bool
	}{
		{"gcp-focus-rows.sql", FocusRowQuery, focusTable, true},
		{"gcp-standard-rows.sql", StandardRowQuery, standardTable, true},
		{"gcp-focus-as-of.sql", FocusAsOfQuery, focusTable, false},
		{"gcp-standard-as-of.sql", StandardAsOfQuery, standardTable, false},
	}
	for _, c := range cases {
		t.Run(c.golden, func(t *testing.T) {
			want, err := os.ReadFile("../../testdata/golden/" + c.golden)
			if err != nil {
				t.Fatal(err)
			}
			got, err := c.query(c.table)
			if err != nil {
				t.Fatal(err)
			}
			if got+"\n" != string(want) {
				t.Errorf("got\n%s\nwant\n%s", got, want)
			}
			has := strings.Contains(got, "@read_start") && strings.Contains(got, "@read_end")
			if has != c.params || strings.Contains(got, "@from") || strings.Contains(got, "@to") {
				t.Errorf("parameters: got %v, want %v", has, c.params)
			}
			if strings.Count(got, "`") != 2 {
				t.Errorf("%d backticks, want the one table reference", strings.Count(got, "`"))
			}
		})
	}
}

func TestQueryIdentifiers(t *testing.T) {
	bad := []Table{
		{"Polycloud-persist", "d", "t"},
		{"pc-1", "d", "t"},
		{"polycloud-persist-", "d", "t"},
		{"polycloud-persist", "", "t"},
		{"polycloud-persist", "a-b", "t"},
		{"polycloud-persist", "a.b", "t"},
		{"polycloud-persist", "a`b", "t"},
		{"polycloud-persist", "d", "t; DROP"},
		{"polycloud-persist", "d", strings.Repeat("t", 1025)},
	}
	for _, tb := range bad {
		for _, q := range []func(Table) (string, error){FocusRowQuery, StandardRowQuery, FocusAsOfQuery, StandardAsOfQuery} {
			if s, err := q(tb); !errors.Is(err, ErrIdentifier) || s != "" {
				t.Errorf("%+v: got %q, %v", tb, s, err)
			}
		}
	}
	if _, err := FocusRowQuery(Table{"polycloud-persist", strings.Repeat("d", 1024), "T_1"}); err != nil {
		t.Errorf("a 1024-character dataset: %v", err)
	}
}
