package anclient

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func serve(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c := New(srv.URL, "k", "sp1")
	return c
}

func TestCreateObject(t *testing.T) {
	var got NewObject
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v2/spaces/sp1/objects" {
			t.Errorf("request = %s %s, want POST /v2/spaces/sp1/objects", r.Method, r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode body: %v", err)
		}
		writeBody(t, w, `{"id":"obj1"}`)
	})
	id, err := c.Create(context.Background(), NewObject{Type: "plugin", Name: "demo", Properties: map[string]any{"plugin_enabled": true}})
	if err != nil || id != "obj1" {
		t.Fatalf("Create() = %q, %v; want %q, nil", id, err, "obj1")
	}
	if got.Type != "plugin" || got.Name != "demo" || got.Properties["plugin_enabled"] != true {
		t.Errorf("body = %+v, want type plugin name demo and enabled true", got)
	}
}

func TestCreateObjectErrors(t *testing.T) {
	t.Run("no id", func(t *testing.T) {
		c := serve(t, func(w http.ResponseWriter, r *http.Request) { writeBody(t, w, `{}`) })
		if _, err := c.Create(context.Background(), NewObject{Type: "page"}); err == nil {
			t.Error("Create() error = nil, want no-id error")
		}
	})
	t.Run("bad json", func(t *testing.T) {
		c := serve(t, func(w http.ResponseWriter, r *http.Request) { writeBody(t, w, `{`) })
		if _, err := c.Create(context.Background(), NewObject{Type: "page"}); err == nil {
			t.Error("Create() error = nil, want decode error")
		}
	})
}

func TestListSpaces(t *testing.T) {
	var calls int
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/v2/spaces" {
			t.Errorf("path = %s, want /v2/spaces", r.URL.Path)
		}
		if r.URL.Query().Get("offset") == "0" {
			writeBody(t, w, `{"data":[{"id":"a","name":"A"}],"has_more":true}`)
			return
		}
		writeBody(t, w, `{"data":[{"id":"b","name":"B"}],"has_more":false}`)
	})
	spaces, err := c.ListSpaces(context.Background())
	if err != nil || len(spaces) != 2 || spaces[0].Name != "A" || spaces[1].ID != "b" {
		t.Fatalf("ListSpaces() = %+v, %v; want A and b", spaces, err)
	}
	if calls != 2 {
		t.Errorf("calls = %d, want 2", calls)
	}
}

func TestListSpacesErrors(t *testing.T) {
	t.Run("bad json", func(t *testing.T) {
		c := serve(t, func(w http.ResponseWriter, r *http.Request) { writeBody(t, w, `{`) })
		if _, err := c.ListSpaces(context.Background()); err == nil {
			t.Error("ListSpaces() error = nil, want decode error")
		}
	})
	t.Run("api error", func(t *testing.T) {
		c := serve(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		})
		if _, err := c.ListSpaces(context.Background()); err == nil {
			t.Error("ListSpaces() error = nil, want API error")
		}
	})
}

func TestCreateSpace(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v2/spaces" {
			t.Errorf("request = %s %s, want POST /v2/spaces", r.Method, r.URL.Path)
		}
		writeBody(t, w, `{"id":"sp9","name":"AnyPlug"}`)
	})
	id, err := c.CreateSpace(context.Background(), "AnyPlug", "desc")
	if err != nil || id != "sp9" {
		t.Fatalf("CreateSpace() = %q, %v; want sp9, nil", id, err)
	}
}

func TestCreateSpaceErrors(t *testing.T) {
	t.Run("no id", func(t *testing.T) {
		c := serve(t, func(w http.ResponseWriter, r *http.Request) { writeBody(t, w, `{}`) })
		if _, err := c.CreateSpace(context.Background(), "x", ""); err == nil {
			t.Error("CreateSpace() error = nil, want no-id error")
		}
	})
	t.Run("bad json", func(t *testing.T) {
		c := serve(t, func(w http.ResponseWriter, r *http.Request) { writeBody(t, w, `{`) })
		if _, err := c.CreateSpace(context.Background(), "x", ""); err == nil {
			t.Error("CreateSpace() error = nil, want decode error")
		}
	})
}

