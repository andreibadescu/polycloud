package age

import (
	"testing"
	"time"
)

func TestOld(t *testing.T) {
	cases := []struct {
		date string
		old  bool
	}{
		{"2026-12-03", true},
		{"2026-12-04", false},
		{"2026-12-10", false},
		{"2099-01-01", false},
		{"2025-01-01", true},
		{"2026-02-30", false},
		{"20261203", false},
	}
	for _, c := range cases {
		if got := Old(c.date, "2026-12-10"); got != c.old {
			t.Errorf("Old(%q) = %v, want %v", c.date, got, c.old)
		}
	}
}

func TestDetail(t *testing.T) {
	if got := Detail("2099-01-01", "2026-12-10"); got != "dated 2099-01-01, in the future" {
		t.Errorf("future: %q", got)
	}
	if got := Detail("2026-12-08", "2026-12-10"); got != "dated 2026-12-08, 2 days old, under 7" {
		t.Errorf("young: %q", got)
	}
}

func TestTodayAndDateOf(t *testing.T) {
	loc := time.FixedZone("x", -5*3600)
	if got := Today(time.Date(2026, 12, 9, 22, 0, 0, 0, loc)); got != "2026-12-10" {
		t.Errorf("Today = %q", got)
	}
	if got, ok := DateOf("2026-07-20T15:10:05Z"); !ok || got != "2026-07-20" {
		t.Errorf("DateOf = %q %v", got, ok)
	}
	if got, ok := DateOf("2026-12-02T13:43:53.934Z"); !ok || got != "2026-12-02" {
		t.Errorf("DateOf fraction = %q %v", got, ok)
	}
	if _, ok := DateOf("yesterday"); ok {
		t.Error("DateOf accepted junk")
	}
}
