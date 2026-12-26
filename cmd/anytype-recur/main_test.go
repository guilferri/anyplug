package main

import "testing"

func TestSummaryLine(t *testing.T) {
	cases := []struct {
		name   string
		toRoll int
		failed int
		dry    bool
		want   string
	}{
		{"nothing to roll", 0, 0, false, "nothing to roll"},
		{"nothing to roll dry", 0, 0, true, "nothing to roll"},
		{"dry-run preview", 2, 0, true, "would roll 2 task(s)"},
		{"rolled", 2, 0, false, "rolled 2 task(s)"},
		{"rolled with a failure", 2, 1, false, "rolled 1 task(s)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := summaryLine(c.toRoll, c.failed, c.dry); got != c.want {
				t.Errorf("summaryLine(%d, %d, %v) = %q, want %q", c.toRoll, c.failed, c.dry, got, c.want)
			}
		})
	}
}
