package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadMissingIsEmpty(t *testing.T) {
	c, err := Load(filepath.Join(t.TempDir(), "config.json"))
	if err != nil {
		t.Fatalf("Load() error = %v, want nil", err)
	}
	if *c != (Config{}) {
		t.Fatalf("Load() = %+v, want empty config", c)
	}
}

func TestLoadRejectsBadJSON(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(p, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(p); err == nil {
		t.Fatal("Load() error = nil, want parse error")
	}
}

func TestKeyFromFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(p, []byte(" secret \n"), 0o600); err != nil {
		t.Fatal(err)
	}
	k, err := (&Config{KeyFile: p}).Key()
	if err != nil || k != "secret" {
		t.Fatalf("Key() = %q, %v; want %q, nil", k, err, "secret")
	}
}

func TestKeyMissingFileIsError(t *testing.T) {
	if _, err := (&Config{KeyFile: filepath.Join(t.TempDir(), "nope")}).Key(); err == nil {
		t.Fatal("Key() error = nil, want read error")
	}
}

func TestExpandHome(t *testing.T) {
	t.Setenv("HOME", "/home/demo")
	if got := ExpandHome("~/key"); got != "/home/demo/key" {
		t.Errorf("ExpandHome(~/key) = %q, want %q", got, "/home/demo/key")
	}
	if got := ExpandHome("/abs/key"); got != "/abs/key" {
		t.Errorf("ExpandHome(/abs/key) = %q, want it unchanged", got)
	}
}

func TestDefaultPathUsesXDG(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/xdg")
	p, err := DefaultPath()
	if err != nil || p != "/xdg/anyplug/config.json" {
		t.Fatalf("DefaultPath() = %q, %v; want %q, nil", p, err, "/xdg/anyplug/config.json")
	}
}

func TestDirsFailWithoutHome(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("ANYPLUG_PLUGINS_DIR", "")
	t.Setenv("ANYPLUG_STATE_DIR", "")
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("HOME", "")
	if _, err := ConfigDir(); err == nil {
		t.Error("ConfigDir() error = nil, want missing-home error")
	}
	if _, err := StateDir(); err == nil {
		t.Error("StateDir() error = nil, want missing-home error")
	}
}
