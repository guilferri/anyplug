package cmd

import (
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"anyplug/internal/manager"
)

func TestRootSubcommands(t *testing.T) {
	for _, name := range []string{"add", "daemon", "list", "rm", "run", "space"} {
		c, _, err := rootCmd.Find([]string{name})
		if err != nil || c == nil || c.Name() != name {
			t.Errorf("rootCmd.Find(%q) = %v, %v; want command %q", name, c, err, name)
		}
	}
	if rootCmd.Version != manager.Version {
		t.Errorf("rootCmd.Version = %q, want %q", rootCmd.Version, manager.Version)
	}
	for _, flag := range []string{"config", "plugins-dir", "state-dir"} {
		if rootCmd.PersistentFlags().Lookup(flag) == nil {
			t.Errorf("persistent flag --%s missing", flag)
		}
	}
}

func TestRootHelp(t *testing.T) {
	oldArgs := os.Args
	os.Args = []string{"anyplug", "--help"}
	t.Cleanup(func() { os.Args = oldArgs })
	rootCmd.SetOut(io.Discard)
	rootCmd.SetErr(io.Discard)
	t.Cleanup(func() {
		rootCmd.SetOut(nil)
		rootCmd.SetErr(nil)
	})

	Execute()
}

func TestExecuteErrors(t *testing.T) {
	t.Run("setup error", func(t *testing.T) {
		old := setupErr
		setupErr = errors.New("no home directory")
		t.Cleanup(func() { setupErr = old })
		if err := execute(nil); err == nil || !strings.Contains(err.Error(), "no home directory") {
			t.Fatalf("execute() error = %v, want setup error", err)
		}
	})
	t.Run("unknown command", func(t *testing.T) {
		rootCmd.SetOut(io.Discard)
		rootCmd.SetErr(io.Discard)
		t.Cleanup(func() {
			rootCmd.SetOut(nil)
			rootCmd.SetErr(nil)
		})
		if err := execute([]string{"definitely-not-a-command"}); err == nil {
			t.Fatal("execute(unknown) error = nil, want unknown command error")
		}
	})
}
