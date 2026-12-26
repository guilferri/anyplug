package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const searchBody = `{"data":[{"id":"t1","name":"Lavar Roupas","properties":{"recurrent":true,"done":true,"status":["Done"],"due_date":"2024-04-21T03:00:00Z","recur_interval":["Week(s)"]}}],"has_more":false}`

// isolateConfig points the config lookup at an empty temp directory and clears
// the ambient ANYTYPE_* variables.
func isolateConfig(t *testing.T) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("ANYTYPE_API_URL", "")
	t.Setenv("ANYTYPE_SPACE_ID", "")
	t.Setenv("ANYTYPE_API_KEY", "")
	t.Setenv("ANYTYPE_API_KEY_FILE", "")
}

type apiStub struct {
	t           *testing.T
	search      string
	patchStatus int
	patches     []map[string]any
}

func (a *apiStub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.t.Helper()
	if strings.HasSuffix(r.URL.Path, "/search") {
		a.writeBody(w, a.search)
		return
	}
	if r.Method == http.MethodPatch {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			a.t.Errorf("decode patch body: %v", err)
		}
		a.patches = append(a.patches, body)
		if a.patchStatus != 0 {
			w.WriteHeader(a.patchStatus)
			a.writeBody(w, `{"code":"boom","message":"patch failed"}`)
			return
		}
		a.writeBody(w, `{}`)
		return
	}
	a.t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
	w.WriteHeader(http.StatusNotFound)
}

func (a *apiStub) writeBody(w http.ResponseWriter, body string) {
	a.t.Helper()
	if _, err := io.WriteString(w, body); err != nil {
		a.t.Errorf("write response: %v", err)
	}
}

func TestSummaryLine(t *testing.T) {
	cases := []struct {
		name   string
		toRoll int
		failed int
		dry    bool
		want   string
	}{
		{"nothing to roll", 0, 0, false, "nothing to roll"},
		{"nothing to roll dry", 0, 0, true, "nothing to roll"},
		{"dry-run preview", 2, 0, true, "would roll 2 task(s)"},
		{"rolled", 2, 0, false, "rolled 2 task(s)"},
		{"rolled with a failure", 2, 1, false, "rolled 1 task(s)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := summaryLine(c.toRoll, c.failed, c.dry); got != c.want {
				t.Errorf("summaryLine(%d, %d, %v) = %q, want %q", c.toRoll, c.failed, c.dry, got, c.want)
			}
		})
	}
}

func TestFirstNonEmpty(t *testing.T) {
	if got, want := firstNonEmpty("", "  ", "x", "y"), "x"; got != want {
		t.Errorf("firstNonEmpty(\"\", \"  \", \"x\", \"y\") = %q, want %q", got, want)
	}
	if got := firstNonEmpty("", " "); got != "" {
		t.Errorf("firstNonEmpty(\"\", \" \") = %q, want empty", got)
	}
}

func TestFmtDate(t *testing.T) {
	if got := fmtDate(nil); got != "—" {
		t.Errorf("fmtDate(nil) = %q, want %q", got, "—")
	}
	d := time.Date(2026, 1, 2, 15, 0, 0, 0, time.Local)
	if got := fmtDate(&d); got != "2026-01-02" {
		t.Errorf("fmtDate(%v) = %q, want %q", d, got, "2026-01-02")
	}
}

func TestParseFlags(t *testing.T) {
	var stderr bytes.Buffer
	o, err := parseFlags([]string{"--dry-run", "--quiet", "--space", "sp", "--key", "k", "--type", "note", "--url", "http://x", "--key-file", "/kf"}, &stderr)
	if err != nil {
		t.Fatalf("parseFlags() error = %v", err)
	}
	want := options{dryRun: true, quiet: true, url: "http://x", space: "sp", key: "k", keyFile: "/kf", typeKey: "note"}
	if o != want {
		t.Errorf("parseFlags() = %+v, want %+v", o, want)
	}
	if _, err := parseFlags([]string{"--nope"}, &stderr); err == nil {
		t.Error("parseFlags(--nope) error = nil, want flag error")
	}
}

func TestRunConfigPathError(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", "")
	var out, errOut bytes.Buffer
	if err := run(nil, &out, &errOut); err == nil || !strings.Contains(err.Error(), "config path") {
		t.Fatalf("run() error = %v, want config path error", err)
	}
}

func TestRunConfigError(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "anyplug"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "anyplug", "config.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", dir)
	var out, errOut bytes.Buffer
	if err := run(nil, &out, &errOut); err == nil || !strings.Contains(err.Error(), "config:") {
		t.Fatalf("run() error = %v, want config parse error", err)
	}
}

