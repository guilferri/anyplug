package recur

import (
	"fmt"
	"testing"
	"time"
)

func must(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestPlanWeeklyOverdue(t *testing.T) {
	now := must(t, "2026-12-26T04:41:00Z") // 2026-12-26 01:41 BRT (Saturday)
	due := must(t, "2024-04-21T03:00:00Z") // Sunday 2024-04-21 00:00 BRT
	acts := Plan([]Task{{
		ID: "1", Name: "Lavar Roupas", Recurrent: true, Done: true, Status: "To Do",
		Due: &due, IntervalName: "Week(s)",
	}}, now)
	if len(acts) != 1 || !acts[0].Roll {
		t.Fatalf("want a roll, got %+v", acts)
	}
	if got := acts[0].NewDue.UTC().Format(time.RFC3339); got != "2026-12-27T03:00:00Z" {
		t.Errorf("new due = %s, want 2026-12-27T03:00:00Z", got)
	}
	if got := acts[0].NewNext.UTC().Format(time.RFC3339); got != "2027-01-03T03:00:00Z" {
		t.Errorf("new next = %s, want 2027-01-03T03:00:00Z", got)
	}
}

func TestPlanDoneToday(t *testing.T) {
	now := must(t, "2026-12-26T04:41:00Z")
	due := must(t, "2026-12-26T03:00:00Z")
	acts := Plan([]Task{{ID: "1", Recurrent: true, Status: "Done", Due: &due, IntervalName: "Week(s)"}}, now)
	if len(acts) != 1 || !acts[0].Roll {
		t.Fatalf("want a roll, got %+v", acts)
	}
	if got := acts[0].NewDue.UTC().Format(time.RFC3339); got != "2027-01-02T03:00:00Z" {
		t.Errorf("new due = %s, want 2027-01-02T03:00:00Z", got)
	}
}

func TestPlanDoneFutureDue(t *testing.T) {
	// Done early: due date is still in the future, must advance one interval.
	now := must(t, "2026-12-26T04:41:00Z")
	due := must(t, "2026-12-27T03:00:00Z")
	acts := Plan([]Task{{ID: "1", Recurrent: true, Done: true, Due: &due, IntervalName: "Week(s)"}}, now)
	if len(acts) != 1 {
		t.Fatalf("got %d actions, want 1: %+v", len(acts), acts)
	}
	if !acts[0].Roll || acts[0].NewDue.UTC().Format(time.RFC3339) != "2027-01-03T03:00:00Z" {
		t.Errorf("got %+v, want roll with due 2027-01-03T03:00:00Z", acts[0])
	}
}

func TestPlanNotDoneAndBadInterval(t *testing.T) {
	now := must(t, "2026-12-26T04:41:00Z")
	due := must(t, "2024-04-21T03:00:00Z")
	acts := Plan([]Task{
		{ID: "1", Recurrent: true, Due: &due, IntervalName: "Week(s)"},
		{ID: "2", Recurrent: true, Done: true, Due: &due, IntervalName: "Fortnight(s)"},
		{ID: "3", Recurrent: false, Done: true, Due: &due, IntervalName: "Week(s)"},
	}, now)
	if len(acts) != 2 {
		t.Fatalf("non-recurrent should be skipped, got %d actions", len(acts))
	}
	for _, a := range acts {
		if a.Roll {
			t.Errorf("should not roll: %+v", a)
		}
		if a.Reason == "" {
			t.Errorf("missing reason: %+v", a)
		}
	}
}

func TestParseInterval(t *testing.T) {
	for in, want := range map[string]string{
		"Week(s)": "week", "Day(s)": "day", "Month(s)": "month", "Year(s)": "year",
		"weekly": "week", "days": "day", "Hour(s)": "hour",
	} {
		iv, err := ParseInterval(in)
		if err != nil || iv.Unit != want {
			t.Errorf("ParseInterval(%q) = %v, %v; want %s", in, iv, err, want)
		}
	}
	if _, err := ParseInterval("Fortnight(s)"); err == nil {
		t.Error("fortnight should fail")
	}
	if _, err := ParseInterval(""); err == nil {
		t.Error("empty interval should fail")
	}
	for in, want := range map[string]string{
		"Minute(s)": "minute", "Hour(s)": "hour", "minutely": "minute",
		"hourly": "hour", "monthly": "month", "annual": "year", "annually": "year",
	} {
		iv, err := ParseInterval(in)
		if err != nil || iv.Unit != want {
			t.Errorf("ParseInterval(%q) = %v, %v; want unit %s", in, iv, err, want)
		}
	}
}

func ExampleParseInterval() {
	iv, _ := ParseInterval("Week(s)")
	due := time.Date(2026, 12, 26, 3, 0, 0, 0, time.UTC)
	next, _ := iv.Add(due)
	fmt.Println(iv, next.Format("2006-01-02"))
	// Output: weekly 2027-01-02
}

func TestIntervalAdd(t *testing.T) {
	base := must(t, "2026-12-26T03:00:00Z")
	if got, ok := (Interval{Unit: "week", N: 2}).Add(base); !ok || !got.Equal(base.AddDate(0, 0, 14)) {
		t.Errorf("Add(week, 2) = %v, %v; want %v, true", got, ok, base.AddDate(0, 0, 14))
	}
	if got, ok := (Interval{Unit: "fortnight"}).Add(base); ok || !got.Equal(base) {
		t.Errorf("Add(unknown) = %v, %v; want %v, false", got, ok, base)
	}
}

func TestIntervalAddUnits(t *testing.T) {
	base := must(t, "2026-12-26T03:00:00Z")
	cases := []struct {
		unit string
		n    int
		want time.Time
	}{
		{"minute", 5, base.Add(5 * time.Minute)},
		{"hour", 2, base.Add(2 * time.Hour)},
		{"day", 1, base.AddDate(0, 0, 1)},
		{"week", 1, base.AddDate(0, 0, 7)},
		{"month", 1, base.AddDate(0, 1, 0)},
		{"year", 1, base.AddDate(1, 0, 0)},
		{"day", 0, base.AddDate(0, 0, 1)}, // N <= 0 counts as 1
		{"day", -3, base.AddDate(0, 0, 1)},
	}
	for _, c := range cases {
		got, ok := (Interval{Unit: c.unit, N: c.n}).Add(base)
		if !ok || !got.Equal(c.want) {
			t.Errorf("Add(%s, %d) = %v, %v; want %v, true", c.unit, c.n, got, ok, c.want)
		}
	}
}

func TestIntervalString(t *testing.T) {
	cases := map[string]string{
		"minute": "minutely", "hour": "hourly", "day": "daily",
		"week": "weekly", "month": "monthly", "year": "yearly",
		"fortnight": "fortnight",
	}
	for unit, want := range cases {
		if got := (Interval{Unit: unit, N: 1}).String(); got != want {
			t.Errorf("String(%q) = %q, want %q", unit, got, want)
		}
	}
}

func TestTaskCompleted(t *testing.T) {
	cases := []struct {
		task Task
		want bool
	}{
		{Task{Done: true}, true},
		{Task{Status: "Done"}, true},
		{Task{Status: " done "}, true},
		{Task{Status: "To Do"}, false},
		{Task{}, false},
	}
	for _, c := range cases {
		if got := c.task.Completed(); got != c.want {
			t.Errorf("Completed(%+v) = %v, want %v", c.task, got, c.want)
		}
	}
}

func TestPlanReasons(t *testing.T) {
	now := must(t, "2026-12-26T04:41:00Z")
	acts := Plan([]Task{
		{ID: "1", Recurrent: true, Done: true, IntervalName: "Week(s)"},
		{ID: "2", Recurrent: true, IntervalName: "Week(s)"},
	}, now)
	if len(acts) != 2 {
		t.Fatalf("Plan() returned %d actions, want 2", len(acts))
	}
	if acts[0].Roll || acts[0].Reason != "no due date" {
		t.Errorf("action[0] = %+v, want no roll with reason %q", acts[0], "no due date")
	}
	if acts[1].Roll || acts[1].Reason != "no due date" {
		t.Errorf("action[1] = %+v, want no roll with reason %q", acts[1], "no due date")
	}
}

func TestRollDatesUnknownUnit(t *testing.T) {
	due := must(t, "2026-12-26T03:00:00Z")
	if _, _, err := rollDates(due, Interval{Unit: "fortnight"}, due); err == nil {
		t.Error("rollDates(unknown unit) error = nil, want error")
	}
}