func TestHasProperty(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/spaces/sp1/properties" {
			t.Errorf("path = %s, want properties list", r.URL.Path)
		}
		writeBody(t, w, `{"data":[{"key":"other"},{"key":"plugin_enabled"}],"has_more":false}`)
	})
	has, err := c.HasProperty(context.Background(), "plugin_enabled")
	if err != nil || !has {
		t.Errorf("HasProperty(plugin_enabled) = %v, %v; want true, nil", has, err)
	}
	has, err = c.HasProperty(context.Background(), "nope")
	if err != nil || has {
		t.Errorf("HasProperty(nope) = %v, %v; want false, nil", has, err)
	}
}

func TestHasPropertyErrors(t *testing.T) {
	t.Run("api error", func(t *testing.T) {
		c := serve(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusUnauthorized) })
		if _, err := c.HasProperty(context.Background(), "k"); err == nil {
			t.Error("HasProperty() error = nil, want API error")
		}
	})
	t.Run("bad json", func(t *testing.T) {
		c := serve(t, func(w http.ResponseWriter, r *http.Request) { writeBody(t, w, `{`) })
		if _, err := c.HasProperty(context.Background(), "k"); err == nil {
			t.Error("HasProperty() error = nil, want decode error")
		}
	})
}

func TestCreateProperty(t *testing.T) {
	var got PropertyDef
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v2/spaces/sp1/properties" {
			t.Errorf("request = %s %s, want POST properties", r.Method, r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode body: %v", err)
		}
		writeBody(t, w, `{"key":"plugin_enabled"}`)
	})
	err := c.CreateProperty(context.Background(), PropertyDef{Key: "plugin_enabled", Name: "Enabled", Format: "checkbox"})
	if err != nil {
		t.Fatalf("CreateProperty() error = %v", err)
	}
	if got.Key != "plugin_enabled" || got.Format != "checkbox" {
		t.Errorf("body = %+v, want key plugin_enabled format checkbox", got)
	}
}

func TestHasType(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v2/spaces/sp1/types/plugin":
			writeBody(t, w, `{"id":"t1"}`)
		default:
			w.WriteHeader(http.StatusNotFound)
			writeBody(t, w, `{"code":"not_found","message":"nope"}`)
		}
	})
	has, err := c.HasType(context.Background(), "plugin")
	if err != nil || !has {
		t.Errorf("HasType(plugin) = %v, %v; want true, nil", has, err)
	}
	has, err = c.HasType(context.Background(), "missing")
	if err != nil || has {
		t.Errorf("HasType(missing) = %v, %v; want false, nil", has, err)
	}
}

func TestHasTypeError(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusInternalServerError) })
	if _, err := c.HasType(context.Background(), "plugin"); err == nil {
		t.Error("HasType() error = nil, want API error")
	}
}

func TestCreateType(t *testing.T) {
	var body map[string]any
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v2/spaces/sp1/types" {
			t.Errorf("request = %s %s, want POST types", r.Method, r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		writeBody(t, w, `{"key":"plugin"}`)
	})
	if err := c.CreateType(context.Background(), "Plugin", "plugin", "Plugins", []string{"a", "b"}); err != nil {
		t.Fatalf("CreateType() error = %v", err)
	}
	if body["api_key"] != "plugin" || body["name"] != "Plugin" || body["plural_name"] != "Plugins" {
		t.Errorf("body = %v, want api_key plugin, name Plugin, plural_name Plugins", body)
	}
	defs, _ := body["property_definitions"].([]any)
	if len(defs) != 2 {
		t.Errorf("property_definitions = %v, want 2 entries", body["property_definitions"])
	}
}

