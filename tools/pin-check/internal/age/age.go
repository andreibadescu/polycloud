// Package age holds REPO-4's release-age rule, the gate's: a date passes when it is on or before today minus 7 days,
// in UTC. A later date, a future one included, is too young.
package age

import (
	"fmt"
	"time"
)

// Days is the minimum age of a release, in days.
const Days = 7

const layout = "2006-01-02"

// Parse reads a YYYY-MM-DD calendar date.
func Parse(s string) (time.Time, bool) {
	if len(s) != len(layout) {
		return time.Time{}, false
	}
	t, err := time.Parse(layout, s)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

// Valid reports whether s is a YYYY-MM-DD calendar date.
func Valid(s string) bool {
	_, ok := Parse(s)
	return ok
}

// Today returns the UTC date of t.
func Today(t time.Time) string {
	return t.UTC().Format(layout)
}

// DateOf returns the UTC date of an RFC 3339 timestamp.
func DateOf(timestamp string) (string, bool) {
	t, err := time.Parse(time.RFC3339Nano, timestamp)
	if err != nil {
		return "", false
	}
	return t.UTC().Format(layout), true
}

// Old reports whether a valid date is on or before today minus 7 days. An invalid date is never old.
func Old(date, today string) bool {
	d, ok1 := Parse(date)
	t, ok2 := Parse(today)
	if !ok1 || !ok2 {
		return false
	}
	return t.Sub(d) >= Days*24*time.Hour
}

// Detail describes a date that isn't old: its age in days, or that it lies in the future.
func Detail(date, today string) string {
	d, ok1 := Parse(date)
	t, ok2 := Parse(today)
	if !ok1 || !ok2 {
		return fmt.Sprintf("dated %s, not a calendar date", date)
	}
	if d.After(t) {
		return fmt.Sprintf("dated %s, in the future", date)
	}
	return fmt.Sprintf("dated %s, %d days old, under %d", date, int(t.Sub(d).Hours()/24), Days)
}
