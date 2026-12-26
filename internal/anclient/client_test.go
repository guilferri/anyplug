package anclient

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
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

func TestAPIErrorWithoutCode(t *testing.T) {
	e := &APIError{Status: http.StatusInternalServerError, Message: "boom"}
	if got, want := e.Error(), "request failed with status 500: boom"; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
	if !(&APIError{Status: http.StatusNotFound}).Is(ErrNotFound) {
		t.Error("Is(ErrNotFound) = false for a 404, want true")
	}
	if (&APIError{Status: http.StatusBadRequest}).Is(ErrNotFound) {
		t.Error("Is(ErrNotFound) = true for a 400, want false")
	}
	if (&APIError{Status: http.StatusNotFound}).Is(errors.New("other")) {
		t.Error("Is(other error) = true, want false")
	}
}

func TestNewDefaults(t *testing.T) {
	if got := New("", "k", "sp").BaseURL; got != DefaultBaseURL {
		t.Errorf("New(\"\").BaseURL = %q, want %q", got, DefaultBaseURL)
	}
	if got := New("http://x/", "k", "sp").BaseURL; got != "http://x" {
		t.Errorf("New(\"http://x/\").BaseURL = %q, want %q", got, "http://x")
	}
}

func TestDoRequestError(t *testing.T) {
	c := New("http://bad host", "k", "sp")
	if _, err := c.do(context.Background(), http.MethodGet, "/x", nil); err == nil {
		t.Fatal("do() error = nil, want request build error")
	}
}

func TestDoMarshalError(t *testing.T) {
	c := New("http://127.0.0.1:1", "k", "sp")
	if _, err := c.do(context.Background(), http.MethodPost, "/x", make(chan int)); err == nil {
		t.Fatal("do() error = nil, want json marshal error")
	}
}

func TestDoTransportError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close()
	if _, err := New(url, "k", "sp").do(context.Background(), http.MethodGet, "/x", nil); err == nil {
		t.Fatal("do() error = nil, want transport error")
	}
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("read failed") }

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestDoReadError(t *testing.T) {
	c := New("http://example.invalid", "k", "sp")
	c.HTTP = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(errReader{})}, nil
	})}
	_, err := c.do(context.Background(), http.MethodGet, "/x", nil)
	if err == nil || !strings.Contains(err.Error(), "read response") {
		t.Fatalf("do() error = %v, want read response error", err)
	}
}

func TestDoRejectsOversizedBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeBody(t, w, strings.Repeat("a", maxBody+1))
	}))
	defer srv.Close()

	_, err := New(srv.URL, "k", "sp").do(context.Background(), http.MethodGet, "/x", nil)
	if err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("do() error = %v, want size limit error", err)
	}
}

func TestNonJSONErrorBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		writeBody(t, w, "bad gateway")
	}))
	defer srv.Close()

	err := New(srv.URL, "k", "sp").SetProperties(context.Background(), "obj", map[string]any{})
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Code != "" || apiErr.Message != "bad gateway" || apiErr.Status != http.StatusBadGateway {
		t.Fatalf("error = %v, want *APIError status 502 message %q and no code", err, "bad gateway")
	}
}

func TestEmptyJSONErrorBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		writeBody(t, w, `{}`)
	}))
	defer srv.Close()

	err := New(srv.URL, "k", "sp").SetProperties(context.Background(), "obj", map[string]any{})
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Message != "{}" {
		t.Fatalf("error = %v, want *APIError with raw body as message", err)
	}
}

func TestSearchTasksErrors(t *testing.T) {
	t.Run("status error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			writeBody(t, w, `{"code":"unauthorized","message":"bad key"}`)
		}))
		defer srv.Close()
		if _, err := New(srv.URL, "k", "sp").SearchTasks(context.Background(), "task"); err == nil {
			t.Fatal("SearchTasks() error = nil, want API error")
		}
	})
	t.Run("invalid json", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			writeBody(t, w, `{not json`)
		}))
		defer srv.Close()
		if _, err := New(srv.URL, "k", "sp").SearchTasks(context.Background(), "task"); err == nil || !strings.Contains(err.Error(), "search task") {
			t.Fatalf("SearchTasks() error = %v, want search parse error", err)
		}
	})
}

func TestSearchTasksDedupesAndToleratesTypes(t *testing.T) {
	var requests int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if requests == 1 {
			writeBody(t, w, `{"data":[`+
				`{"id":"a","name":"A","properties":{"status":"To Do","due_date":"nope","recurrent":"yes","recur_interval":"weekly"}},`+
				`{"id":"a","name":"dup","properties":{}},`+
				`{"id":"b","name":"B","properties":{"status":[],"recur_interval":["Week(s)",3]}}`+
				`],"has_more":true}`)
			return
		}
		writeBody(t, w, `{"data":[{"id":"a","name":"dup","properties":{}}],"has_more":false}`)
	}))
	defer srv.Close()

	tasks, err := New(srv.URL, "k", "sp").SearchTasks(context.Background(), "task")
	if err != nil {
		t.Fatalf("SearchTasks() error = %v, want nil", err)
	}
	if len(tasks) != 2 {
		t.Fatalf("SearchTasks() returned %d tasks, want 2 unique", len(tasks))
	}
	a := tasks[0]
	if a.Status != "To Do" || a.DueDate != nil || a.Recurrent || a.RecurInterval != nil {
		t.Errorf("task[0] = %+v, want status To Do and nil date/interval/false recurrent", a)
	}
	b := tasks[1]
	if b.Status != "" || len(b.RecurInterval) != 1 || b.RecurInterval[0] != "Week(s)" {
		t.Errorf("task[1] = %+v, want empty status and interval [Week(s)]", b)
	}
	if requests != 2 {
		t.Errorf("requests = %d, want 2", requests)
	}
}
