package cost

import (
	"testing"
	"time"
)

func TestMeasured(t *testing.T) {
	cases := []struct {
		name, provider string
		run, asOf      time.Time
		want           bool
	}{
		{"aws settled", AWS, baseRun, at("2026-12-17T03:00:00Z"), true},
		{"aws exactly settled", AWS, baseRun, endedAt.Add(24 * time.Hour), true},
		{"aws a second short", AWS, baseRun, endedAt.Add(24*time.Hour - time.Second), false},
		{"gcp a second short", GCP, baseRun, endedAt.Add(24*time.Hour - time.Second), false},
		{"gcp exactly settled", GCP, baseRun, endedAt.Add(24 * time.Hour), true},
		{"azure after 24 hours", Azure, baseRun, at("2026-12-17T06:00:00Z"), false},
		{"azure exactly settled", Azure, at("2026-12-20T00:00:00Z"), endedAt.Add(72 * time.Hour), true},
		{"azure a second short", Azure, at("2026-12-20T00:00:00Z"), endedAt.Add(72*time.Hour - time.Second), false},
		{"run at the end", AWS, endedAt, at("2026-12-17T03:00:00Z"), false},
		{"run before the end", AWS, endedAt.Add(-time.Hour), at("2026-12-17T03:00:00Z"), false},
	}
	for _, c := range cases {
		if got := Measured(c.provider, c.run, endedAt, c.asOf); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	if Label(true) != "measured" || Label(false) != "estimated" {
		t.Error("Label")
	}
}

func TestTagVerdict(t *testing.T) {
	data := at("2026-12-17T03:00:00Z")
	active := func(s TagState) TagState { s.Read, s.KeysActive = true, true; return s }
	cases := []struct {
		name    string
		state   TagState
		hasData bool
		want    TagVerdict
	}{
		{"no record", TagState{}, true, TagVerdict{Reason: ReasonNoTagRecord}},
		{"keys not active", TagState{Read: true, Backfill: BackfillNotNeeded}, true, TagVerdict{Reason: ReasonKeysNotActive}},
		{"not needed", active(TagState{Backfill: BackfillNotNeeded}), true, TagVerdict{Final: true}},
		{"deferred", active(TagState{Backfill: BackfillDeferred, EffectiveBy: at("2026-12-18T00:00:00Z")}), true,
			TagVerdict{Reason: ReasonBackfillDeferred, Until: at("2026-12-18T00:00:00Z")}},
		{"deferred, effective_by null", active(TagState{Backfill: BackfillDeferred}), true, TagVerdict{Reason: ReasonBackfillDeferred}},
		{"waiting", active(TagState{Backfill: BackfillWaiting, NextRequestAt: at("2026-12-18T01:00:00Z")}), true,
			TagVerdict{Reason: ReasonBackfillWaiting, Until: at("2026-12-18T01:00:00Z")}},
		{"waiting after a failure", active(TagState{Backfill: BackfillWaiting, NextRequestAt: at("2026-12-18T01:00:00Z"), PreviousFailed: true}), true,
			TagVerdict{Reason: ReasonBackfillFailed, Until: at("2026-12-18T01:00:00Z")}},
		{"requested", active(TagState{Backfill: BackfillRequested}), true, TagVerdict{Reason: ReasonBackfillRequested}},
		{"requested after a failure", active(TagState{Backfill: BackfillRequested, PreviousFailed: true}), true, TagVerdict{Reason: ReasonBackfillFailed}},
		{"error", active(TagState{Backfill: BackfillError}), true, TagVerdict{Reason: ReasonBackfillError}},
		{"completed, settling", active(TagState{Backfill: BackfillCompleted, CompletedAt: at("2026-12-16T12:00:00Z")}), true,
			TagVerdict{Reason: ReasonBackfillSettling, Until: at("2026-12-17T12:00:00Z")}},
		{"completed, settled", active(TagState{Backfill: BackfillCompleted, CompletedAt: at("2026-12-16T02:00:00Z")}), true, TagVerdict{Final: true}},
		{"completed, exactly settled", active(TagState{Backfill: BackfillCompleted, CompletedAt: at("2026-12-16T03:00:00Z")}), true, TagVerdict{Final: true}},
		{"completed, no data", active(TagState{Backfill: BackfillCompleted, CompletedAt: at("2026-12-16T02:00:00Z")}), false,
			TagVerdict{Reason: ReasonBackfillSettling, Until: at("2026-12-17T02:00:00Z")}},
		{"an unknown state", active(TagState{Backfill: "later"}), true, TagVerdict{Reason: ReasonNoTagRecord}},
	}
	for _, c := range cases {
		if got := c.state.Verdict(data, c.hasData); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
	if TagsOf(nil) != (TagState{}) {
		t.Error("TagsOf(nil)")
	}
}
