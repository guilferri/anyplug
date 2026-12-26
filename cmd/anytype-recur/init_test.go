package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type initFake struct {
	t            *testing.T
	typeExists   bool
	typeFields   []string
	props        map[string]bool
	options      map[string][]string
	createdProps int
	patches      []map[string]any
	patchQuery   string
	fail         string
}

func newInitFake(t *testing.T) *initFake {
	return &initFake{
		t:          t,
		typeExists: true,
		typeFields: []string{"name", "status"},
		props:      map[string]bool{},
		options:    map[string][]string{},
	}
}

func (f *initFake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	key := r.Method + " " + r.URL.Path
	if f.fail != "" && strings.Contains(key, f.fail) {
		w.WriteHeader(http.StatusInternalServerError)
		f.write(w, `{"code":"boom","message":"boom"}`)
		return
	}
	switch {
	case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/types/task"):
		if !f.typeExists {
			w.WriteHeader(http.StatusNotFound)
			f.write(w, `{"code":"not_found","message":"no such type"}`)
			return
		}
		props := make([]map[string]string, 0, len(f.typeFields))
		for _, k := range f.typeFields {
			props = append(props, map[string]string{"property": k})
		}
		b, err := json.Marshal(map[string]any{"blocks": []map[string]any{{"type": "dataview", "properties": props}}})
		if err != nil {
			f.t.Errorf("marshal type: %v", err)
		}
		f.write(w, string(b))
	case r.Method == http.MethodPatch && strings.HasSuffix(r.URL.Path, "/types/task"):
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			f.t.Errorf("decode type patch: %v", err)
		}
		f.patches = append(f.patches, body)
		f.patchQuery = r.URL.RawQuery
		f.write(w, `{}`)
	case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/options"):
		parts := strings.Split(r.URL.Path, "/")
		propKey := parts[len(parts)-2]
		opts := make([]map[string]string, 0, len(f.options[propKey]))
		for _, n := range f.options[propKey] {
			opts = append(opts, map[string]string{"name": n})
		}
		b, err := json.Marshal(map[string]any{"data": opts, "has_more": false})
		if err != nil {
			f.t.Errorf("marshal options: %v", err)
		}
		f.write(w, string(b))
	case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/properties"):
		var data []map[string]string
		for k := range f.props {
			data = append(data, map[string]string{"key": k})
		}
		b, err := json.Marshal(map[string]any{"data": data, "has_more": false})
		if err != nil {
			f.t.Errorf("marshal properties: %v", err)
		}
		f.write(w, string(b))
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/properties"):
		var p struct {
			Key     string `json:"key"`
			Options []struct {
				Name string `json:"name"`
			} `json:"options"`
		}
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			f.t.Errorf("decode property: %v", err)
		}
		f.createdProps++
		f.props[p.Key] = true
		for _, o := range p.Options {
			f.options[p.Key] = append(f.options[p.Key], o.Name)
		}
		f.write(w, `{"key":"`+p.Key+`"}`)
	default:
		f.t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
		f.write(w, `{}`)
	}
}

func (f *initFake) write(w http.ResponseWriter, body string) {
	if _, err := io.WriteString(w, body); err != nil {
		f.t.Errorf("write response: %v", err)
	}
}

func runInitCmd(t *testing.T, f *initFake, args ...string) (string, string, error) {
	t.Helper()
	isolateConfig(t)
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	full := append([]string{"init", "--url", srv.URL, "--space", "sp", "--key", "k"}, args...)
	var out, errOut bytes.Buffer
	err := run(full, &out, &errOut)
	return out.String(), errOut.String(), err
}

func TestInitFreshSpace(t *testing.T) {
	f := newInitFake(t)
	out, _, err := runInitCmd(t, f)
	if err != nil {
		t.Fatalf("run(init) error = %v", err)
	}
	if f.createdProps != 3 {
		t.Errorf("createdProps = %d, want 3", f.createdProps)
	}
	for _, k := range []string{"recurrent", "recur_interval", "next_due_date"} {
		if !f.props[k] {
			t.Errorf("property %s not created", k)
		}
	}
	if got := f.options["recur_interval"]; len(got) != 4 || got[0] != "Day(s)" || got[3] != "Year(s)" {
		t.Errorf("recur_interval options = %v, want Day(s)/Week(s)/Month(s)/Year(s)", got)
	}
	if len(f.patches) != 1 {
		t.Fatalf("patches = %d, want one add-property patch", len(f.patches))
	}
	ops, _ := f.patches[0]["ops"].([]any)
	if len(ops) != 3 {
		t.Errorf("ops = %v, want 3 add_property entries", f.patches[0]["ops"])
	}
	if !strings.Contains(out, "properties created: 3, type fields added: 3, option sets extended: 0") {
		t.Errorf("output = %q, want the init summary", out)
	}
}

func TestInitAlreadyInitialized(t *testing.T) {
	f := newInitFake(t)
	f.typeFields = []string{"name", "status", "recurrent", "recur_interval", "next_due_date"}
	for _, k := range []string{"recurrent", "recur_interval", "next_due_date"} {
		f.props[k] = true
	}
	f.options["recur_interval"] = []string{"Day(s)", "Week(s)", "Month(s)", "Year(s)"}
	out, _, err := runInitCmd(t, f)
	if err != nil {
		t.Fatalf("run(init) error = %v", err)
	}
	if f.createdProps != 0 || len(f.patches) != 0 {
		t.Errorf("createdProps = %d, patches = %d; want no writes", f.createdProps, len(f.patches))
	}
	if !strings.Contains(out, "already initialized") {
		t.Errorf("output = %q, want already initialized", out)
	}
}

