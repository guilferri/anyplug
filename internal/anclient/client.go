// Package anclient is a small client for the Anytype Local API v2 — the
// search, read and set_properties calls the plugins in this repo need.
package anclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"anyplug/internal/text"
)

// DefaultBaseURL is where the Anytype desktop app serves its Local API.
const DefaultBaseURL = "http://127.0.0.1:31009"

// APIVersion is the Anytype-Version header value this client speaks
// (same value as the community Go SDK's APIVersion).
const APIVersion = "2025-11-08"

// maxBody caps a response body; larger bodies are rejected as an error.
const maxBody = 8 << 20

// ErrNotFound matches any 404 from the API.
var ErrNotFound = errors.New("not found")

// APIError is the body a non-2xx response carries: {"code","message"}.
type APIError struct {
	Status  int    `json:"status"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Error implements the error interface.
func (e *APIError) Error() string {
	if e.Code == "" {
		return fmt.Sprintf("request failed with status %d: %s", e.Status, e.Message)
	}
	return fmt.Sprintf("request failed with status %d (%s): %s", e.Status, e.Code, e.Message)
}

// Is reports whether target is ErrNotFound: any 404 matches.
func (e *APIError) Is(target error) bool {
	return target == ErrNotFound && e.Status == http.StatusNotFound
}

// Client talks to one space.
type Client struct {
	BaseURL string
	Key     string
	SpaceID string
	HTTP    *http.Client
}

// New returns a client with sane defaults.
func New(baseURL, key, spaceID string) *Client {
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	return &Client{
		BaseURL: strings.TrimRight(baseURL, "/"),
		Key:     key,
		SpaceID: spaceID,
		HTTP:    &http.Client{Timeout: 60 * time.Second},
	}
}

func (c *Client) do(ctx context.Context, method, path string, body any) ([]byte, error) {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, rdr)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.Key)
	req.Header.Set("Anytype-Version", APIVersion)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return nil, fmt.Errorf("%s %s: read response: %w", method, path, err)
	}
	if len(data) > maxBody {
		return nil, fmt.Errorf("%s %s: response body exceeds %d bytes", method, path, maxBody)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		apiErr := &APIError{Status: resp.StatusCode, Message: text.Snippet(data, 300)}
		if err := json.Unmarshal(data, apiErr); err != nil || (apiErr.Code == "" && apiErr.Message == "") {
			// Not a JSON error body: fall back to the raw snippet.
			apiErr.Code, apiErr.Message = "", text.Snippet(data, 300)
		}
		apiErr.Status = resp.StatusCode
		return nil, fmt.Errorf("%s %s: %w", method, path, apiErr)
	}
	return data, nil
}

// Object is one search row: its id, name and the requested properties (in the
// API's encoding: checkbox → bool, select → [name], date → RFC3339 string).
type Object struct {
	ID         string
	Name       string
	Properties map[string]any
}

// Search returns every object of typeKey through POST …/search (the documented
// way to find objects — enumerating GET …/objects is discouraged), asking for
// the given fields.
func (c *Client) Search(ctx context.Context, typeKey string, fields []string) ([]Object, error) {
	const page = 100
	var out []Object
	seen := map[string]bool{}
	for offset := 0; offset < 1_000_000; offset += page {
		path := fmt.Sprintf("/v2/spaces/%s/search?limit=%d&offset=%d", url.PathEscape(c.SpaceID), page, offset)
		body := map[string]any{"type": typeKey, "fields": fields}
		data, err := c.do(ctx, http.MethodPost, path, body)
		if err != nil {
			return nil, err
		}
		var resp struct {
			Data []struct {
				ID         string         `json:"id"`
				Name       string         `json:"name"`
				Properties map[string]any `json:"properties"`
			} `json:"data"`
			HasMore bool `json:"has_more"`
		}
		if err := json.Unmarshal(data, &resp); err != nil {
			return nil, fmt.Errorf("search %s: %w", typeKey, err)
		}
		for _, r := range resp.Data {
			if seen[r.ID] {
				continue
			}
			seen[r.ID] = true
			out = append(out, Object{ID: r.ID, Name: r.Name, Properties: r.Properties})
		}
		if !resp.HasMore || len(resp.Data) == 0 {
			break
		}
	}
	return out, nil
}

// taskFields are the task properties SearchTasks asks the API to return.
var taskFields = []string{"name", "status", "recurrent", "done", "due_date", "next_due_date", "recur_interval"}

// Task is one compact task row: only the properties the recurrence plugin reads.
type Task struct {
	ID            string
	Name          string
	Recurrent     bool
	Done          bool
	Status        string
	DueDate       *time.Time
	NextDueDate   *time.Time
	RecurInterval []string
}

// SearchTasks lists the tasks of the space (see Search) and keeps the
// recurrence-relevant properties.
func (c *Client) SearchTasks(ctx context.Context, typeKey string) ([]Task, error) {
	objs, err := c.Search(ctx, typeKey, taskFields)
	if err != nil {
		return nil, err
	}
	out := make([]Task, 0, len(objs))
	for _, o := range objs {
		out = append(out, taskFromRow(o.ID, o.Name, o.Properties))
	}
	return out, nil
}

func taskFromRow(id, name string, props map[string]any) Task {
	return Task{
		ID:            id,
		Name:          name,
		Recurrent:     asBool(props["recurrent"]),
		Done:          asBool(props["done"]),
		Status:        asString(firstOf(props["status"])),
		DueDate:       asDate(props["due_date"]),
		NextDueDate:   asDate(props["next_due_date"]),
		RecurInterval: asStrings(props["recur_interval"]),
	}
}

func firstOf(v any) any {
	if arr, ok := v.([]any); ok && len(arr) > 0 {
		return arr[0]
	}
	return v
}

func asBool(v any) bool {
	b, _ := v.(bool)
	return b
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}

func asStrings(v any) []string {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(arr))
	for _, x := range arr {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func asDate(v any) *time.Time {
	s, ok := v.(string)
	if !ok {
		return nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return nil
	}
	return &t
}

// SetProperties applies a set_properties op to one object (v2 PATCH).
func (c *Client) SetProperties(ctx context.Context, id string, props map[string]any) error {
	body := map[string]any{
		"ops": []any{
			map[string]any{"op": "set_properties", "set": props},
		},
	}
	_, err := c.do(ctx, http.MethodPatch, fmt.Sprintf("/v2/spaces/%s/objects/%s", url.PathEscape(c.SpaceID), url.PathEscape(id)), body)
	return err
}
