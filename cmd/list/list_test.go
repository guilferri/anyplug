package list

import (
	"os"
	"path/filepath"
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

func writePlugin(t *testing.T, s manager.Settings, name, extraJSON string) {
	t.Helper()
	script := filepath.Join(t.TempDir(), name+".sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(s.PluginsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := `{"name":"` + name + `","description":"demo plugin","exec":"` + script + `","every":"1h"` + extraJSON + `}`
	if err := os.WriteFile(filepath.Join(s.PluginsDir, name+".json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func execute(t *testing.T) error {
	t.Helper()
	cmd := NewListCmd()
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true
	return cmd.Execute()
}

func TestListEmpty(t *testing.T) {
	testSettings(t)
	if err := execute(t); err != nil {
		t.Fatalf("Execute() error = %v, want nil", err)
	}
}

func TestListWithPluginsAndState(t *testing.T) {
	s := testSettings(t)
	writePlugin(t, s, "alpha", "")
	writePlugin(t, s, "beta", `,"enabled":false`)
	writePlugin(t, s, "gamma", "")

	if err := os.MkdirAll(s.StateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	state := `{"plugins":{` +
		`"alpha":{"last_run":"` + now.Format(time.RFC3339) + `","last_exit":0},` +
		`"beta":{"last_run":"` + now.Add(-2*time.Hour).Format(time.RFC3339) + `","last_exit":1}` +
		`}}`
	if err := os.WriteFile(s.StatePath(), []byte(state), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := execute(t); err != nil {
		t.Fatalf("Execute() error = %v, want nil", err)
	}
}

func TestListReportsProblems(t *testing.T) {
	s := testSettings(t)
	writePlugin(t, s, "alpha", "")
	if err := os.WriteFile(filepath.Join(s.PluginsDir, "bad.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := execute(t); err != nil {
		t.Fatalf("Execute() error = %v, want nil", err)
	}
}

func TestListUnreadableKey(t *testing.T) {
	s := testSettings(t)
	cfg := `{"key_file":"` + filepath.Join(t.TempDir(), "missing-key") + `"}`
	if err := os.WriteFile(s.ConfigPath, []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := execute(t); err != nil {
		t.Fatalf("Execute() error = %v, want nil", err)
	}
}

func TestListConfigError(t *testing.T) {
	s := testSettings(t)
	if err := os.WriteFile(s.ConfigPath, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := execute(t); err == nil {
		t.Fatal("Execute() error = nil, want config error")
	}
}

func TestListReportsCorruptState(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "state.json"), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	manager.Active = manager.Settings{
		ConfigPath: filepath.Join(dir, "config.json"),
		PluginsDir: dir,
		StateDir:   dir,
	}
	if err := execute(t); err == nil {
		t.Fatal("list ignored a corrupt state file")
	}
}
