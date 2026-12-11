package cost

import (
	"testing"
	"time"
)

func TestRowLength(t *testing.T) {
	start := time.Date(2026, 12, 15, 18, 0, 0, 0, time.UTC)
	r := Row{Start: start, End: start.Add(time.Hour)}
	if r.Length() != time.Hour {
		t.Errorf("Length = %v", r.Length())
	}
	for _, p := range Providers {
		if p != AWS && p != Azure && p != GCP {
			t.Errorf("unexpected provider %q", p)
		}
	}
	if len(Providers) != 3 || Providers[0] != AWS || Providers[1] != Azure || Providers[2] != GCP {
		t.Errorf("Providers = %v, want the output order aws, azure, gcp", Providers)
	}
}
