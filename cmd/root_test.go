package cmd

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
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

func TestPluginSubcommand(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "demo.sh")
	scriptBody := "#!/bin/sh\nprintf '%s|%s|%s\\n' \"$1\" \"$2\" \"$ANYPLUG_PLUGIN\"\n"
	if err := os.WriteFile(script, []byte(scriptBody), 0o755); err != nil {
		t.Fatal(err)
	}
	manifestJSON := `{"name":"demo","aliases":["dm"],"description":"Demo plugin","exec":"` + script + `","every":"1h"}`
	if err := os.WriteFile(filepath.Join(dir, "demo.json"), []byte(manifestJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(dir, "config.json")
	if err := os.WriteFile(cfgPath, []byte(`{"api_url":"http://127.0.0.1:1","api_key":"k","space_id":"sp"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	old := manager.Active
	manager.Active = manager.Settings{ConfigPath: cfgPath, PluginsDir: dir, StateDir: t.TempDir()}
	t.Cleanup(func() {
		manager.Active = old
		for _, c := range pluginCmds {
			rootCmd.RemoveCommand(c)
		}
		pluginCmds = nil
	})

	for _, args := range [][]string{{"dm", "init", "--x"}, {"demo", "init", "--x"}} {
		var out bytes.Buffer
		rootCmd.SetOut(&out)
		rootCmd.SetErr(io.Discard)
		t.Cleanup(func() {
			rootCmd.SetOut(nil)
			rootCmd.SetErr(nil)
		})
		if err := execute(args); err != nil {
			t.Fatalf("execute(%v) error = %v", args, err)
		}
		if got := strings.TrimSpace(out.String()); got != "init|--x|demo" {
			t.Errorf("execute(%v) output = %q, want init|--x|demo", args, got)
		}
	}
}

func TestPluginSubcommandFails(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "bad.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nexit 4\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifestJSON := `{"name":"bad","exec":"` + script + `","every":"1h"}`
	if err := os.WriteFile(filepath.Join(dir, "bad.json"), []byte(manifestJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(dir, "config.json")
	if err := os.WriteFile(cfgPath, []byte(`{"api_key":"k"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	old := manager.Active
	manager.Active = manager.Settings{ConfigPath: cfgPath, PluginsDir: dir, StateDir: t.TempDir()}
	t.Cleanup(func() {
		manager.Active = old
		for _, c := range pluginCmds {
			rootCmd.RemoveCommand(c)
		}
		pluginCmds = nil
	})
	rootCmd.SetOut(io.Discard)
	rootCmd.SetErr(io.Discard)
	t.Cleanup(func() {
		rootCmd.SetOut(nil)
		rootCmd.SetErr(nil)
	})
	if err := execute([]string{"bad", "init"}); err == nil || !strings.Contains(err.Error(), "bad") {
		t.Errorf("execute(bad init) error = %v, want plugin exit error", err)
	}
}
