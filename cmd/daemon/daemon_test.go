package daemon

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

func writePlugin(t *testing.T, s manager.Settings, name, scriptBody, extraJSON string) string {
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
	return script
}

func execute(t *testing.T, args ...string) error {
	t.Helper()
	cmd := NewDaemonCmd()
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true
	cmd.SetArgs(args)
	return cmd.Execute()
}

func TestDaemonRejectsNonPositiveTick(t *testing.T) {
	for _, tick := range []string{"0s", "-1s"} {
		if err := execute(t, "--tick", tick); err == nil {
			t.Errorf("Execute(--tick %s) error = nil, want positive-tick error", tick)
		}
	}
}

func TestDaemonOnceRunsDuePlugin(t *testing.T) {
	s := testSettings(t)
	writePlugin(t, s, "demo", `echo hello`, "")

	if err := execute(t, "--once"); err != nil {
		t.Fatalf("Execute(--once) error = %v, want nil", err)
	}
	stateJSON, err := os.ReadFile(s.StatePath())
	if err != nil {
		t.Fatalf("read state: %v", err)
	}
	if !strings.Contains(string(stateJSON), `"demo"`) {
		t.Errorf("state = %s, want a demo record", stateJSON)
	}
	if _, err := os.Stat(filepath.Join(s.StateDir, "log.jsonl")); err != nil {
		t.Errorf("log.jsonl missing: %v", err)
	}
}

func TestDaemonOnceSkipsRecentPlugin(t *testing.T) {
	s := testSettings(t)
	writePlugin(t, s, "demo", `echo hello`, "")
	if err := os.MkdirAll(s.StateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	state := `{"plugins":{"demo":{"last_run":"` + time.Now().UTC().Format(time.RFC3339) + `","last_exit":0}}}`
	if err := os.WriteFile(s.StatePath(), []byte(state), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := execute(t, "--once"); err != nil {
		t.Fatalf("Execute(--once) error = %v, want nil", err)
	}
	if _, err := os.Stat(filepath.Join(s.StateDir, "log.jsonl")); !os.IsNotExist(err) {
		t.Errorf("log.jsonl exists (%v), want no run for a plugin that ran recently", err)
	}
}

func TestDaemonOnceRecordsNonZeroExit(t *testing.T) {
	s := testSettings(t)
	writePlugin(t, s, "broken", `exit 2`, "")
	if err := execute(t, "--once"); err != nil {
		t.Fatalf("Execute(--once) error = %v, want nil", err)
	}
	stateJSON, err := os.ReadFile(s.StatePath())
	if err != nil {
		t.Fatalf("read state: %v", err)
	}
	if !strings.Contains(string(stateJSON), `"last_exit": 2`) {
		t.Errorf("state = %s, want last_exit 2", stateJSON)
	}
}

func TestDaemonOnceRecordsTimeout(t *testing.T) {
	s := testSettings(t)
	writePlugin(t, s, "slow", `sleep 1`, `,"timeout":"30ms"`)
	if err := execute(t, "--once"); err != nil {
		t.Fatalf("Execute(--once) error = %v, want nil", err)
	}
	stateJSON, err := os.ReadFile(s.StatePath())
	if err != nil {
		t.Fatalf("read state: %v", err)
	}
	if !strings.Contains(string(stateJSON), `"last_exit": -1`) {
		t.Errorf("state = %s, want last_exit -1 for a timeout", stateJSON)
	}
}

func TestDaemonOnceRecordsStartError(t *testing.T) {
	s := testSettings(t)
	script := writePlugin(t, s, "noexec", `exit 0`, "")
	if err := os.Chmod(script, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := execute(t, "--once"); err != nil {
		t.Fatalf("Execute(--once) error = %v, want nil", err)
	}
	stateJSON, err := os.ReadFile(s.StatePath())
	if err != nil {
		t.Fatalf("read state: %v", err)
	}
	if !strings.Contains(string(stateJSON), `"last_exit": -1`) {
		t.Errorf("state = %s, want last_exit -1 for a start failure", stateJSON)
	}
}

func TestDaemonOnceReportsInvalidManifest(t *testing.T) {
	s := testSettings(t)
	writePlugin(t, s, "demo", `exit 0`, "")
	if err := os.WriteFile(filepath.Join(s.PluginsDir, "bad.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := execute(t, "--once"); err != nil {
		t.Fatalf("Execute(--once) error = %v, want nil", err)
	}
}

func TestDaemonOnceStateError(t *testing.T) {
	s := testSettings(t)
	writePlugin(t, s, "demo", `exit 0`, "")
	if err := os.MkdirAll(s.StateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.StatePath(), []byte("{bad"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := execute(t, "--once"); err == nil || !strings.Contains(err.Error(), "state") {
		t.Fatalf("Execute(--once) error = %v, want state error", err)
	}
}

func TestDaemonOnceStateSaveFailure(t *testing.T) {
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

	err := execute(t, "--once")
	if err == nil || !strings.Contains(err.Error(), "state save") {
		t.Fatalf("Execute(--once) error = %v, want state save error", err)
	}
}

func TestDaemonLoopStopsOnContextCancel(t *testing.T) {
	s := testSettings(t)
	writePlugin(t, s, "demo", `exit 0`, "")

	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	cmd := NewDaemonCmd()
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true
	cmd.SetContext(ctx)
	cmd.SetArgs([]string{"--tick", "1h"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute(--tick 1h) error = %v, want nil after context cancel", err)
	}
	if _, err := os.Stat(s.StatePath()); err != nil {
		t.Errorf("state file missing after one tick: %v", err)
	}
}
