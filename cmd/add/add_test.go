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

func TestAddErrors(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	badJSON := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(badJSON, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	good := filepath.Join(dir, "good.json")
	if err := os.WriteFile(good, []byte(`{"name":"demo","exec":"`+bin+`","every":"1h"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	pluginsFile := filepath.Join(dir, "not-a-dir")
	if err := os.WriteFile(pluginsFile, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		src  string
		dir  string
	}{
		{"missing source", filepath.Join(dir, "missing.json"), filepath.Join(dir, "plugins")},
		{"bad json", badJSON, filepath.Join(dir, "plugins")},
		{"plugins dir is a file", good, pluginsFile},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			manager.Active = manager.Settings{PluginsDir: c.dir}
			cmd := NewAddCmd()
			cmd.SilenceUsage = true
			cmd.SilenceErrors = true
			cmd.SetArgs([]string{c.src})
			if err := cmd.Execute(); err == nil {
				t.Errorf("Execute(%s) error = nil, want error", c.src)
			}
		})
	}
}
