package manager

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"anyplug/internal/anclient"
	"anyplug/internal/config"
	"anyplug/internal/manifest"
	"anyplug/internal/runner"
	"anyplug/internal/state"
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

func TestDefaultSettingsError(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("ANYPLUG_PLUGINS_DIR", "")
	t.Setenv("ANYPLUG_STATE_DIR", "")
	t.Setenv("HOME", "")
	if _, err := DefaultSettings(); err == nil {
		t.Error("DefaultSettings() error = nil, want missing-home error")
	}
}

func TestConfigLoadError(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(p, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := (Settings{ConfigPath: p}).Config(); err == nil {
		t.Error("Config() error = nil, want parse error")
	}
}

func TestPluginEnvWithoutCredentials(t *testing.T) {
	cfg := &config.Config{KeyFile: filepath.Join(t.TempDir(), "missing-key")}
	env := "|" + strings.Join((Settings{}).PluginEnv(cfg, manifest.Manifest{Name: "demo"}), "|") + "|"
	for _, unwanted := range []string{"|ANYTYPE_API_KEY=", "|ANYTYPE_API_URL=", "|ANYTYPE_SPACE_ID="} {
		if strings.Contains(env, unwanted) {
			t.Errorf("PluginEnv() contains %q, want it omitted", unwanted)
		}
	}
}

func TestAppendLogErrors(t *testing.T) {
	t.Run("state dir is a file", func(t *testing.T) {
		dir := t.TempDir()
		file := filepath.Join(dir, "state")
		if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := (Settings{StateDir: file}).AppendLog(manifest.Manifest{Name: "demo"}, runner.Result{}); err == nil {
			t.Error("AppendLog() error = nil, want mkdir error")
		}
	})
	t.Run("log path is a directory", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, "log.jsonl"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := (Settings{StateDir: dir}).AppendLog(manifest.Manifest{Name: "demo"}, runner.Result{}); err == nil {
			t.Error("AppendLog() error = nil, want open error")
		}
	})
}

