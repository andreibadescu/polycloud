package cost

import "time"

// Settle is each provider's documented data latency (plan 3.8): figures are measured once the data is that much
// past the session's end.
var Settle = map[string]time.Duration{
	AWS:   24 * time.Hour,
	GCP:   24 * time.Hour,
	Azure: 72 * time.Hour,
}

// Labels of a figure.
const (
	LabelMeasured  = "measured"
	LabelEstimated = "estimated"
)

// Label names the label of measured.
func Label(measured bool) string {
	if measured {
		return LabelMeasured
	}
	return LabelEstimated
}

// Measured reports whether a provider's data is final for the session: the run's time is past the session's end,
// and the data is at least the provider's settle time past it. AWS also needs its tags final (TagState.Verdict).
func Measured(provider string, runTime, end, dataAsOf time.Time) bool {
	return runTime.After(end) && !dataAsOf.Before(end.Add(Settle[provider]))
}

// Backfill states, as aws-tags.json records them (plan 3.13).
const (
	BackfillNotNeeded = "not-needed"
	BackfillDeferred  = "deferred"
	BackfillWaiting   = "waiting"
	BackfillRequested = "requested"
	BackfillCompleted = "completed"
	BackfillError     = "error"
)

// Reasons AWS's tags aren't final (plan 3.8).
const (
	ReasonNoTagRecord       = "no-tag-record"
	ReasonKeysNotActive     = "keys-not-active"
	ReasonBackfillDeferred  = "backfill-deferred"
	ReasonBackfillWaiting   = "backfill-waiting"
	ReasonBackfillFailed    = "backfill-failed"
	ReasonBackfillRequested = "backfill-requested"
	ReasonBackfillError     = "backfill-error"
	ReasonBackfillSettling  = "backfill-settling"
)

// BackfillSettle is how long Data Exports take to pick up a completed backfill (plan 3.8).
const BackfillSettle = 24 * time.Hour

// TagState is what aws-tags.json next to the record says (plan 3.13). The zero value is a missing or unreadable
// file. A zero time stands for null.
type TagState struct {
	Read           bool // the file was read
	KeysActive     bool // all seven keys are active
	Backfill       string
	EffectiveBy    time.Time
	NextRequestAt  time.Time
	CompletedAt    time.Time
	PreviousFailed bool
}

// TagVerdict says whether AWS's tags are final and, if not, why and until when, where that is known.
type TagVerdict struct {
	Final  bool
	Reason string
	Until  time.Time // zero when no time is known
}

// Verdict judges the tag state against the data timestamp. hasData is false for a provider with no data, whose
// completed backfill can't be confirmed to have reached it.
func (s TagState) Verdict(dataAsOf time.Time, hasData bool) TagVerdict {
	switch {
	case !s.Read:
		return TagVerdict{Reason: ReasonNoTagRecord}
	case !s.KeysActive:
		return TagVerdict{Reason: ReasonKeysNotActive}
	}
	switch s.Backfill {
	case BackfillNotNeeded:
		return TagVerdict{Final: true}
	case BackfillCompleted:
		settled := s.CompletedAt.Add(BackfillSettle)
		if hasData && !dataAsOf.Before(settled) {
			return TagVerdict{Final: true}
		}
		return TagVerdict{Reason: ReasonBackfillSettling, Until: settled}
	case BackfillDeferred:
		return TagVerdict{Reason: ReasonBackfillDeferred, Until: s.EffectiveBy}
	case BackfillWaiting:
		if s.PreviousFailed {
			return TagVerdict{Reason: ReasonBackfillFailed, Until: s.NextRequestAt}
		}
		return TagVerdict{Reason: ReasonBackfillWaiting, Until: s.NextRequestAt}
	case BackfillRequested:
		if s.PreviousFailed {
			return TagVerdict{Reason: ReasonBackfillFailed}
		}
		return TagVerdict{Reason: ReasonBackfillRequested}
	case BackfillError:
		return TagVerdict{Reason: ReasonBackfillError}
	}
	return TagVerdict{Reason: ReasonNoTagRecord}
}
