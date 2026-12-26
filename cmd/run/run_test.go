package run

import (
	"testing"

	"anyplug/internal/manager"
)

func TestRunValidation(t *testing.T) {
	dir := t.TempDir()
	manager.Active = manager.Settings{
		ConfigPath: dir + "/config.json",
		PluginsDir: dir,
		StateDir:   dir,
	}
	cases := []struct {
		name string
		args []string
	}{
		{"no arguments", nil},
		{"unknown plugin", []string{"nope"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cmd := NewRunCmd()
			cmd.SilenceUsage = true
			cmd.SilenceErrors = true
			cmd.SetArgs(c.args)
			if err := cmd.Execute(); err == nil {
				t.Fatalf("Execute(%v) error = nil, want validation error", c.args)
			}
		})
	}
}