func TestRunValidationErrors(t *testing.T) {
	t.Run("missing space", func(t *testing.T) {
		isolateConfig(t)
		var out, errOut bytes.Buffer
		if err := run([]string{"--key", "k"}, &out, &errOut); err == nil || !strings.Contains(err.Error(), "no space id") {
			t.Fatalf("run() error = %v, want no space id", err)
		}
	})
	t.Run("missing key", func(t *testing.T) {
		isolateConfig(t)
		var out, errOut bytes.Buffer
		if err := run([]string{"--space", "sp"}, &out, &errOut); err == nil || !strings.Contains(err.Error(), "no API key") {
			t.Fatalf("run() error = %v, want no API key", err)
		}
	})
	t.Run("unreadable key file", func(t *testing.T) {
		isolateConfig(t)
		var out, errOut bytes.Buffer
		if err := run([]string{"--space", "sp", "--key-file", filepath.Join(t.TempDir(), "missing")}, &out, &errOut); err == nil || !strings.Contains(err.Error(), "read key file") {
			t.Fatalf("run() error = %v, want read key file", err)
		}
	})
	t.Run("config key file unreadable", func(t *testing.T) {
		isolateConfig(t)
		cfgDir := filepath.Join(t.TempDir(), "anyplug")
		if err := os.MkdirAll(cfgDir, 0o755); err != nil {
			t.Fatal(err)
		}
		cfg := `{"space_id":"sp","key_file":"` + filepath.Join(t.TempDir(), "missing") + `"}`
		if err := os.WriteFile(filepath.Join(cfgDir, "config.json"), []byte(cfg), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Setenv("XDG_CONFIG_HOME", filepath.Dir(cfgDir))
		var out, errOut bytes.Buffer
		if err := run(nil, &out, &errOut); err == nil || !strings.Contains(err.Error(), "read key file") {
			t.Fatalf("run() error = %v, want read key file error", err)
		}
	})
}

func TestRunSearchError(t *testing.T) {
	isolateConfig(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		if _, err := io.WriteString(w, `{"code":"boom","message":"boom"}`); err != nil {
			t.Errorf("write response: %v", err)
		}
	}))
	defer srv.Close()

	var out, errOut bytes.Buffer
	err := run([]string{"--dry-run", "--url", srv.URL, "--space", "sp", "--key", "k"}, &out, &errOut)
	if err == nil || !strings.Contains(err.Error(), "search tasks") {
		t.Fatalf("run() error = %v, want search tasks error", err)
	}
}

func TestRunDryRun(t *testing.T) {
	isolateConfig(t)
	stub := &apiStub{t: t, search: searchBody}
	srv := httptest.NewServer(stub)
	defer srv.Close()

	var out, errOut bytes.Buffer
	if err := run([]string{"--dry-run", "--url", srv.URL, "--space", "sp", "--key", "k"}, &out, &errOut); err != nil {
		t.Fatalf("run() error = %v, want nil", err)
	}
	if !strings.Contains(out.String(), "would roll") || !strings.Contains(out.String(), "would roll 1 task(s)") {
		t.Errorf("stdout = %q, want dry-run preview and summary", out.String())
	}
	if len(stub.patches) != 0 {
		t.Errorf("patches = %d, want 0 in dry-run", len(stub.patches))
	}
}

func TestRunQuietDryRun(t *testing.T) {
	isolateConfig(t)
	stub := &apiStub{t: t, search: searchBody}
	srv := httptest.NewServer(stub)
	defer srv.Close()

	var out, errOut bytes.Buffer
	if err := run([]string{"--dry-run", "--quiet", "--url", srv.URL, "--space", "sp", "--key", "k"}, &out, &errOut); err != nil {
		t.Fatalf("run() error = %v, want nil", err)
	}
	if got, want := strings.TrimSpace(out.String()), "would roll 1 task(s)"; got != want {
		t.Errorf("stdout = %q, want only the summary %q", got, want)
	}
}

