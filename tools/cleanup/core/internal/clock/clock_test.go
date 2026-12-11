package clock

import (
	"testing"
	"time"
)

var now = time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)

const period = 7 // idle.period_days

const warning = 24 * time.Hour // idle.warning_hours

// TestModes: the clock's states, the mode, the warning window and the overdue wipe, at their boundaries (3.9).
func TestModes(t *testing.T) {
	for _, tc := range []struct {
		name, value     string
		lab             bool
		state           State
		header, mode    string
		window, overdue bool // in the warning window; overdue
	}{
		{"recent", "2026-12-15T11:00:00Z", false, Valid, "2026-12-15T11:00:00Z", Hourly, false, false},
		{"recent_with_lab", "2026-12-15T11:00:00Z", true, Valid, "2026-12-15T11:00:00Z", Hourly, false, false},
		{"skew_allowed", "2026-12-15T12:10:00Z", false, Valid, "2026-12-15T12:10:00Z", Hourly, false, false},
		{"future_is_malformed", "2026-12-15T12:10:01Z", true, Malformed, "malformed", Hourly, false, false},
		{"not_a_date_is_malformed", "2026-02-30T00:00:00Z", true, Malformed, "malformed", Hourly, false, false},
		{"fraction_is_malformed", "2026-12-15T11:00:00.5Z", true, Malformed, "malformed", Hourly, false, false},
		{"offset_is_malformed", "2026-12-15T11:00:00+00:00", true, Malformed, "malformed", Hourly, false, false},
		{"missing_no_lab", "", false, Missing, "missing", Hourly, false, false},
		{"missing_lab", "", true, Missing, "missing", Wipe, false, false},
		{"window_opens", "2026-12-09T12:00:00Z", false, Valid, "2026-12-09T12:00:00Z", Hourly, true, false},
		{"before_window", "2026-12-09T12:00:01Z", false, Valid, "2026-12-09T12:00:01Z", Hourly, false, false},
		{"due_exactly_not_exceeded", "2026-12-08T12:00:00Z", false, Valid, "2026-12-08T12:00:00Z", Hourly, false, false},
		{"just_past_due", "2026-12-08T11:59:59Z", false, Valid, "2026-12-08T11:59:59Z", Wipe, false, false},
		{"overdue_from", "2026-12-07T12:00:00Z", false, Valid, "2026-12-07T12:00:00Z", Wipe, false, true},
		{"not_yet_overdue", "2026-12-07T12:00:01Z", false, Valid, "2026-12-07T12:00:01Z", Wipe, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := Read(tc.value, now, period)
			if c.State != tc.state || c.String() != tc.header {
				t.Errorf("state %v, header %q", c.State, c.String())
			}
			if got := Mode(c, now, tc.lab); got != tc.mode {
				t.Errorf("mode %s, want %s", got, tc.mode)
			}
			if got := c.InWindow(now, warning); got != tc.window {
				t.Errorf("in window %v", got)
			}
			if got := c.Overdue(now, warning); got != tc.overdue {
				t.Errorf("overdue %v", got)
			}
		})
	}
}

// TestDue: the due time is the clock plus the idle period in days, and the window and overdue moments follow it.
func TestDue(t *testing.T) {
	c := Read("2026-12-10T08:30:00Z", now, period)
	if TS(c.Due) != "2026-12-17T08:30:00Z" || TS(c.WindowStart(warning)) != "2026-12-16T08:30:00Z" ||
		TS(c.OverdueFrom(warning)) != "2026-12-18T08:30:00Z" {
		t.Errorf("due %s, window %s, overdue %s", TS(c.Due), TS(c.WindowStart(warning)), TS(c.OverdueFrom(warning)))
	}
	if TS(Midnight(now)) != "2026-12-15T00:00:00Z" || !Later(now, Midnight(now)).Equal(now) ||
		!Later(Midnight(now), now).Equal(now) {
		t.Error("midnight or later")
	}
}
