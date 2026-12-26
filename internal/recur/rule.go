// Package recur holds the recurrence rules: given recurring tasks and a
// clock, decide which ones roll forward and to which dates.
//
// The rules are deliberately pure: no I/O, no globals, so the same logic can
// be lifted into anytype-heart later.
package recur

import (
	"fmt"
	"strings"
	"time"
)

// Interval is a recurrence step, e.g. {Unit: "week", N: 1}.
type Interval struct {
	Unit string // minute, hour, day, week, month, year
	N    int
}

// ParseInterval accepts the option names used on the recur_interval property
// ("Day(s)", "Week(s)", "Month(s)", "Year(s)", "Hour(s)", "Minute(s)") and
// forgiving variants ("daily", "weekly", "days").
func ParseInterval(s string) (Interval, error) {
	raw := strings.TrimSpace(s)
	if raw == "" {
		return Interval{}, fmt.Errorf("empty interval")
	}
	t := strings.ToLower(raw)
	t = strings.ReplaceAll(t, "(s)", "")
	t = strings.TrimSpace(t)
	t = strings.TrimSuffix(t, "s")
	unit := ""
	switch t {
	case "minute", "min", "minutely":
		unit = "minute"
	case "hour", "hourly":
		unit = "hour"
	case "day", "daily":
		unit = "day"
	case "week", "weekly":
		unit = "week"
	case "month", "monthly":
		unit = "month"
	case "year", "yearly", "annual", "annually":
		unit = "year"
	default:
		return Interval{}, fmt.Errorf("unknown interval %q", raw)
	}
	return Interval{Unit: unit, N: 1}, nil
}

// Add steps t forward by the interval. ok is false when the unit is unknown.
func (iv Interval) Add(t time.Time) (time.Time, bool) {
	n := iv.N
	if n <= 0 {
		n = 1
	}
	switch iv.Unit {
	case "minute":
		return t.Add(time.Duration(n) * time.Minute), true
	case "hour":
		return t.Add(time.Duration(n) * time.Hour), true
	case "day":
		return t.AddDate(0, 0, n), true
	case "week":
		return t.AddDate(0, 0, 7*n), true
	case "month":
		return t.AddDate(0, n, 0), true
	case "year":
		return t.AddDate(n, 0, 0), true
	}
	return t, false
}

// String renders the interval for logs.
func (iv Interval) String() string {
	switch iv.Unit {
	case "minute":
		return "minutely"
	case "hour":
		return "hourly"
	case "day":
		return "daily"
	case "week":
		return "weekly"
	case "month":
		return "monthly"
	case "year":
		return "yearly"
	}
	return iv.Unit
}

// Task is the slice of a task the rules care about.
type Task struct {
	ID           string
	Name         string
	Recurrent    bool
	Done         bool
	Status       string
	Due          *time.Time
	NextDue      *time.Time
	IntervalName string
}

// Action is what Plan decided for one task.
type Action struct {
	Task    Task
	Roll    bool   // true: roll it forward
	Reason  string // why not, when Roll is false
	NewDue  time.Time
	NewNext time.Time
}

// Completed reports whether the task counts as done: the done checkbox or the
// Done status.
func (t Task) Completed() bool {
	return t.Done || strings.EqualFold(strings.TrimSpace(t.Status), "done")
}

// dateAfter reports whether t's calendar date (in now's location) is strictly
// after now's calendar date.
func dateAfter(t, now time.Time) bool {
	loc := now.Location()
	ty, tm, td := t.In(loc).Date()
	ny, nm, nd := now.In(loc).Date()
	dt := time.Date(ty, tm, td, 0, 0, 0, 0, time.UTC)
	dn := time.Date(ny, nm, nd, 0, 0, 0, 0, time.UTC)
	return dt.After(dn)
}

// rollDates returns the next due date and the occurrence after it. The due
// date is always at least one interval past due, then further while it is
// still today or earlier.
func rollDates(due time.Time, iv Interval, now time.Time) (time.Time, time.Time, error) {
	cur := due.In(now.Location())
	for {
		next, ok := iv.Add(cur)
		if !ok {
			return time.Time{}, time.Time{}, fmt.Errorf("unknown interval unit %q", iv.Unit)
		}
		cur = next
		if dateAfter(cur, now) {
			after, ok := iv.Add(cur)
			if !ok {
				return time.Time{}, time.Time{}, fmt.Errorf("unknown interval unit %q", iv.Unit)
			}
			return cur, after, nil
		}
	}
}

// Plan returns one Action per recurring task. Tasks that are not recurring are
// left out.
//
// Rollover rule: a completed task moves to the next occurrence — always at
// least one interval past its due date, then further while that date is still
// today or earlier. A task that is not done is never moved (it stays overdue).
func Plan(tasks []Task, now time.Time) []Action {
	var out []Action
	for _, t := range tasks {
		if !t.Recurrent {
			continue
		}
		a := Action{Task: t}
		if t.Due == nil {
			a.Reason = "no due date"
			out = append(out, a)
			continue
		}
		if !t.Completed() {
			a.Reason = "not done"
			out = append(out, a)
			continue
		}
		iv, err := ParseInterval(t.IntervalName)
		if err != nil {
			a.Reason = err.Error()
			out = append(out, a)
			continue
		}
		newDue, newNext, err := rollDates(*t.Due, iv, now)
		if err != nil {
			a.Reason = err.Error()
			out = append(out, a)
			continue
		}
		a.Roll = true
		a.NewDue = newDue
		a.NewNext = newNext
		out = append(out, a)
	}
	return out
}
