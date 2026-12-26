package publish

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"anyplug/internal/anclient"
	"anyplug/internal/config"
	"anyplug/internal/manifest"
	"anyplug/internal/state"
)

func writeBody(t *testing.T, w http.ResponseWriter, body string) {
	t.Helper()
	if _, err := io.WriteString(w, body); err != nil {
		t.Errorf("write response: %v", err)
	}
}

func testClient(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return New(anclient.New(srv.URL, "k", "sp"), &config.Publish{})
}

func TestNewTypeKey(t *testing.T) {
	if got := New(anclient.New("", "k", "sp"), &config.Publish{}).TypeKey; got != TypeKey {
		t.Errorf("New(empty).TypeKey = %q, want %q", got, TypeKey)
	}
	if got := New(anclient.New("", "k", "sp"), &config.Publish{TypeKey: "custom"}).TypeKey; got != "custom" {
		t.Errorf("New(custom).TypeKey = %q, want %q", got, "custom")
	}
}

func TestRead(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || !strings.HasSuffix(r.URL.Path, "/search") {
			t.Errorf("request = %s %s, want POST search", r.Method, r.URL.Path)
		}
		var body struct {
			Type   string   `json:"type"`
			Fields []string `json:"fields"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		if body.Type != TypeKey {
			t.Errorf("search type = %q, want %q", body.Type, TypeKey)
		}
		writeBody(t, w, `{"data":[{"id":"o1","name":"demo","properties":{"plugin_enabled":false,"plugin_run_now":true}}],"has_more":false}`)
	})
	remote, err := c.Read(context.Background())
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	r, ok := remote["demo"]
	if !ok || r.ID != "o1" || r.Enabled || !r.RunNow {
		t.Errorf("Read() = %+v, want demo{ID:o1, Enabled:false, RunNow:true}", remote)
	}
}

func TestReadError(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusInternalServerError) })
	if _, err := c.Read(context.Background()); err == nil {
		t.Error("Read() error = nil, want API error")
	}
}

func TestPropertiesNeverRun(t *testing.T) {
	m := manifest.Manifest{
		Name: "demo", Every: "@hourly", Version: "0.1.0", Description: "does things",
		Author: "A", Homepage: "https://example.com", License: "MIT", Requires: "anyplug >= 0.1.0",
		Install: "anyplug add demo.json", HowTo: "Tick a task, mark it done.",
	}
	props := Properties(m, nil)
	if props[PropStatus] != state.StatusNever || props[PropEnabled] != true || props[PropEvery] != "@hourly" ||
		props[PropVersion] != "0.1.0" || props[PropDescription] != "does things" {
		t.Errorf("Properties() = %v, want status Never, enabled true, every/version/description mirrored", props)
	}
	for k, want := range map[string]string{
		PropAuthor: "A", PropHomepage: "https://example.com", PropLicense: "MIT",
		PropRequires: "anyplug >= 0.1.0", PropInstall: "anyplug add demo.json", PropHowTo: "Tick a task, mark it done.",
	} {
		if props[k] != want {
			t.Errorf("Properties()[%s] = %v, want %q", k, props[k], want)
		}
	}
	// Empty optional fields are omitted, not published as blank values.
	props = Properties(manifest.Manifest{Name: "demo", Every: "1h"}, nil)
	for _, k := range []string{PropAuthor, PropHomepage, PropLicense, PropRequires, PropInstall, PropHowTo, PropDescription} {
		if _, ok := props[k]; ok {
			t.Errorf("Properties() has %s for an unset field, want it omitted", k)
		}
	}
	if _, ok := props[PropLastRun]; ok {
		t.Errorf("Properties() has %s for a never-run plugin, want it absent", PropLastRun)
	}
	// A state record that exists but never ran reads the same.
	if props := Properties(m, &state.PluginState{}); props[PropStatus] != state.StatusNever {
		t.Errorf("Properties(st without run) status = %v, want Never", props[PropStatus])
	}
}

func TestPropertiesWithRun(t *testing.T) {
	last := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	m := manifest.Manifest{Name: "demo", Every: "1h"}
	st := &state.PluginState{
		LastRun:        &last,
		LastExit:       2,
		LastDurationMs: 150,
		LastMessage:    "boom",
		LastOutput:     strings.Repeat("x", 2500),
		LastStatus:     state.StatusFailed,
	}
	props := Properties(m, st)
	if props[PropStatus] != state.StatusFailed || props[PropLastExit] != 2 || props[PropDuration] != int64(150) ||
		props[PropMessage] != "boom" {
		t.Errorf("Properties() = %v, want Failed/2/150/boom", props)
	}
	if got, want := props[PropLastRun], "2026-12-26T12:00:00Z"; got != want {
		t.Errorf("last_run = %v, want %q", got, want)
	}
	if got, want := props[PropNextRun], "2026-12-26T13:00:00Z"; got != want {
		t.Errorf("next_run = %v, want %q", got, want)
	}
	if out, _ := props[PropOutput].(string); len([]rune(out)) != 2001 {
		t.Errorf("output length = %d runes, want 2000 + ellipsis", len([]rune(out)))
	}

	// A run record without status falls back to Never; an unparsable interval
	// publishes no next_run.
	st.LastStatus = ""
	m.Every = "bogus"
	props = Properties(m, st)
	if props[PropStatus] != state.StatusNever {
		t.Errorf("status without LastStatus = %v, want Never", props[PropStatus])
	}
	if _, ok := props[PropNextRun]; ok {
		t.Errorf("next_run present for an invalid interval, want absent")
	}
}

func TestPublishUpdatesByID(t *testing.T) {
	var set map[string]any
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/v2/spaces/sp/objects/o1" {
			t.Errorf("request = %s %s, want PATCH /v2/spaces/sp/objects/o1", r.Method, r.URL.Path)
		}
		var body struct {
			Ops []struct {
				Op  string         `json:"op"`
				Set map[string]any `json:"set"`
			} `json:"ops"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		if len(body.Ops) == 1 {
			set = body.Ops[0].Set
		}
		writeBody(t, w, `{}`)
	})
	id, err := c.Publish(context.Background(), "o1", manifest.Manifest{Name: "demo", Every: "1h"}, nil)
	if err != nil || id != "o1" {
		t.Fatalf("Publish(o1) = %q, %v; want o1, nil", id, err)
	}
	if set[PropStatus] != state.StatusNever {
		t.Errorf("set = %v, want status Never", set)
	}
}

