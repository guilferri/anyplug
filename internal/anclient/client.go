// Package anclient is a small client for the Anytype Local API (v1 reads,
// v2 writes) — only what the plugins in this repo need.
package anclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// DefaultBaseURL is where the Anytype desktop app serves its Local API.
const DefaultBaseURL = "http://127.0.0.1:31009"

// APIVersion header value used by this build.
const APIVersion = "2025-11-08"

// Client talks to one space.
type Client struct {
	BaseURL string
	Key     string
	Space   string
	HTTP    *http.Client
}

// New returns a client with sane defaults.
func New(baseURL, key, space string) *Client {
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	return &Client{
		BaseURL: strings.TrimRight(baseURL, "/"),
		Key:     key,
		Space:   space,
		HTTP:    &http.Client{Timeout: 60 * time.Second},
	}
}

// Tag is a select / multi_select option value.
type Tag struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

// Property is one property value as returned by the v1 listing.
type Property struct {
	Key         string  `json:"key"`
	Name        string  `json:"name"`
	Format      string  `json:"format"`
	Text        *string `json:"text"`
	Checkbox    *bool   `json:"checkbox"`
	Number      *float64 `json:"number"`
	Date        *string `json:"date"`
	Select      *Tag    `json:"select"`
	MultiSelect []Tag   `json:"multi_select"`
}

// Object is one object as returned by the v1 listing.
type Object struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Type       *TypeRef   `json:"type"`
	Properties []Property `json:"properties"`
}

// TypeRef is the type of an object.
type TypeRef struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

// Prop returns the property with the given key, or nil.
func (o Object) Prop(key string) *Property {
	for i := range o.Properties {
		if o.Properties[i].Key == key {
			return &o.Properties[i]
		}
	}
	return nil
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
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("%s %s: HTTP %d: %s", method, path, resp.StatusCode, snippet(data))
	}
	return data, nil
}

func snippet(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 300 {
		s = s[:300] + "…"
	}
	return s
}

// ListObjects pages through every object of the space, de-duplicated by id
// (the listing is known to return the same id twice across pages).
func (c *Client) ListObjects(ctx context.Context) ([]Object, error) {
	const page = 100
	var out []Object
	seen := map[string]bool{}
	for offset := 0; offset < 1_000_000; offset += page {
		path := fmt.Sprintf("/v1/spaces/%s/objects?limit=%d&offset=%d", c.Space, page, offset)
		data, err := c.do(ctx, http.MethodGet, path, nil)
		if err != nil {
			return nil, err
		}
		var resp struct {
			Data       []Object `json:"data"`
			Pagination struct {
				HasMore bool `json:"has_more"`
			} `json:"pagination"`
		}
		if err := json.Unmarshal(data, &resp); err != nil {
			return nil, fmt.Errorf("list objects: %w", err)
		}
		for _, o := range resp.Data {
			if seen[o.ID] {
				continue
			}
			seen[o.ID] = true
			out = append(out, o)
		}
		if !resp.Pagination.HasMore {
			break
		}
	}
	return out, nil
}

// SetProperties applies a set_properties op to one object (v2 PATCH).
func (c *Client) SetProperties(ctx context.Context, id string, props map[string]any) error {
	body := map[string]any{
		"ops": []any{
			map[string]any{"op": "set_properties", "set": props},
		},
	}
	_, err := c.do(ctx, http.MethodPatch, fmt.Sprintf("/v2/spaces/%s/objects/%s", c.Space, id), body)
	return err
}
