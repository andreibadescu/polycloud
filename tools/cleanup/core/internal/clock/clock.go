// Package clock reads the idle clock, LAB_LAST_SESSION_AT, and decides the run's mode, the warning window and the
// overdue wipe (docs/plans/cleanup-core.md 3.9). Times are UTC; the caller gives now.
package clock

import (
	"regexp"
	"time"
)

// TimeLayout is a TS of naming-tags plan 3.5: YYYY-MM-DDTHH:MM:SSZ, UTC.
const TimeLayout = "2006-01-02T15:04:05Z"

// Skew is how far ahead of now a clock may be and still be valid: a clock written moments ago on another machine
// isn't in the future.
const Skew = 10 * time.Minute

// tsRe is TS (naming-tags plan 3.5). time.Parse alone would also take fractional seconds.
var tsRe = regexp.MustCompile(`^20[0-9]{2}-(0[1-9]|1[0-2])-(0[1-9]|[12][0-9]|3[01])T([01][0-9]|2[0-3]):[0-5][0-9]:[0-5][0-9]Z$`)

// ParseTS returns the time of a TS that is a real date and time.
func ParseTS(s string) (time.Time, bool) {
	if !tsRe.MatchString(s) {
		return time.Time{}, false
	}
	t, err := time.Parse(TimeLayout, s)
	return t, err == nil
}

// TS formats a time as a TS.
func TS(t time.Time) string { return t.UTC().Format(TimeLayout) }

// State is the clock's state.
type State int

// The states: missing (empty or unset), valid (a TS at most Skew after now), malformed (anything else, a time more
// than Skew ahead included).
const (
	Missing State = iota
	Valid
	Malformed
)

// Clock is the idle clock as read at the start of a run.
type Clock struct {
	State State
	At    time.Time // the last session, when valid
	Due   time.Time // when the idle wipe is due, At plus the idle period, when valid
}

// Read reads the clock's value at now, with the cost policy's idle.period_days.
func Read(value string, now time.Time, periodDays int) Clock {
	if value == "" {
		return Clock{State: Missing}
	}
	at, ok := ParseTS(value)
	if !ok || at.After(now.Add(Skew)) {
		return Clock{State: Malformed}
	}
	return Clock{State: Valid, At: at, Due: at.AddDate(0, 0, periodDays)}
}

// String is how the report's header shows the clock: its TS, missing or malformed. A malformed value is never
// printed.
func (c Clock) String() string {
	switch c.State {
	case Valid:
		return TS(c.At)
	case Missing:
		return "missing"
	}
	return "malformed"
}

// The run's modes.
const (
	Hourly = "hourly"
	Wipe   = "wipe"
)

// Mode is the run's mode: wipe when the clock is valid and now - clock exceeds the idle period, or when the clock is
// missing and lab resources exist (a complete hourly inventory of a listed cloud holds a non-excluded lab-marked
// record); otherwise hourly. A malformed clock fails the run elsewhere and the run stays hourly, so a writer's bug
// that garbles the value can't wipe a lab in use.
func Mode(c Clock, now time.Time, labResources bool) string {
	switch {
	case c.State == Valid && now.After(c.Due):
		return Wipe
	case c.State == Missing && labResources:
		return Wipe
	}
	return Hourly
}

// WindowStart is when the warning window opens: the due time minus idle.warning_hours.
func (c Clock) WindowStart(warning time.Duration) time.Time { return c.Due.Add(-warning) }

// InWindow reports whether now is in the warning window: due - warning <= now < due, with a valid clock.
func (c Clock) InWindow(now time.Time, warning time.Duration) bool {
	return c.State == Valid && !now.Before(c.WindowStart(warning)) && now.Before(c.Due)
}

// OverdueFrom is when a wipe that hasn't finished becomes overdue: the due time plus idle.warning_hours.
func (c Clock) OverdueFrom(warning time.Duration) time.Time { return c.Due.Add(warning) }

// Overdue reports whether a wipe still running at now is overdue: now >= due + warning, with a valid clock. With a
// missing clock there is no due time, so it never is.
func (c Clock) Overdue(now time.Time, warning time.Duration) bool {
	return c.State == Valid && !now.Before(c.OverdueFrom(warning))
}

// Midnight is 00:00 UTC of now's day.
func Midnight(now time.Time) time.Time {
	u := now.UTC()
	return time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
}

// Later returns the later of two times.
func Later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
