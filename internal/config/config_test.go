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
	if _, err := DefaultPath(); err == nil {
		t.Error("DefaultPath() error = nil, want missing-home error")
	}
	if _, err := PluginsDir(); err == nil {
		t.Error("PluginsDir() error = nil, want missing-home error")
	}
}

func TestDirsDefaultFromHome(t *testing.T) {
	t.Setenv("HOME", "/home/demo")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("ANYPLUG_PLUGINS_DIR", "")
	t.Setenv("ANYPLUG_STATE_DIR", "")

	cases := []struct {
		name string
		got  func() (string, error)
		want string
	}{
		{"ConfigDir", ConfigDir, "/home/demo/.config/anyplug"},
		{"DefaultPath", DefaultPath, "/home/demo/.config/anyplug/config.json"},
		{"PluginsDir", PluginsDir, "/home/demo/.config/anyplug/plugins"},
		{"StateDir", StateDir, "/home/demo/.local/state/anyplug"},
	}
	for _, c := range cases {
		got, err := c.got()
		if err != nil || got != c.want {
			t.Errorf("%s() = %q, %v; want %q, nil", c.name, got, err, c.want)
		}
	}
}

func TestDirEnvOverrides(t *testing.T) {
	t.Setenv("ANYPLUG_PLUGINS_DIR", "/plugins")
	t.Setenv("ANYPLUG_STATE_DIR", "/state")
	if got, err := PluginsDir(); err != nil || got != "/plugins" {
		t.Errorf("PluginsDir() = %q, %v; want %q, nil", got, err, "/plugins")
	}
	if got, err := StateDir(); err != nil || got != "/state" {
		t.Errorf("StateDir() = %q, %v; want %q, nil", got, err, "/state")
	}

	t.Setenv("ANYPLUG_STATE_DIR", "")
	t.Setenv("XDG_STATE_HOME", "/xdg-state")
	if got, err := StateDir(); err != nil || got != "/xdg-state/anyplug" {
		t.Errorf("StateDir() = %q, %v; want %q, nil", got, err, "/xdg-state/anyplug")
	}
}

func TestKeyPrefersAPIKey(t *testing.T) {
	k, err := (&Config{APIKey: "direct", KeyFile: "/nonexistent/key"}).Key()
	if err != nil || k != "direct" {
		t.Errorf("Key() = %q, %v; want %q, nil", k, err, "direct")
	}
	k, err = (&Config{}).Key()
	if err != nil || k != "" {
		t.Errorf("Key(empty) = %q, %v; want \"\", nil", k, err)
	}
}

func TestExpandHomeTilde(t *testing.T) {
	t.Setenv("HOME", "/home/demo")
	if got := ExpandHome("~"); got != "/home/demo" {
		t.Errorf("ExpandHome(~) = %q, want %q", got, "/home/demo")
	}
	if got := ExpandHome("~other/key"); got != "~other/key" {
		t.Errorf("ExpandHome(~other/key) = %q, want it unchanged", got)
	}
}

func TestLoadUnreadableFile(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores file permissions")
	}
	p := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(p, []byte("{}"), 0o000); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(p); err == nil {
		t.Error("Load(unreadable) error = nil, want read error")
	}
}