func TestInitAddsTypeFieldsOnly(t *testing.T) {
	f := newInitFake(t)
	f.typeFields = []string{"name"}
	for _, k := range []string{"recurrent", "recur_interval", "next_due_date"} {
		f.props[k] = true
	}
	f.options["recur_interval"] = []string{"Day(s)", "Week(s)", "Month(s)", "Year(s)"}
	out, _, err := runInitCmd(t, f)
	if err != nil {
		t.Fatalf("run(init) error = %v", err)
	}
	if len(f.patches) != 1 {
		t.Fatalf("patches = %d, want one add-property patch", len(f.patches))
	}
	raw, _ := json.Marshal(f.patches[0])
	if !strings.Contains(string(raw), "add_property") || !strings.Contains(string(raw), "next_due_date") {
		t.Errorf("patch = %s, want add_property entries", raw)
	}
	if !strings.Contains(out, "type fields added: 3") {
		t.Errorf("output = %q, want type fields added: 3", out)
	}
}

func TestInitExtendsOptions(t *testing.T) {
	f := newInitFake(t)
	f.typeFields = []string{"name", "status", "recurrent", "recur_interval", "next_due_date"}
	for _, k := range []string{"recurrent", "recur_interval", "next_due_date"} {
		f.props[k] = true
	}
	f.options["recur_interval"] = []string{"Week(s)"}
	out, _, err := runInitCmd(t, f)
	if err != nil {
		t.Fatalf("run(init) error = %v", err)
	}
	if len(f.patches) != 1 || !strings.Contains(f.patchQuery, "create_missing_options=true") {
		t.Fatalf("patches = %d, query = %q; want one patch with create_missing_options=true", len(f.patches), f.patchQuery)
	}
	defs, _ := f.patches[0]["property_definitions"].([]any)
	found := false
	for _, d := range defs {
		m, _ := d.(map[string]any)
		if m["property"] != "recur_interval" {
			continue
		}
		found = true
		opts, _ := m["options"].([]any)
		if len(opts) != 4 {
			t.Errorf("recur_interval options in patch = %v, want 4", m["options"])
		}
	}
	if !found {
		t.Errorf("patch has no recur_interval definition: %v", f.patches[0])
	}
	if !strings.Contains(out, "option sets extended: 1") {
		t.Errorf("output = %q, want option sets extended: 1", out)
	}
}

func TestInitMissingType(t *testing.T) {
	f := newInitFake(t)
	f.typeExists = false
	if _, _, err := runInitCmd(t, f); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("run(init) error = %v, want type not found", err)
	}
}

func TestInitErrors(t *testing.T) {
	cases := []struct {
		name      string
		fail      string
		setup     func(*initFake)
		wantError string
	}{
		{"type request", "GET /v2/spaces/sp/types/task", nil, "type task"},
		{"list properties", "GET /v2/spaces/sp/properties", nil, "properties"},
		{"create property", "POST /v2/spaces/sp/properties", nil, "create property"},
		{
			"add type fields",
			"PATCH /v2/spaces/sp/types/task",
			func(f *initFake) {
				f.typeFields = []string{"name"}
				for _, k := range []string{"recurrent", "recur_interval", "next_due_date"} {
					f.props[k] = true
				}
				f.options["recur_interval"] = []string{"Day(s)", "Week(s)", "Month(s)", "Year(s)"}
			},
			"add type fields",
		},
		{
			"options",
			"GET /v2/spaces/sp/properties/recur_interval/options",
			func(f *initFake) {
				f.typeFields = []string{"name", "recurrent", "recur_interval", "next_due_date"}
				for _, k := range []string{"recurrent", "recur_interval", "next_due_date"} {
					f.props[k] = true
				}
			},
			"options recur_interval",
		},
		{
			"extend options patch",
			"PATCH /v2/spaces/sp/types/task",
			func(f *initFake) {
				f.typeFields = []string{"name", "recurrent", "recur_interval", "next_due_date"}
				for _, k := range []string{"recurrent", "recur_interval", "next_due_date"} {
					f.props[k] = true
				}
				f.options["recur_interval"] = []string{"Week(s)"}
			},
			"options recur_interval",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newInitFake(t)
			f.fail = c.fail
			if c.setup != nil {
				c.setup(f)
			}
			if _, _, err := runInitCmd(t, f); err == nil || !strings.Contains(err.Error(), c.wantError) {
				t.Errorf("run(init) error = %v, want it to mention %q", err, c.wantError)
			}
		})
	}
}

func TestInitValidation(t *testing.T) {
	isolateConfig(t)
	var out, errOut bytes.Buffer
	if err := run([]string{"init", "--space", "sp"}, &out, &errOut); err == nil || !strings.Contains(err.Error(), "no API key") {
		t.Errorf("run(init) error = %v, want no API key", err)
	}
	if err := run([]string{"init", "--nope"}, &out, &errOut); err == nil {
		t.Error("run(init --nope) error = nil, want flag error")
	}
}