func TestCreateQuery(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v2/spaces/sp1/queries":
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode body: %v", err)
			}
			if body["type"] != "plugin" || body["name"] != "Plugins" {
				t.Errorf("body = %v, want type plugin name Plugins", body)
			}
			writeBody(t, w, `{"id":"q1"}`)
		case r.Method == http.MethodGet && r.URL.Path == "/v2/spaces/sp1/queries/q1/views":
			writeBody(t, w, `{"data":[{"id":"v1","name":"All"}]}`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	})
	q, err := c.CreateQuery(context.Background(), "Plugins", "plugin")
	if err != nil || q.ID != "q1" || q.ViewID != "v1" {
		t.Fatalf("CreateQuery() = %+v, %v; want q1/v1", q, err)
	}
}

func TestCreateQueryNoViews(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			writeBody(t, w, `{"id":"q1"}`)
			return
		}
		writeBody(t, w, `{"data":[]}`)
	})
	q, err := c.CreateQuery(context.Background(), "Plugins", "plugin")
	if err != nil || q.ID != "q1" || q.ViewID != "" {
		t.Fatalf("CreateQuery() = %+v, %v; want q1 with empty view", q, err)
	}
}

func TestCreateQueryErrors(t *testing.T) {
	t.Run("no id", func(t *testing.T) {
		c := serve(t, func(w http.ResponseWriter, r *http.Request) { writeBody(t, w, `{}`) })
		if _, err := c.CreateQuery(context.Background(), "Plugins", "plugin"); err == nil {
			t.Error("CreateQuery() error = nil, want no-id error")
		}
	})
	t.Run("bad create json", func(t *testing.T) {
		c := serve(t, func(w http.ResponseWriter, r *http.Request) { writeBody(t, w, `{`) })
		if _, err := c.CreateQuery(context.Background(), "Plugins", "plugin"); err == nil {
			t.Error("CreateQuery() error = nil, want decode error")
		}
	})
	t.Run("views request fails", func(t *testing.T) {
		c := serve(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost {
				writeBody(t, w, `{"id":"q1"}`)
				return
			}
			w.WriteHeader(http.StatusInternalServerError)
		})
		if _, err := c.CreateQuery(context.Background(), "Plugins", "plugin"); err == nil {
			t.Error("CreateQuery() error = nil, want views error")
		}
	})
	t.Run("bad views json", func(t *testing.T) {
		c := serve(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost {
				writeBody(t, w, `{"id":"q1"}`)
				return
			}
			writeBody(t, w, `{`)
		})
		if _, err := c.CreateQuery(context.Background(), "Plugins", "plugin"); err == nil {
			t.Error("CreateQuery() error = nil, want views decode error")
		}
	})
}

func TestCreateWidget(t *testing.T) {
	var body map[string]any
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v2/spaces/sp1/widgets" {
			t.Errorf("request = %s %s, want POST widgets", r.Method, r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		writeBody(t, w, `{"id":"w1"}`)
	})
	id, err := c.CreateWidget(context.Background(), "q1", "v1")
	if err != nil || id != "w1" {
		t.Fatalf("CreateWidget() = %q, %v; want w1, nil", id, err)
	}
	if body["target"] != "q1" || body["view_id"] != "v1" || body["scope"] != "space" || body["layout"] != "view" {
		t.Errorf("body = %v, want target q1 view v1 scope space layout view", body)
	}
}

