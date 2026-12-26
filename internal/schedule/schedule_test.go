package schedule

import (
	"testing"
	"time"
)

func TestDue(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	if !Due(nil, time.Hour, now) {
		t.Fatal("never run should be due")
	}
	hourAgo := now.Add(-time.Hour)
	if !Due(&hourAgo, time.Hour, now) {
		t.Fatal("exactly at interval should be due")
	}
	minuteAgo := now.Add(-time.Minute)
	if Due(&minuteAgo, time.Hour, now) {
		t.Fatal("recently run should not be due")
	}
}

func TestNext(t *testing.T) {
	if got := Next(nil, time.Hour); !got.IsZero() {
		t.Errorf("Next(nil) = %v, want zero time", got)
	}
	last := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	if got, want := Next(&last, time.Hour), last.Add(time.Hour); !got.Equal(want) {
		t.Errorf("Next(last, 1h) = %v, want %v", got, want)
	}
}
