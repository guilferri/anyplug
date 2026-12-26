package daemon

import "testing"

func TestDaemonRejectsNonPositiveTick(t *testing.T) {
	for _, tick := range []string{"0s", "-1s"} {
		cmd := NewDaemonCmd()
		cmd.SilenceUsage = true
		cmd.SilenceErrors = true
		cmd.SetArgs([]string{"--tick", tick})
		if err := cmd.Execute(); err == nil {
			t.Errorf("Execute(--tick %s) error = nil, want positive-tick error", tick)
		}
	}
}