func TestCreateWidgetErrors(t *testing.T) {
	t.Run("no id", func(t *testing.T) {
		c := serve(t, func(w http.ResponseWriter, r *http.Request) { writeBody(t, w, `{}`) })
		if _, err := c.CreateWidget(context.Background(), "q1", "v1"); err == nil {
			t.Error("CreateWidget() error = nil, want no-id error")
		}
	})
	t.Run("bad json", func(t *testing.T) {
		c := serve(t, func(w http.ResponseWriter, r *http.Request) { writeBody(t, w, `{`) })
		if _, err := c.CreateWidget(context.Background(), "q1", "v1"); err == nil {
			t.Error("CreateWidget() error = nil, want decode error")
		}
	})
	t.Run("api error", func(t *testing.T) {
		c := serve(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
			writeBody(t, w, "")
		})
		if _, err := c.CreateWidget(context.Background(), "q1", "v1"); err == nil || !strings.Contains(err.Error(), "400") {
			t.Errorf("CreateWidget() error = %v, want API error", err)
		}
	})
}

func TestTypePropertyKeys(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/spaces/sp1/types/plugin" {
			t.Errorf("path = %s, want type document", r.URL.Path)
		}
		writeBody(t, w, `{"blocks":[{"type":"dataview","properties":[{"property":"name"},{"property":"plugin_enabled"},{"property":""}]}]}`)
	})
	keys, err := c.TypePropertyKeys(context.Background(), "plugin")
	if err != nil || len(keys) != 2 || keys[1] != "plugin_enabled" {
		t.Fatalf("TypePropertyKeys() = %v, %v; want [name plugin_enabled]", keys, err)
	}
}

func TestTypePropertyKeysErrors(t *testing.T) {
	t.Run("api error", func(t *testing.T) {
		c := serve(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNotFound) })
		if _, err := c.TypePropertyKeys(context.Background(), "plugin"); err == nil {
			t.Error("TypePropertyKeys() error = nil, want API error")
		}
	})
	t.Run("bad json", func(t *testing.T) {
		c := serve(t, func(w http.ResponseWriter, r *http.Request) { writeBody(t, w, `{`) })
		if _, err := c.TypePropertyKeys(context.Background(), "plugin"); err == nil {
			t.Error("TypePropertyKeys() error = nil, want decode error")
		}
	})
}

