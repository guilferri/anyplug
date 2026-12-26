package setup

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"anyplug/internal/config"
	"anyplug/internal/manager"
	"anyplug/internal/publish"
)

type fakeAPI struct {
	t          *testing.T
	spaces     []map[string]any
	props      map[string]bool
	types      map[string]bool
	typeFields []string
	fail       string
	created    map[string]int
}

func newFake(t *testing.T) *fakeAPI {
	return &fakeAPI{t: t, props: map[string]bool{}, types: map[string]bool{}, created: map[string]int{}}
}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	key := r.Method + " " + r.URL.Path
	if f.fail != "" && strings.Contains(key, f.fail) {
		w.WriteHeader(http.StatusInternalServerError)
		f.write(w, `{}`)
		return
	}
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/v2/spaces":
		data, _ := json.Marshal(map[string]any{"data": f.spaces, "has_more": false})
		f.write(w, string(data))
	case r.Method == http.MethodPost && r.URL.Path == "/v2/spaces":
		f.created["create space"]++
		f.write(w, `{"id":"sp-new"}`)
	case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/properties"):
		var data []map[string]string
		for k := range f.props {
			data = append(data, map[string]string{"key": k})
		}
		b, _ := json.Marshal(map[string]any{"data": data, "has_more": false})
		f.write(w, string(b))
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/properties"):
		var p struct {
			Key string `json:"key"`
		}
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			f.t.Errorf("decode property: %v", err)
		}
		f.created["create property"]++
		f.props[p.Key] = true
		f.write(w, `{"key":"`+p.Key+`"}`)
	case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/types/"):
		asked := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		if !f.types[asked] {
			w.WriteHeader(http.StatusNotFound)
			f.write(w, `{"code":"not_found","message":"no such type"}`)
			return
		}
		propsJSON, _ := json.Marshal(f.propList())
		f.write(w, `{"blocks":[{"type":"dataview","properties":`+string(propsJSON)+`}]}`)
	case r.Method == http.MethodPatch && strings.Contains(r.URL.Path, "/types/"):
		var body struct {
			Ops []struct {
				Property string `json:"property"`
			} `json:"ops"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			f.t.Errorf("decode type patch: %v", err)
		}
		f.created["add type fields"]++
		for _, op := range body.Ops {
			f.typeFields = append(f.typeFields, op.Property)
		}
		f.write(w, `{}`)
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/types"):
		f.created["create type"]++
		f.types["plugin"] = true
		f.typeFields = append(append([]string{}, publishSchemaKeys()...), "description")
		f.write(w, `{"key":"plugin"}`)
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/queries"):
		f.created["create query"]++
		f.write(w, `{"id":"q1"}`)
	case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/queries/q1/views"):
		f.write(w, `{"data":[{"id":"v1"}]}`)
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/objects"):
		f.created["create page"]++
		f.write(w, `{"id":"page1"}`)
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/widgets"):
		f.created["create widget"]++
		f.write(w, `{"id":"w1"}`)
	default:
		f.t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
		f.write(w, `{}`)
	}
}

// propList renders the type's field list as the type document does.
func (f *fakeAPI) propList() []map[string]string {
	out := make([]map[string]string, 0, len(f.typeFields))
	for _, k := range f.typeFields {
		out = append(out, map[string]string{"property": k})
	}
	return out
}

// completeType marks the type as present with every schema field.
func (f *fakeAPI) completeType() {
	f.types["plugin"] = true
	f.typeFields = append(append([]string{}, publishSchemaKeys()...), "description")
}

func (f *fakeAPI) write(w http.ResponseWriter, body string) {
	if _, err := io.WriteString(w, body); err != nil {
		f.t.Errorf("write response: %v", err)
	}
}

func writeConfig(t *testing.T, srvURL string, publish map[string]any) string {
	t.Helper()
	dir := t.TempDir()
	cfg := map[string]any{"api_url": srvURL, "api_key": "k"}
	if publish != nil {
		cfg["publish"] = publish
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ANYTYPE_API_URL", "")
	t.Setenv("ANYTYPE_SPACE_ID", "")
	manager.Active = manager.Settings{ConfigPath: path}
	return path
}

func readConfig(t *testing.T, path string) *config.Config {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var c config.Config
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	return &c
}

func TestInitFreshSpace(t *testing.T) {
	f := newFake(t)
	srv := httptest.NewServer(f)
	defer srv.Close()
	path := writeConfig(t, srv.URL, nil)

	var out bytes.Buffer
	if err := run(context.Background(), "", "AnyPlug", &out); err != nil {
		t.Fatalf("run() error = %v", err)
	}
	if f.created["create space"] != 1 || f.created["create property"] != len(publishSchemaKeys()) || f.created["create type"] != 1 ||
		f.created["create query"] != 1 || f.created["create page"] != 1 || f.created["create widget"] != 1 {
		t.Errorf("created = %v, want 1 space, 11 properties, 1 type, 1 query, 1 page, 1 widget", f.created)
	}
	c := readConfig(t, path)
	if c.Publish == nil || c.Publish.SpaceID != "sp-new" || c.Publish.TypeKey != "plugin" || c.Publish.QueryID != "q1" ||
		c.Publish.ViewID != "v1" || c.Publish.PageID != "page1" || c.Publish.WidgetID != "w1" {
		t.Errorf("config.publish = %+v, want sp-new/plugin/q1/v1/page1/w1", c.Publish)
	}
	if !strings.Contains(out.String(), "AnyPlug space sp-new ready") {
		t.Errorf("output = %q, want ready line", out.String())
	}
}

func TestInitIdempotent(t *testing.T) {
	f := newFake(t)
	f.spaces = []map[string]any{{"id": "sp1", "name": "AnyPlug"}}
	for _, p := range publishSchemaKeys() {
		f.props[p] = true
	}
	f.completeType()
	srv := httptest.NewServer(f)
	defer srv.Close()
	path := writeConfig(t, srv.URL, map[string]any{
		"space_id": "sp1", "type_key": "plugin", "query_id": "q1", "view_id": "v1", "page_id": "page1", "widget_id": "w1",
	})

	var out bytes.Buffer
	if err := run(context.Background(), "", "AnyPlug", &out); err != nil {
		t.Fatalf("run() error = %v", err)
	}
	for _, k := range []string{"create space", "create property", "create type", "add type fields", "create query", "create page", "create widget"} {
		if f.created[k] != 0 {
			t.Errorf("created[%s] = %d, want 0 on an already-complete space", k, f.created[k])
		}
	}
	c := readConfig(t, path)
	if c.Publish.SpaceID != "sp1" || c.Publish.WidgetID != "w1" {
		t.Errorf("config.publish = %+v, want unchanged ids", c.Publish)
	}
}

func TestInitFindsSpaceByName(t *testing.T) {
	f := newFake(t)
	f.spaces = []map[string]any{{"id": "abc", "name": "anyplug"}}
	for _, p := range publishSchemaKeys() {
		f.props[p] = true
	}
	f.completeType()
	srv := httptest.NewServer(f)
	defer srv.Close()
	path := writeConfig(t, srv.URL, nil)

	var out bytes.Buffer
	if err := run(context.Background(), "", "AnyPlug", &out); err != nil {
		t.Fatalf("run() error = %v", err)
	}
	if f.created["create space"] != 0 {
		t.Errorf("create space = %d, want 0 when a space named AnyPlug exists", f.created["create space"])
	}
	if c := readConfig(t, path); c.Publish.SpaceID != "abc" {
		t.Errorf("publish.space_id = %q, want abc", c.Publish.SpaceID)
	}
}

func TestInitUsesSpaceFlag(t *testing.T) {
	f := newFake(t)
	for _, p := range publishSchemaKeys() {
		f.props[p] = true
	}
	f.completeType()
	srv := httptest.NewServer(f)
	defer srv.Close()
	path := writeConfig(t, srv.URL, nil)

	var out bytes.Buffer
	if err := run(context.Background(), "given-space", "AnyPlug", &out); err != nil {
		t.Fatalf("run() error = %v", err)
	}
	if c := readConfig(t, path); c.Publish.SpaceID != "given-space" {
		t.Errorf("publish.space_id = %q, want given-space", c.Publish.SpaceID)
	}
	if f.created["create space"] != 0 {
		t.Errorf("create space = %d, want 0 with --space", f.created["create space"])
	}
}

func TestInitAddsMissingTypeFields(t *testing.T) {
	f := newFake(t)
	for _, p := range publishSchemaKeys() {
		f.props[p] = true
	}
	f.types["plugin"] = true
	f.typeFields = []string{"name", "plugin_enabled", "plugin_every"} // an older schema
	srv := httptest.NewServer(f)
	defer srv.Close()
	writeConfig(t, srv.URL, map[string]any{
		"space_id": "sp1", "query_id": "q1", "view_id": "v1", "page_id": "page1", "widget_id": "w1",
	})

	var out bytes.Buffer
	if err := run(context.Background(), "", "AnyPlug", &out); err != nil {
		t.Fatalf("run() error = %v", err)
	}
	if f.created["add type fields"] != 1 {
		t.Fatalf("add type fields calls = %d, want 1", f.created["add type fields"])
	}
	have := map[string]bool{}
	for _, k := range f.typeFields {
		have[k] = true
	}
	for _, k := range publishSchemaKeys() {
		if !have[k] {
			t.Errorf("type fields missing %s after init", k)
		}
	}
	if !have["description"] {
		t.Error("type fields missing description after init")
	}
	if !strings.Contains(out.String(), "type fields added:") {
		t.Errorf("output = %q, want the type fields added count", out.String())
	}
}

func TestInitErrors(t *testing.T) {
	cases := []struct {
		name    string
		fail    string
		wantErr string
		publish map[string]any
	}{
		{"list spaces", "GET /v2/spaces", "list spaces", nil},
		{"create space", "POST /v2/spaces", "create space", nil},
		{"list properties", "GET /v2/spaces/sp-new/properties", "properties", nil},
		{"create property", "POST /v2/spaces/sp-new/properties", "create property", nil},
		{"get type", "GET /v2/spaces/sp-new/types/plugin", "type", nil},
		{"create type", "POST /v2/spaces/sp-new/types", "create type", nil},
		{"create query", "POST /v2/spaces/sp-new/queries", "create query", nil},
		{"create page", "POST /v2/spaces/sp-new/objects", "create page", nil},
		{"create widget", "POST /v2/spaces/sp-new/widgets", "create widget", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFake(t)
			f.fail = c.fail
			srv := httptest.NewServer(f)
			defer srv.Close()
			writeConfig(t, srv.URL, c.publish)

			var out bytes.Buffer
			err := run(context.Background(), "", "AnyPlug", &out)
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Errorf("run() error = %v, want it to mention %q", err, c.wantErr)
			}
		})
	}
}

func TestInitAddTypePropertiesError(t *testing.T) {
	f := newFake(t)
	for _, p := range publishSchemaKeys() {
		f.props[p] = true
	}
	f.types["plugin"] = true
	f.typeFields = []string{"name"}
	f.fail = "PATCH /v2/spaces/sp-new/types"
	srv := httptest.NewServer(f)
	defer srv.Close()
	writeConfig(t, srv.URL, nil)

	var out bytes.Buffer
	err := run(context.Background(), "", "AnyPlug", &out)
	if err == nil || !strings.Contains(err.Error(), "add type properties") {
		t.Errorf("run() error = %v, want add type properties error", err)
	}
}

func TestInitConfigErrors(t *testing.T) {
	t.Run("bad config", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "config.json")
		if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
			t.Fatal(err)
		}
		manager.Active = manager.Settings{ConfigPath: path}
		var out bytes.Buffer
		if err := run(context.Background(), "", "AnyPlug", &out); err == nil || !strings.Contains(err.Error(), "config:") {
			t.Errorf("run() error = %v, want config error", err)
		}
	})
	t.Run("no api key", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "config.json")
		if err := os.WriteFile(path, []byte(`{}`), 0o600); err != nil {
			t.Fatal(err)
		}
		manager.Active = manager.Settings{ConfigPath: path}
		var out bytes.Buffer
		if err := run(context.Background(), "", "AnyPlug", &out); err == nil || !strings.Contains(err.Error(), "no API key") {
			t.Errorf("run() error = %v, want no API key", err)
		}
	})
	t.Run("unreadable key file", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "config.json")
		cfg := `{"key_file":"` + filepath.Join(dir, "missing") + `"}`
		if err := os.WriteFile(path, []byte(cfg), 0o600); err != nil {
			t.Fatal(err)
		}
		manager.Active = manager.Settings{ConfigPath: path}
		var out bytes.Buffer
		if err := run(context.Background(), "", "AnyPlug", &out); err == nil || !strings.Contains(err.Error(), "api key") {
			t.Errorf("run() error = %v, want api key error", err)
		}
	})
	t.Run("save config", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root ignores file permissions")
		}
		f := newFake(t)
		for _, p := range publishSchemaKeys() {
			f.props[p] = true
		}
		f.types["plugin"] = true
		srv := httptest.NewServer(f)
		defer srv.Close()
		path := writeConfig(t, srv.URL, map[string]any{"space_id": "sp1", "query_id": "q1", "view_id": "v1", "page_id": "p1", "widget_id": "w1"})
		if err := os.Chmod(path, 0o400); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(path, 0o600) })

		var out bytes.Buffer
		if err := run(context.Background(), "", "AnyPlug", &out); err == nil || !strings.Contains(err.Error(), "save config") {
			t.Errorf("run() error = %v, want save config error", err)
		}
	})
}

// publishSchemaKeys lists the property keys the AnyPlug schema needs.
func publishSchemaKeys() []string {
	keys := make([]string, 0, len(publish.Schema))
	for _, p := range publish.Schema {
		keys = append(keys, p.Key)
	}
	return keys
}
