// Package schedule answers "is this plugin due?".
package schedule

import "time"

// Due reports whether a plugin whose last run started at last should run at
// now. A nil last run means "never ran" and is always due.
func Due(last *time.Time, every time.Duration, now time.Time) bool {
	if last == nil {
		return true
	}
	return !now.Before(last.Add(every))
}

// Next returns when the plugin will next be due (zero time when never run).
func Next(last *time.Time, every time.Duration) time.Time {
	if last == nil {
		return time.Time{}
	}
	return last.Add(every)
}