func writeScript(t *testing.T, dir, body string) string {
	t.Helper()
	p := filepath.Join(dir, "plugin.sh")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRunOne(t *testing.T) {
	dir := t.TempDir()
	script := writeScript(t, dir, `echo "hello from plugin"`)
	s := Settings{StateDir: filepath.Join(dir, "state")}
	m := manifest.Manifest{Name: "demo", Exec: script}
	st := &state.State{Plugins: map[string]*state.PluginState{}}

	res := s.RunOne(context.Background(), &config.Config{}, st, m)
	if res.Err != nil || res.ExitCode != 0 || !strings.Contains(res.Output, "hello from plugin") {
		t.Fatalf("RunOne() = %+v, want exit 0 with plugin output", res)
	}
	ps := st.Plugins["demo"]
	if ps == nil || ps.LastRun == nil || ps.LastExit != 0 || !strings.Contains(ps.LastMessage, "hello from plugin") {
		t.Fatalf("state = %+v, want demo record with last run, exit 0 and message", ps)
	}
	b, err := os.ReadFile(filepath.Join(s.StateDir, "log.jsonl"))
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	if !strings.Contains(string(b), `"plugin":"demo"`) {
		t.Errorf("log.jsonl = %q, want a demo entry", b)
	}
}

func TestRunOneReportsLogFailure(t *testing.T) {
	dir := t.TempDir()
	script := writeScript(t, dir, `exit 0`)
	stateDir := filepath.Join(dir, "state")
	if err := os.MkdirAll(filepath.Join(stateDir, "log.jsonl"), 0o755); err != nil {
		t.Fatal(err)
	}
	st := &state.State{Plugins: map[string]*state.PluginState{}}
	res := (Settings{StateDir: stateDir}).RunOne(context.Background(), &config.Config{}, st, manifest.Manifest{Name: "demo", Exec: script})
	if res.Err != nil || res.ExitCode != 0 {
		t.Fatalf("RunOne() = %+v, want exit 0 even when the log cannot be written", res)
	}
}

func TestPlugins(t *testing.T) {
	dir := t.TempDir()
	script := writeScript(t, dir, `exit 0`)
	body := `{"name":"demo","exec":"` + script + `","every":"1h"}`
	if err := os.WriteFile(filepath.Join(dir, "demo.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	ms, problems := (Settings{PluginsDir: dir}).Plugins()
	if len(ms) != 1 || ms[0].Name != "demo" || len(problems) != 0 {
		t.Errorf("Plugins() = %+v, %v; want [demo], no problems", ms, problems)
	}
}

func TestDefaultSettingsStateDirError(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/cfg")
	t.Setenv("ANYPLUG_PLUGINS_DIR", "")
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("ANYPLUG_STATE_DIR", "")
	t.Setenv("HOME", "")
	if _, err := DefaultSettings(); err == nil {
		t.Error("DefaultSettings() error = nil, want state-dir error")
	}
}

func TestPublisher(t *testing.T) {
	if pub, err := (Settings{}).Publisher(&config.Config{}); pub != nil || err != nil {
		t.Errorf("Publisher(unconfigured) = %v, %v; want nil, nil", pub, err)
	}
	if pub, err := (Settings{}).Publisher(&config.Config{Publish: &config.Publish{SpaceID: "ps"}, APIKey: "k"}); pub == nil || err != nil {
		t.Errorf("Publisher(configured) = %v, %v; want a client, nil", pub, err)
	}
	if _, err := (Settings{}).Publisher(&config.Config{Publish: &config.Publish{SpaceID: "ps"}}); err == nil {
		t.Error("Publisher(no key) error = nil, want error")
	}
	badKey := &config.Config{Publish: &config.Publish{SpaceID: "ps"}, KeyFile: filepath.Join(t.TempDir(), "missing")}
	if _, err := (Settings{}).Publisher(badKey); err == nil || !strings.Contains(err.Error(), "api key") {
		t.Errorf("Publisher(unreadable key) error = %v, want api key error", err)
	}
}

func TestSetPluginEnabled(t *testing.T) {
	dir := t.TempDir()
	script := writeScript(t, dir, `exit 0`)
	body := `{"name":"demo","exec":"` + script + `","every":"1h","extra":"kept"}`
	path := filepath.Join(dir, "demo.json")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	s := Settings{PluginsDir: dir}
	ms, _ := s.Plugins()
	if len(ms) != 1 {
		t.Fatalf("Plugins() = %v, want one manifest", ms)
	}
	if err := s.SetPluginEnabled(ms[0], false); err != nil {
		t.Fatalf("SetPluginEnabled() error = %v", err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got["enabled"] != false || got["extra"] != "kept" || got["name"] != "demo" {
		t.Errorf("manifest = %v, want enabled false, extra kept, name demo", got)
	}

	// A manifest built in code falls back to <PluginsDir>/<name>.json.
	if err := s.SetPluginEnabled(manifest.Manifest{Name: "demo"}, true); err != nil {
		t.Fatalf("SetPluginEnabled(fallback path) error = %v", err)
	}
	ms, _ = s.Plugins()
	if len(ms) != 1 || !ms[0].IsEnabled() {
		t.Errorf("manifest after enable = %+v, want enabled", ms)
	}

	if err := s.SetPluginEnabled(manifest.Manifest{Name: "missing"}, true); err == nil {
		t.Error("SetPluginEnabled(missing) error = nil, want read error")
	}
	if err := os.WriteFile(filepath.Join(dir, "bad.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.SetPluginEnabled(manifest.Manifest{Name: "bad"}, true); err == nil {
		t.Error("SetPluginEnabled(bad json) error = nil, want parse error")
	}
}

func TestStatusOf(t *testing.T) {
	cases := []struct {
		name string
		res  runner.Result
		want string
	}{
		{"ok", runner.Result{ExitCode: 0}, state.StatusOK},
		{"failed exit", runner.Result{ExitCode: 2}, state.StatusFailed},
		{"failed error", runner.Result{ExitCode: runner.ExitCodeNotRun, Err: os.ErrDeadlineExceeded}, state.StatusFailed},
		{"timeout", runner.Result{ExitCode: runner.ExitCodeNotRun, TimedOut: true}, state.StatusTimeout},
	}
	for _, c := range cases {
		if got := statusOf(c.res); got != c.want {
			t.Errorf("statusOf(%s) = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestRunOnePublishes(t *testing.T) {
	var created int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/search"):
			if _, err := io.WriteString(w, `{"data":[],"has_more":false}`); err != nil {
				t.Errorf("write: %v", err)
			}
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/objects"):
			created++
			if _, err := io.WriteString(w, `{"id":"new1"}`); err != nil {
				t.Errorf("write: %v", err)
			}
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	script := writeScript(t, dir, `echo published`)
	cfg := &config.Config{
		APIURL:  srv.URL,
		APIKey:  "k",
		Publish: &config.Publish{SpaceID: "ps"},
	}
	st := &state.State{Plugins: map[string]*state.PluginState{}}
	res := (Settings{StateDir: filepath.Join(dir, "state")}).RunOne(context.Background(), cfg, st, manifest.Manifest{Name: "demo", Exec: script})
	if res.Err != nil || res.ExitCode != 0 {
		t.Fatalf("RunOne() = %+v, want exit 0", res)
	}
	if created != 1 {
		t.Errorf("created = %d objects, want 1", created)
	}
	if ps := st.Plugins["demo"]; ps == nil || ps.LastStatus != state.StatusOK || ps.LastOutput == "" {
		t.Errorf("state = %+v, want LastStatus OK and LastOutput set", ps)
	}
}

func TestRunCLI(t *testing.T) {
	dir := t.TempDir()
	script := writeScript(t, dir, `printf '%s|%s|%s\n' "$1" "$2" "$ANYPLUG_PLUGIN"`)
	cfg := &config.Config{APIKey: "k"}
	var out, errOut strings.Builder
	err := (Settings{}).RunCLI(context.Background(), cfg, manifest.Manifest{Name: "demo", Exec: script}, []string{"init", "--x"}, strings.NewReader(""), &out, &errOut)
	if err != nil {
		t.Fatalf("RunCLI() error = %v", err)
	}
	if got := strings.TrimSpace(out.String()); got != "init|--x|demo" {
		t.Errorf("output = %q, want init|--x|demo", got)
	}

	bad := writeScript(t, dir, `echo boom >&2; exit 3`)
	err = (Settings{}).RunCLI(context.Background(), cfg, manifest.Manifest{Name: "demo", Exec: bad}, nil, nil, &out, &errOut)
	if err == nil || !strings.Contains(err.Error(), "demo") {
		t.Errorf("RunCLI(failing) error = %v, want exit error", err)
	}
	if !strings.Contains(errOut.String(), "boom") {
		t.Errorf("stderr = %q, want the plugin's stderr streamed", errOut.String())
	}
}