func TestPublishFindsByName(t *testing.T) {
	var patched string
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost:
			writeBody(t, w, `{"data":[{"id":"o2","name":"demo"}],"has_more":false}`)
		case http.MethodPatch:
			patched = r.URL.Path
			writeBody(t, w, `{}`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	})
	id, err := c.Publish(context.Background(), "", manifest.Manifest{Name: "demo", Every: "1h"}, nil)
	if err != nil || id != "o2" {
		t.Fatalf("Publish() = %q, %v; want o2, nil", id, err)
	}
	if patched != "/v2/spaces/sp/objects/o2" {
		t.Errorf("patched = %q, want /v2/spaces/sp/objects/o2", patched)
	}
}

func TestPublishCreates(t *testing.T) {
	var created anclient.NewObject
	var creates int
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/search"):
			writeBody(t, w, `{"data":[],"has_more":false}`)
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/objects"):
			creates++
			if err := json.NewDecoder(r.Body).Decode(&created); err != nil {
				t.Errorf("decode body: %v", err)
			}
			writeBody(t, w, `{"id":"new1"}`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	})
	id, err := c.Publish(context.Background(), "", manifest.Manifest{Name: "demo", Every: "1h", Description: "d"}, nil)
	if err != nil || id != "new1" {
		t.Fatalf("Publish() = %q, %v; want new1, nil", id, err)
	}
	if creates != 1 || created.Type != TypeKey || created.Name != "demo" || created.Properties[PropStatus] != state.StatusNever {
		t.Errorf("create body = %+v (creates %d), want type plugin, name demo, status Never", created, creates)
	}
}

func TestPublishErrors(t *testing.T) {
	t.Run("update error", func(t *testing.T) {
		c := testClient(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusInternalServerError) })
		if _, err := c.Publish(context.Background(), "o1", manifest.Manifest{Name: "demo", Every: "1h"}, nil); err == nil {
			t.Error("Publish() error = nil, want API error")
		}
	})
	t.Run("search error", func(t *testing.T) {
		c := testClient(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusInternalServerError) })
		if _, err := c.Publish(context.Background(), "", manifest.Manifest{Name: "demo", Every: "1h"}, nil); err == nil {
			t.Error("Publish() error = nil, want search error")
		}
	})
	t.Run("update after find error", func(t *testing.T) {
		c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost {
				writeBody(t, w, `{"data":[{"id":"o2","name":"demo"}],"has_more":false}`)
				return
			}
			w.WriteHeader(http.StatusInternalServerError)
		})
		if _, err := c.Publish(context.Background(), "", manifest.Manifest{Name: "demo", Every: "1h"}, nil); err == nil {
			t.Error("Publish() error = nil, want update error")
		}
	})
	t.Run("create error", func(t *testing.T) {
		c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/search") {
				writeBody(t, w, `{"data":[],"has_more":false}`)
				return
			}
			w.WriteHeader(http.StatusInternalServerError)
		})
		if _, err := c.Publish(context.Background(), "", manifest.Manifest{Name: "demo", Every: "1h"}, nil); err == nil {
			t.Error("Publish() error = nil, want create error")
		}
	})
}

func TestClearRunNow(t *testing.T) {
	var set map[string]any
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Ops []struct {
				Set map[string]any `json:"set"`
			} `json:"ops"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		if len(body.Ops) == 1 {
			set = body.Ops[0].Set
		}
		writeBody(t, w, `{}`)
	})
	if err := c.ClearRunNow(context.Background(), "o1"); err != nil {
		t.Fatalf("ClearRunNow() error = %v", err)
	}
	if set[PropRunNow] != false {
		t.Errorf("set = %v, want plugin_run_now false", set)
	}
}
