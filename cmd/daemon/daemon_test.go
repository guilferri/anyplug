package daemon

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

func writeJSON(t *testing.T, w http.ResponseWriter, body string) {
	t.Helper()
	if _, err := io.WriteString(w, body); err != nil {
		t.Errorf("write response: %v", err)
	}
}

func setPublishConfig(t *testing.T, s manager.Settings, apiURL, extra string) {
	t.Helper()
	cfg := `{"api_url":"` + apiURL + `","api_key":"k","publish":{"space_id":"ps"}` + extra + `}`
	if err := os.WriteFile(s.ConfigPath, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestDaemonAppliesEnabledControl(t *testing.T) {
	s := testSettings(t)
	writePlugin(t, s, "demo", `echo should not run`, "")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/search") {
			writeJSON(t, w, `{"data":[{"id":"o1","name":"demo","properties":{"plugin_enabled":false,"plugin_run_now":false}}],"has_more":false}`)
			return
		}
		t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	setPublishConfig(t, s, srv.URL, "")

	if err := execute(t, "--once"); err != nil {
		t.Fatalf("Execute(--once) error = %v, want nil", err)
	}
	b, err := os.ReadFile(filepath.Join(s.PluginsDir, "demo.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"enabled": false`) {
		t.Errorf("manifest = %s, want enabled false written back", b)
	}
	if _, err := os.Stat(filepath.Join(s.StateDir, "log.jsonl")); !os.IsNotExist(err) {
		t.Errorf("log.jsonl exists (%v), want the disabled plugin not run", err)
	}
}

func TestDaemonRunNow(t *testing.T) {
	s := testSettings(t)
	writePlugin(t, s, "demo", `echo requested`, `,"enabled":false`)
	var cleared bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/search"):
			writeJSON(t, w, `{"data":[{"id":"o1","name":"demo","properties":{"plugin_enabled":false,"plugin_run_now":true}}],"has_more":false}`)
		case r.Method == http.MethodPatch && strings.HasSuffix(r.URL.Path, "/objects/o1"):
			var body struct {
				Ops []struct {
					Set map[string]any `json:"set"`
				} `json:"ops"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode patch: %v", err)
			}
			for _, op := range body.Ops {
				if v, ok := op.Set["plugin_run_now"]; ok && v == false {
					cleared = true
				}
			}
			writeJSON(t, w, `{}`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	setPublishConfig(t, s, srv.URL, "")

	if err := execute(t, "--once"); err != nil {
		t.Fatalf("Execute(--once) error = %v, want nil", err)
	}
	if !cleared {
		t.Error("run_now was not cleared after the requested run")
	}
	b, err := os.ReadFile(filepath.Join(s.StateDir, "log.jsonl"))
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	if !strings.Contains(string(b), "requested") {
		t.Errorf("log = %s, want the run_now plugin output", b)
	}
	manifest, err := os.ReadFile(filepath.Join(s.PluginsDir, "demo.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(manifest), `"enabled":false`) {
		t.Errorf("manifest = %s, want enabled false kept", manifest)
	}
}

func TestDaemonPublishReadErrorStillRuns(t *testing.T) {
	s := testSettings(t)
	writePlugin(t, s, "demo", `echo local`, "")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	setPublishConfig(t, s, srv.URL, "")

	if err := execute(t, "--once"); err != nil {
		t.Fatalf("Execute(--once) error = %v, want nil when publishing is unreachable", err)
	}
	if _, err := os.Stat(filepath.Join(s.StateDir, "log.jsonl")); err != nil {
		t.Errorf("log.jsonl missing: %v, want the plugin to run anyway", err)
	}
}

func TestDaemonPublisherConfigErrorStillRuns(t *testing.T) {
	s := testSettings(t)
	writePlugin(t, s, "demo", `echo local`, "")
	cfg := `{"api_url":"http://127.0.0.1:1","key_file":"` + filepath.Join(t.TempDir(), "missing") + `","publish":{"space_id":"ps"}}`
	if err := os.WriteFile(s.ConfigPath, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := execute(t, "--once"); err != nil {
		t.Fatalf("Execute(--once) error = %v, want nil despite the publisher error", err)
	}
	if _, err := os.Stat(filepath.Join(s.StateDir, "log.jsonl")); err != nil {
		t.Errorf("log.jsonl missing: %v, want the plugin to run anyway", err)
	}
}

func TestDaemonEnabledWriteBackError(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores file permissions")
	}
	s := testSettings(t)
	writePlugin(t, s, "demo", `echo local`, "")
	manifestPath := filepath.Join(s.PluginsDir, "demo.json")
	if err := os.Chmod(manifestPath, 0o400); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(manifestPath, 0o644) })
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/search"):
			writeJSON(t, w, `{"data":[{"id":"o1","name":"demo","properties":{"plugin_enabled":false,"plugin_run_now":false}}],"has_more":false}`)
		case r.Method == http.MethodPatch:
			writeJSON(t, w, `{}`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	setPublishConfig(t, s, srv.URL, "")

	if err := execute(t, "--once"); err != nil {
		t.Fatalf("Execute(--once) error = %v, want nil when the manifest cannot be written", err)
	}
	if _, err := os.Stat(filepath.Join(s.StateDir, "log.jsonl")); err != nil {
		t.Errorf("log.jsonl missing: %v, want the plugin to stay enabled and run", err)
	}
}