func TestRunRolls(t *testing.T) {
	isolateConfig(t)
	stub := &apiStub{t: t, search: searchBody}
	srv := httptest.NewServer(stub)
	defer srv.Close()

	var out, errOut bytes.Buffer
	if err := run([]string{"--url", srv.URL, "--space", "sp", "--key", "k"}, &out, &errOut); err != nil {
		t.Fatalf("run() error = %v, want nil", err)
	}
	if !strings.Contains(out.String(), "rolled 1 task(s)") || !strings.Contains(out.String(), "  rolled  ") {
		t.Errorf("stdout = %q, want rolled line and summary", out.String())
	}
	if len(stub.patches) != 1 {
		t.Fatalf("patches = %d, want 1", len(stub.patches))
	}
	ops, _ := stub.patches[0]["ops"].([]any)
	if len(ops) != 1 {
		t.Fatalf("ops = %v, want one op", stub.patches[0]["ops"])
	}
	op, _ := ops[0].(map[string]any)
	set, _ := op["set"].(map[string]any)
	if op["op"] != "set_properties" || set["status"] != "To Do" || set["done"] != false || set["due_date"] == "" || set["next_due_date"] == "" {
		t.Errorf("patch body = %+v, want set_properties To Do/false/new dates", stub.patches[0])
	}
}

func TestRunFromConfigKeyFile(t *testing.T) {
	isolateConfig(t)
	stub := &apiStub{t: t, search: searchBody}
	srv := httptest.NewServer(stub)
	defer srv.Close()

	keyFile := filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(keyFile, []byte("secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfgDir := filepath.Join(t.TempDir(), "anyplug")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := `{"api_url":"` + srv.URL + `","space_id":"sp","key_file":"` + keyFile + `"}`
	if err := os.WriteFile(filepath.Join(cfgDir, "config.json"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", filepath.Dir(cfgDir))

	var out, errOut bytes.Buffer
	if err := run([]string{"--dry-run"}, &out, &errOut); err != nil {
		t.Fatalf("run() error = %v, want nil", err)
	}
	if !strings.Contains(out.String(), "would roll 1 task(s)") {
		t.Errorf("stdout = %q, want dry-run summary", out.String())
	}
}

func TestRunFromConfigAPIKey(t *testing.T) {
	isolateConfig(t)
	stub := &apiStub{t: t, search: searchBody}
	srv := httptest.NewServer(stub)
	defer srv.Close()

	cfgDir := filepath.Join(t.TempDir(), "anyplug")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := `{"space_id":"sp","api_key":"secret"}`
	if err := os.WriteFile(filepath.Join(cfgDir, "config.json"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", filepath.Dir(cfgDir))

	var out, errOut bytes.Buffer
	if err := run([]string{"--dry-run", "--url", srv.URL}, &out, &errOut); err != nil {
		t.Fatalf("run() error = %v, want nil", err)
	}
	if !strings.Contains(out.String(), "would roll 1 task(s)") {
		t.Errorf("stdout = %q, want dry-run summary", out.String())
	}
}

func TestRunPatchFailure(t *testing.T) {
	isolateConfig(t)
	stub := &apiStub{t: t, search: searchBody, patchStatus: http.StatusInternalServerError}
	srv := httptest.NewServer(stub)
	defer srv.Close()

	var out, errOut bytes.Buffer
	err := run([]string{"--url", srv.URL, "--space", "sp", "--key", "k"}, &out, &errOut)
	if err == nil || !strings.Contains(err.Error(), "1 task(s) failed") {
		t.Fatalf("run() error = %v, want failed-tasks error", err)
	}
	if !strings.Contains(errOut.String(), "FAILED") {
		t.Errorf("stderr = %q, want a FAILED line", errOut.String())
	}
	if !strings.Contains(out.String(), "rolled 0 task(s)") {
		t.Errorf("stdout = %q, want rolled 0 summary", out.String())
	}
}

func TestRunNotDone(t *testing.T) {
	isolateConfig(t)
	body := `{"data":[{"id":"t1","name":"Limpar banheiro","properties":{"recurrent":true,"done":false,"status":["To Do"],"due_date":"2024-04-15T03:00:00Z","recur_interval":["Week(s)"]}}],"has_more":false}`
	stub := &apiStub{t: t, search: body}
	srv := httptest.NewServer(stub)
	defer srv.Close()

	var out, errOut bytes.Buffer
	if err := run([]string{"--url", srv.URL, "--space", "sp", "--key", "k"}, &out, &errOut); err != nil {
		t.Fatalf("run() error = %v, want nil", err)
	}
	if !strings.Contains(out.String(), "skip") || !strings.Contains(out.String(), "nothing to roll") {
		t.Errorf("stdout = %q, want skip line and nothing-to-roll summary", out.String())
	}
	if len(stub.patches) != 0 {
		t.Errorf("patches = %d, want 0 for a task not done", len(stub.patches))
	}
}
