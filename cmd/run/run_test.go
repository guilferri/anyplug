package run

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"anyplug/internal/manager"
)

func testSettings(t *testing.T) manager.Settings {
	t.Helper()
	dir := t.TempDir()
	s := manager.Settings{
		ConfigPath: filepath.Join(dir, "config.json"),
		PluginsDir: filepath.Join(dir, "plugins"),
		StateDir:   filepath.Join(dir, "state"),
	}
	manager.Active = s
	return s
}

func writePlugin(t *testing.T, s manager.Settings, name, scriptBody, extraJSON string) {
	t.Helper()
	scriptDir := t.TempDir()
	script := filepath.Join(scriptDir, name+".sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\n"+scriptBody+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(s.PluginsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := `{"name":"` + name + `","exec":"` + script + `","every":"1h"` + extraJSON + `}`
	if err := os.WriteFile(filepath.Join(s.PluginsDir, name+".json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func execute(t *testing.T, args ...string) error {
	t.Helper()
	cmd := NewRunCmd()
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true
	cmd.SetArgs(args)
	return cmd.Execute()
}

func TestRunValidation(t *testing.T) {
	testSettings(t)
	cases := []struct {
		name string
		args []string
	}{
		{"no arguments", nil},
		{"unknown plugin", []string{"nope"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if err := execute(t, c.args...); err == nil {
				t.Fatalf("Execute(%v) error = nil, want validation error", c.args)
			}
		})
	}
}

func TestRunNamedPlugin(t *testing.T) {
	s := testSettings(t)
	writePlugin(t, s, "demo", `echo "hi from run"`, "")

	if err := execute(t, "demo"); err != nil {
		t.Fatalf("Execute(demo) error = %v, want nil", err)
	}
	stateJSON, err := os.ReadFile(s.StatePath())
	if err != nil {
		t.Fatalf("read state: %v", err)
	}
	if !strings.Contains(string(stateJSON), `"demo"`) {
		t.Errorf("state = %s, want a demo record", stateJSON)
	}
	logJSON, err := os.ReadFile(filepath.Join(s.StateDir, "log.jsonl"))
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	if !strings.Contains(string(logJSON), "hi from run") {
		t.Errorf("log = %s, want plugin output", logJSON)
	}
}

func TestRunAllSkipsDisabled(t *testing.T) {
	s := testSettings(t)
	writePlugin(t, s, "alpha", `exit 0`, "")
	writePlugin(t, s, "beta", `exit 0`, `,"enabled":false`)

	if err := execute(t, "--all"); err != nil {
		t.Fatalf("Execute(--all) error = %v, want nil", err)
	}
	stateJSON, err := os.ReadFile(s.StatePath())
	if err != nil {
		t.Fatalf("read state: %v", err)
	}
	if !strings.Contains(string(stateJSON), `"alpha"`) {
		t.Errorf("state = %s, want alpha", stateJSON)
	}
	if strings.Contains(string(stateJSON), `"beta"`) {
		t.Errorf("state = %s, want beta skipped (disabled)", stateJSON)
	}
}

func TestRunNamedDisabledRuns(t *testing.T) {
	s := testSettings(t)
	writePlugin(t, s, "beta", `exit 0`, `,"enabled":false`)

	if err := execute(t, "beta"); err != nil {
		t.Fatalf("Execute(beta) error = %v, want nil", err)
	}
	stateJSON, err := os.ReadFile(s.StatePath())
	if err != nil {
		t.Fatalf("read state: %v", err)
	}
	if !strings.Contains(string(stateJSON), `"beta"`) {
		t.Errorf("state = %s, want beta (named plugins run even when disabled)", stateJSON)
	}
}

func TestRunAllNoneEnabled(t *testing.T) {
	s := testSettings(t)
	writePlugin(t, s, "beta", `exit 0`, `,"enabled":false`)
	if err := execute(t, "--all"); err != nil {
		t.Fatalf("Execute(--all) error = %v, want nil", err)
	}
}

func TestRunPluginFailure(t *testing.T) {
	s := testSettings(t)
	writePlugin(t, s, "broken", `echo oops >&2; exit 3`, "")

	err := execute(t, "broken")
	if err == nil || !strings.Contains(err.Error(), "one or more plugins failed") {
		t.Fatalf("Execute(broken) error = %v, want plugins-failed error", err)
	}
}

func TestRunReportsInvalidManifest(t *testing.T) {
	s := testSettings(t)
	writePlugin(t, s, "demo", `exit 0`, "")
	if err := os.WriteFile(filepath.Join(s.PluginsDir, "bad.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := execute(t, "demo"); err != nil {
		t.Fatalf("Execute(demo) error = %v, want nil despite an invalid manifest", err)
	}
}

func TestRunCorruptState(t *testing.T) {
	s := testSettings(t)
	writePlugin(t, s, "demo", `exit 0`, "")
	if err := os.MkdirAll(s.StateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.StatePath(), []byte("{bad"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := execute(t, "demo"); err == nil || !strings.Contains(err.Error(), "state") {
		t.Fatalf("Execute(demo) error = %v, want state error", err)
	}
}

func TestRunStateSaveFailure(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	s := testSettings(t)
	writePlugin(t, s, "demo", `exit 0`, "")
	if err := os.MkdirAll(s.StateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.StatePath(), []byte(`{"plugins":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(s.StateDir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(s.StateDir, 0o755) })

	err := execute(t, "demo")
	if err == nil || !strings.Contains(err.Error(), "state save") {
		t.Fatalf("Execute(demo) error = %v, want state save error", err)
	}
}
