package anclient

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSearchTasksPagination(t *testing.T) {
	var requests int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.Method != http.MethodPost || r.URL.Path != "/v2/spaces/sp1/search" {
			t.Errorf("request = %s %s, want POST /v2/spaces/sp1/search", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer k" {
			t.Errorf("Authorization = %q, want %q", got, "Bearer k")
		}
		if got := r.Header.Get("Anytype-Version"); got != APIVersion {
			t.Errorf("Anytype-Version = %q, want %q", got, APIVersion)
		}
		if r.URL.Query().Get("offset") == "0" {
			writeBody(t, w, `{"data":[{"id":"a","name":"A","properties":{"recurrent":true,"status":["To Do"],"due_date":"2024-04-21T03:00:00Z","recur_interval":["Week(s)"]}}],"has_more":true}`)
			return
		}
		writeBody(t, w, `{"data":[{"id":"b","name":"B","properties":{"done":true,"status":["Done"]}}],"has_more":false}`)
	}))
	defer srv.Close()

	tasks, err := New(srv.URL, "k", "sp1").SearchTasks(context.Background(), "task")
	if err != nil {
		t.Fatalf("SearchTasks() error = %v, want nil", err)
	}
	if len(tasks) != 2 {
		t.Fatalf("SearchTasks() returned %d tasks, want 2", len(tasks))
	}
	a := tasks[0]
	if a.ID != "a" || a.Name != "A" || !a.Recurrent || a.Status != "To Do" || a.DueDate == nil || len(a.RecurInterval) != 1 || a.RecurInterval[0] != "Week(s)" {
		t.Errorf("task[0] = %+v, want recurrent task A with due date and weekly interval", a)
	}
	if wants := time.Date(2024, 4, 21, 3, 0, 0, 0, time.UTC); a.DueDate == nil || !a.DueDate.Equal(wants) {
		t.Errorf("task[0].DueDate = %v, want %v", a.DueDate, wants)
	}
	b := tasks[1]
	if b.ID != "b" || !b.Done || b.Status != "Done" || b.DueDate != nil {
		t.Errorf("task[1] = %+v, want done task B", b)
	}
	if requests != 2 {
		t.Errorf("requests = %d, want 2 pages", requests)
	}
}

func TestSetPropertiesBody(t *testing.T) {
	var got struct {
		Ops []struct {
			Op  string         `json:"op"`
			Set map[string]any `json:"set"`
		} `json:"ops"`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/v2/spaces/sp1/objects/obj1" {
			t.Errorf("request = %s %s, want PATCH /v2/spaces/sp1/objects/obj1", r.Method, r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode body: %v", err)
		}
		writeBody(t, w, `{}`)
	}))
	defer srv.Close()

	if err := New(srv.URL, "k", "sp1").SetProperties(context.Background(), "obj1", map[string]any{"done": false}); err != nil {
		t.Fatalf("SetProperties() error = %v", err)
	}
	if len(got.Ops) != 1 || got.Ops[0].Op != "set_properties" || got.Ops[0].Set["done"] != false {
		t.Errorf("body = %+v, want one set_properties op setting done=false", got)
	}
}

func TestNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		writeBody(t, w, `{"code":"not_found","message":"no such object"}`)
	}))
	defer srv.Close()

	err := New(srv.URL, "k", "sp1").SetProperties(context.Background(), "obj1", map[string]any{})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusNotFound || apiErr.Code != "not_found" {
		t.Fatalf("error = %v, want *APIError with status 404 and code not_found", err)
	}
	if got, want := apiErr.Error(), "request failed with status 404 (not_found): no such object"; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
}

func writeBody(t *testing.T, w http.ResponseWriter, body string) {
	t.Helper()
	if _, err := io.WriteString(w, body); err != nil {
		t.Errorf("write response: %v", err)
	}
}