func TestAddTypeProperties(t *testing.T) {
	var ops []map[string]string
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/v2/spaces/sp1/types/plugin" {
			t.Errorf("request = %s %s, want PATCH types/plugin", r.Method, r.URL.Path)
		}
		var body struct {
			Ops []map[string]string `json:"ops"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		ops = body.Ops
		writeBody(t, w, `{}`)
	})
	if err := c.AddTypeProperties(context.Background(), "plugin", []string{"plugin_install", "plugin_howto"}); err != nil {
		t.Fatalf("AddTypeProperties() error = %v", err)
	}
	if len(ops) != 2 || ops[0]["op"] != "add_property" || ops[0]["property"] != "plugin_install" {
		t.Errorf("ops = %v, want add_property plugin_install and plugin_howto", ops)
	}
}

func TestPropertyOptions(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/spaces/sp1/properties/recur_interval/options" {
			t.Errorf("path = %s, want options of recur_interval", r.URL.Path)
		}
		writeBody(t, w, `{"data":[{"name":"Week(s)"},{"name":"Month(s)"}]}`)
	})
	opts, err := c.PropertyOptions(context.Background(), "recur_interval")
	if err != nil || len(opts) != 2 || opts[0] != "Week(s)" {
		t.Fatalf("PropertyOptions() = %v, %v; want [Week(s) Month(s)]", opts, err)
	}
}

func TestPropertyOptionsErrors(t *testing.T) {
	t.Run("api error", func(t *testing.T) {
		c := serve(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNotFound) })
		if _, err := c.PropertyOptions(context.Background(), "k"); err == nil {
			t.Error("PropertyOptions() error = nil, want API error")
		}
	})
	t.Run("bad json", func(t *testing.T) {
		c := serve(t, func(w http.ResponseWriter, r *http.Request) { writeBody(t, w, `{`) })
		if _, err := c.PropertyOptions(context.Background(), "k"); err == nil {
			t.Error("PropertyOptions() error = nil, want decode error")
		}
	})
}

func TestAddMissingOptions(t *testing.T) {
	p := PropertyDef{Key: "recur_interval", Name: "Recur interval", Format: "multi_select", Options: []OptionDef{
		{Name: "Day(s)"}, {Name: "Week(s)"}, {Name: "Month(s)"}, {Name: "Year(s)"},
	}}
	t.Run("up to date", func(t *testing.T) {
		c := serve(t, func(w http.ResponseWriter, r *http.Request) {
			writeBody(t, w, `{"data":[{"name":"Day(s)"},{"name":"Week(s)"},{"name":"Month(s)"},{"name":"Year(s)"}]}`)
		})
		added, err := c.AddMissingOptions(context.Background(), "task", p)
		if err != nil || added {
			t.Errorf("AddMissingOptions() = %v, %v; want false, nil", added, err)
		}
	})
	t.Run("extends vocabulary", func(t *testing.T) {
		var query string
		var defs []map[string]any
		c := serve(t, func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/options"):
				writeBody(t, w, `{"data":[{"name":"Week(s)"}]}`)
			case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/types/task"):
				writeBody(t, w, `{"blocks":[{"properties":[{"property":"name"},{"property":"recur_interval"}]}]}`)
			case r.Method == http.MethodPatch && strings.HasSuffix(r.URL.Path, "/types/task"):
				query = r.URL.RawQuery
				var body struct {
					PropertyDefinitions []map[string]any `json:"property_definitions"`
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Errorf("decode patch: %v", err)
				}
				defs = body.PropertyDefinitions
				writeBody(t, w, `{}`)
			default:
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		})
		added, err := c.AddMissingOptions(context.Background(), "task", p)
		if err != nil || !added {
			t.Fatalf("AddMissingOptions() = %v, %v; want true, nil", added, err)
		}
		if !strings.Contains(query, "create_missing_options=true") {
			t.Errorf("query = %q, want create_missing_options=true", query)
		}
		if len(defs) != 2 || defs[0]["property"] != "name" {
			t.Fatalf("defs = %v, want name and recur_interval", defs)
		}
		opts, _ := defs[1]["options"].([]any)
		if len(opts) != 4 || defs[1]["format"] != "multi_select" {
			t.Errorf("recur_interval def = %v, want format multi_select and 4 options", defs[1])
		}
	})
	t.Run("property not a type field", func(t *testing.T) {
		c := serve(t, func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/options") {
				writeBody(t, w, `{"data":[]}`)
				return
			}
			writeBody(t, w, `{"blocks":[{"properties":[{"property":"name"}]}]}`)
		})
		if _, err := c.AddMissingOptions(context.Background(), "task", p); err == nil || !strings.Contains(err.Error(), "not a field") {
			t.Errorf("AddMissingOptions() error = %v, want not-a-field error", err)
		}
	})
	t.Run("options lookup error", func(t *testing.T) {
		c := serve(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusInternalServerError) })
		if _, err := c.AddMissingOptions(context.Background(), "task", p); err == nil {
			t.Error("AddMissingOptions() error = nil, want options error")
		}
	})
	t.Run("type fields error", func(t *testing.T) {
		c := serve(t, func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/options") {
				writeBody(t, w, `{"data":[]}`)
				return
			}
			w.WriteHeader(http.StatusInternalServerError)
		})
		if _, err := c.AddMissingOptions(context.Background(), "task", p); err == nil {
			t.Error("AddMissingOptions() error = nil, want type error")
		}
	})
	t.Run("patch error", func(t *testing.T) {
		c := serve(t, func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/options"):
				writeBody(t, w, `{"data":[]}`)
			case r.Method == http.MethodGet:
				writeBody(t, w, `{"blocks":[{"properties":[{"property":"recur_interval"}]}]}`)
			default:
				w.WriteHeader(http.StatusInternalServerError)
			}
		})
		if _, err := c.AddMissingOptions(context.Background(), "task", p); err == nil {
			t.Error("AddMissingOptions() error = nil, want patch error")
		}
	})
}
