package manager

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"anyplug/internal/anclient"
	"anyplug/internal/config"
	"anyplug/internal/manifest"
	"anyplug/internal/runner"
)

func TestConfigAppliesEnvOverrides(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "config.json")
	if err := os.WriteFile(p, []byte(`{"api_url":"http://a","space_id":"s1"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ANYTYPE_API_URL", "http://b")
	t.Setenv("ANYTYPE_SPACE_ID", "s2")
	cfg, err := (Settings{ConfigPath: p}).Config()
	if err != nil {
		t.Fatalf("Config() error = %v", err)
	}
	if cfg.APIURL != "http://b" || cfg.SpaceID != "s2" {
		t.Errorf("Config() = %+v, want env overrides http://b / s2", cfg)
	}
}

func TestConfigDefaultsURL(t *testing.T) {
	t.Setenv("ANYTYPE_API_URL", "")
	t.Setenv("ANYTYPE_SPACE_ID", "")
	cfg, err := (Settings{ConfigPath: filepath.Join(t.TempDir(), "missing.json")}).Config()
	if err != nil {
		t.Fatalf("Config() error = %v", err)
	}
	if cfg.APIURL != anclient.DefaultBaseURL {
		t.Errorf("APIURL = %q, want %q", cfg.APIURL, anclient.DefaultBaseURL)
	}
}

func TestPluginEnv(t *testing.T) {
	keyFile := filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(keyFile, []byte("secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{APIURL: "http://x", SpaceID: "sp", KeyFile: keyFile}
	m := manifest.Manifest{Name: "demo", Env: map[string]string{"FOO": "bar"}}
	env := "|" + strings.Join((Settings{}).PluginEnv(cfg, m), "|") + "|"
	for _, want := range []string{
		"|ANYPLUG=1|", "|ANYPLUG_PLUGIN=demo|", "|ANYTYPE_API_URL=http://x|",
		"|ANYTYPE_SPACE_ID=sp|", "|ANYTYPE_API_KEY=secret|", "|FOO=bar|",
	} {
		if !strings.Contains(env, want) {
			t.Errorf("PluginEnv() missing %q", want)
		}
	}
}

func TestAppendLog(t *testing.T) {
	dir := t.TempDir()
	s := Settings{StateDir: dir}
	m := manifest.Manifest{Name: "demo"}
	for i := 0; i < 2; i++ {
		if err := s.AppendLog(m, runner.Result{ExitCode: i, Duration: time.Second, Output: "hi"}); err != nil {
			t.Fatalf("AppendLog() error = %v", err)
		}
	}
	b, err := os.ReadFile(filepath.Join(dir, "log.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) != 2 {
		t.Fatalf("log has %d lines, want 2", len(lines))
	}
	if !strings.Contains(lines[0], `"plugin":"demo"`) || !strings.Contains(lines[1], `"exit":1`) {
		t.Errorf("log lines = %q, want plugin demo and exit codes", lines)
	}
}

func TestShort(t *testing.T) {
	for in, want := range map[string]string{
		"abc":                        "abc",
		"bafyreihohs2i3wq.24d8qm8s":  "24d8qm8s",
		"bafyxyz.24d8qm8sy5u2oextra": "24d8qm8sy5u2oe",
	} {
		if got := Short(in); got != want {
			t.Errorf("Short(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestHumanInterval(t *testing.T) {
	for in, want := range map[time.Duration]string{
		time.Hour:          "@hourly",
		24 * time.Hour:     "@daily",
		7 * 24 * time.Hour: "@weekly",
		90 * time.Minute:   "1h30m0s",
	} {
		if got := HumanInterval(in); got != want {
			t.Errorf("HumanInterval(%v) = %q, want %q", in, got, want)
		}
	}
}

func TestDefaultSettings(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/cfg")
	t.Setenv("XDG_STATE_HOME", "/st")
	t.Setenv("ANYPLUG_PLUGINS_DIR", "")
	t.Setenv("ANYPLUG_STATE_DIR", "")
	s, err := DefaultSettings()
	if err != nil {
		t.Fatalf("DefaultSettings() error = %v", err)
	}
	if s.ConfigPath != "/cfg/anyplug/config.json" || s.PluginsDir != "/cfg/anyplug/plugins" || s.StateDir != "/st/anyplug" {
		t.Errorf("DefaultSettings() = %+v, want ConfigPath=/cfg/anyplug/config.json PluginsDir=/cfg/anyplug/plugins StateDir=/st/anyplug", s)
	}
	if got, want := (Settings{StateDir: "/st/anyplug"}).StatePath(), "/st/anyplug/state.json"; got != want {
		t.Errorf("StatePath() = %q, want %q", got, want)
	}
}
