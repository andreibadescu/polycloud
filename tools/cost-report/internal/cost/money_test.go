package cost

import (
	"math/big"
	"testing"
	"time"
)

func TestParseAmount(t *testing.T) {
	ok := map[string]string{
		"0":       "0",
		"1.20":    "6/5",
		"-0.20":   "-1/5",
		"3.0E-3":  "3/1000",
		"1.0E-4":  "1/10000",
		"-0.5":    "-1/2",
		"5e2":     "500",
		"5E+1":    "50",
		"0.12345": "2469/20000",
	}
	for in, want := range ok {
		r, valid := ParseAmount(in)
		if !valid || r.RatString() != want {
			t.Errorf("ParseAmount(%q) = %v, %v; want %s", in, r, valid, want)
		}
	}
	for _, in := range []string{"", "1/2", "NaN", "Inf", "-Inf", "1,000", "1 000", "+1", ".5", "1.", " 1", "1 ",
		"1e", "0x10", "1_000", "--1", "1.2.3", "€1"} {
		if r, valid := ParseAmount(in); valid {
			t.Errorf("ParseAmount(%q) = %v, want refused", in, r)
		}
	}
}

// TestRatAfterPattern is V0 (c): big.Rat.SetString accepts the exponent and sign forms that pass the pattern.
func TestRatAfterPattern(t *testing.T) {
	for in, want := range map[string]string{"1.0E-4": "1/10000", "-0.5": "-1/2"} {
		if !amountRe.MatchString(in) {
			t.Fatalf("%q doesn't match the amount pattern", in)
		}
		r, ok := new(big.Rat).SetString(in)
		if !ok || r.RatString() != want {
			t.Errorf("SetString(%q) = %v, %v; want %s", in, r, ok, want)
		}
	}
}

func TestFormatAmount(t *testing.T) {
	cases := []struct {
		in     string
		places int
		want   string
	}{
		{"1.52", 2, "1.52"},
		{"1.52", 10, "1.5200000000"},
		{"0.005", 2, "0.01"},
		{"-0.005", 2, "-0.01"},
		{"0.0049", 2, "0.00"},
		{"-0.001", 2, "0.00"},
		{"-0.004", 10, "-0.0040000000"},
		{"0", 2, "0.00"},
		{"1234.5", 0, "1235"},
		{"-2.5", 0, "-3"},
		{"0.00000000005", 10, "0.0000000001"},
		{"0.00000000004", 10, "0.0000000000"},
		{"12.345", 2, "12.35"},
	}
	for _, c := range cases {
		r, _ := ParseAmount(c.in)
		if got := FormatAmount(r, c.places); got != c.want {
			t.Errorf("FormatAmount(%s, %d) = %s, want %s", c.in, c.places, got, c.want)
		}
	}
	third := big.NewRat(1, 3)
	if got := FormatAmount(third, 10); got != "0.3333333333" {
		t.Errorf("1/3 = %s", got)
	}
	if got := FormatAmount(big.NewRat(-2, 3), 10); got != "-0.6666666667" {
		t.Errorf("-2/3 = %s", got)
	}
}

func TestCurrency(t *testing.T) {
	for _, s := range []string{"USD", "EUR"} {
		if !ValidCurrency(s) {
			t.Errorf("%q refused", s)
		}
	}
	for _, s := range []string{"", "usd", "US", "USDD", "U$D", "US D", "<b>"} {
		if ValidCurrency(s) {
			t.Errorf("%q accepted", s)
		}
	}
}

func TestTimestamps(t *testing.T) {
	at := func(s string) time.Time { v, _ := time.Parse(time.RFC3339Nano, s); return v.UTC() }
	charge := map[string]time.Time{
		"2026-12-15T18:00:00Z":           at("2026-12-15T18:00:00Z"),
		"2026-12-15T18:00:00.000Z":       at("2026-12-15T18:00:00Z"),
		"2026-12-15T18:00:00.123456789Z": at("2026-12-15T18:00:00.123456789Z"),
		"2026-12-15 18:00:00":            at("2026-12-15T18:00:00Z"),
		"2026-12-15 18:00:00.5":          at("2026-12-15T18:00:00.5Z"),
	}
	for in, want := range charge {
		if got, ok := ParseChargeTime(in); !ok || !got.Equal(want) || got.Location() != time.UTC {
			t.Errorf("ParseChargeTime(%q) = %v, %v", in, got, ok)
		}
	}
	for _, in := range []string{"", "2026-12-15", "2026-12-15T18:00:00", "2026-12-15T18:00:00+00:00",
		"2026-12-15 18:00:00Z", "2026-12-15T18:00Z", "2026-12-15T18:00:00.1234567890Z", "2026-02-30T00:00:00Z",
		"2026-12-15T24:00:00Z", "12/15/2026 18:00:00", "2026-12-15t18:00:00z"} {
		if got, ok := ParseChargeTime(in); ok {
			t.Errorf("ParseChargeTime(%q) = %v, want refused", in, got)
		}
	}
	meta := map[string]time.Time{
		"2026-12-17T03:00:00Z":             at("2026-12-17T03:00:00Z"),
		"2026-12-17T03:00:00+00:00":        at("2026-12-17T03:00:00Z"),
		"2026-12-17T05:00:00.250+02:00":    at("2026-12-17T03:00:00.25Z"),
		"2026-12-16T22:00:00.000000-05:00": at("2026-12-17T03:00:00Z"),
	}
	for in, want := range meta {
		if got, ok := ParseMetadataTime(in); !ok || !got.Equal(want) || got.Location() != time.UTC {
			t.Errorf("ParseMetadataTime(%q) = %v, %v", in, got, ok)
		}
	}
	for _, in := range []string{"", "2026-12-17", "2026-12-17 03:00:00", "2026-12-17T03:00:00", "2026-12-17T03:00:00+0000"} {
		if got, ok := ParseMetadataTime(in); ok {
			t.Errorf("ParseMetadataTime(%q) = %v, want refused", in, got)
		}
	}
	ce := map[string]time.Time{
		"2026-12-15T00:00:00Z":      at("2026-12-15T00:00:00Z"),
		"2026-12-15T01:00:00+02:00": at("2026-12-14T23:00:00Z"),
	}
	for in, want := range ce {
		if got, ok := ParseCostExplorerTime(in); !ok || !got.Equal(want) {
			t.Errorf("ParseCostExplorerTime(%q) = %v, %v", in, got, ok)
		}
	}
	for _, in := range []string{"2026-12-15", "2026-12-17 01:00:00", "2026-12-15T00:00:00.000Z", "2026-12-15T00:00:00"} {
		if got, ok := ParseCostExplorerTime(in); ok {
			t.Errorf("ParseCostExplorerTime(%q) = %v, want refused", in, got)
		}
	}
	if got := FormatTime(at("2026-12-17T05:00:00.9+02:00")); got != "2026-12-17T03:00:00Z" {
		t.Errorf("FormatTime = %s", got)
	}
}
