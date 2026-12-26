package rm

import (
	"os"
	"path/filepath"
	"testing"

	"anyplug/internal/manager"
)

func TestRmRejectsInvalidName(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(dir, "outside.json")
	if err := os.WriteFile(outside, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	manager.Active = manager.Settings{PluginsDir: filepath.Join(dir, "plugins")}
	cmd := NewRmCmd()
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true
	cmd.SetArgs([]string{"../outside"})
	if err := cmd.Execute(); err == nil {
		t.Fatal("rm accepted an invalid name")
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatalf("outside file was touched: %v", err)
	}
}

func TestRmRemovesManifest(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "demo.json")
	if err := os.WriteFile(p, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	manager.Active = manager.Settings{PluginsDir: dir}
	cmd := NewRmCmd()
	cmd.SetArgs([]string{"demo"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatalf("manifest still present: %v", err)
	}
}

func TestRmMissingManifest(t *testing.T) {
	manager.Active = manager.Settings{PluginsDir: t.TempDir()}
	cmd := NewRmCmd()
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true
	cmd.SetArgs([]string{"demo"})
	if err := cmd.Execute(); err == nil {
		t.Fatal("Execute(demo) error = nil, want remove error")
	}
}
