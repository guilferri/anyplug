package add

import (
	"os"
	"path/filepath"
	"testing"

	"anyplug/internal/manager"
)

func TestAddInstallsManifest(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "src.json")
	if err := os.WriteFile(src, []byte(`{"name":"demo","exec":"`+bin+`","every":"1h"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	plugins := filepath.Join(dir, "plugins")
	manager.Active = manager.Settings{PluginsDir: plugins}

	cmd := NewAddCmd()
	cmd.SetArgs([]string{src})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(plugins, "demo.json")); err != nil {
		t.Fatalf("installed manifest missing: %v", err)
	}
}

func TestAddRejectsInvalidManifest(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.json")
	if err := os.WriteFile(src, []byte(`{"name":"demo"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	plugins := filepath.Join(dir, "plugins")
	manager.Active = manager.Settings{PluginsDir: plugins}

	cmd := NewAddCmd()
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true
	cmd.SetArgs([]string{src})
	if err := cmd.Execute(); err == nil {
		t.Fatal("add accepted a manifest without exec")
	}
	if _, err := os.Stat(plugins); !os.IsNotExist(err) {
		t.Fatalf("plugins dir was created for an invalid manifest: %v", err)
	}
}
