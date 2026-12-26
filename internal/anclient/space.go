package anclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
)

// NewObject is the body of a create-object call.
type NewObject struct {
	Type       string         `json:"type"`
	Name       string         `json:"name,omitempty"`
	Markdown   string         `json:"markdown,omitempty"`
	Properties map[string]any `json:"properties,omitempty"`
}

// Create makes an object and returns its id.
func (c *Client) Create(ctx context.Context, o NewObject) (string, error) {
	data, err := c.do(ctx, http.MethodPost, fmt.Sprintf("/v2/spaces/%s/objects", url.PathEscape(c.SpaceID)), o)
	if err != nil {
		return "", err
	}
	var res struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(data, &res); err != nil {
		return "", fmt.Errorf("create object: %w", err)
	}
	if res.ID == "" {
		return "", errors.New("create object: response has no id")
	}
	return res.ID, nil
}

// Space is one Anytype space as listed by GET /v2/spaces.
type Space struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

// ListSpaces lists the account's spaces.
func (c *Client) ListSpaces(ctx context.Context) ([]Space, error) {
	const page = 100
	var out []Space
	for offset := 0; offset < 1_000_000; offset += page {
		path := fmt.Sprintf("/v2/spaces?limit=%d&offset=%d", page, offset)
		data, err := c.do(ctx, http.MethodGet, path, nil)
		if err != nil {
			return nil, err
		}
		var resp struct {
			Data    []Space `json:"data"`
			HasMore bool    `json:"has_more"`
		}
		if err := json.Unmarshal(data, &resp); err != nil {
			return nil, fmt.Errorf("list spaces: %w", err)
		}
		out = append(out, resp.Data...)
		if !resp.HasMore || len(resp.Data) == 0 {
			break
		}
	}
	return out, nil
}

// CreateSpace creates a space and returns its id.
func (c *Client) CreateSpace(ctx context.Context, name, description string) (string, error) {
	data, err := c.do(ctx, http.MethodPost, "/v2/spaces", map[string]any{"name": name, "description": description})
	if err != nil {
		return "", err
	}
	var res struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(data, &res); err != nil {
		return "", fmt.Errorf("create space: %w", err)
	}
	if res.ID == "" {
		return "", errors.New("create space: response has no id")
	}
	return res.ID, nil
}

// OptionDef is one select option of a property.
type OptionDef struct {
	Name  string `json:"name"`
	Color string `json:"color,omitempty"`
}

// PropertyDef is one property to create (POST /properties).
type PropertyDef struct {
	Key     string      `json:"key"`
	Name    string      `json:"name"`
	Format  string      `json:"format"`
	Options []OptionDef `json:"options,omitempty"`
}

// HasProperty reports whether the space already has a property with that key.
func (c *Client) HasProperty(ctx context.Context, key string) (bool, error) {
	const page = 100
	for offset := 0; offset < 1_000_000; offset += page {
		path := fmt.Sprintf("/v2/spaces/%s/properties?limit=%d&offset=%d", url.PathEscape(c.SpaceID), page, offset)
		data, err := c.do(ctx, http.MethodGet, path, nil)
		if err != nil {
			return false, err
		}
		var resp struct {
			Data []struct {
				Key string `json:"key"`
			} `json:"data"`
			HasMore bool `json:"has_more"`
		}
		if err := json.Unmarshal(data, &resp); err != nil {
			return false, fmt.Errorf("list properties: %w", err)
		}
		for _, p := range resp.Data {
			if p.Key == key {
				return true, nil
			}
		}
		if !resp.HasMore || len(resp.Data) == 0 {
			break
		}
	}
	return false, nil
}

// CreateProperty creates one property.
func (c *Client) CreateProperty(ctx context.Context, p PropertyDef) error {
	_, err := c.do(ctx, http.MethodPost, fmt.Sprintf("/v2/spaces/%s/properties", url.PathEscape(c.SpaceID)), p)
	return err
}

// HasType reports whether the space has a type with that key.
func (c *Client) HasType(ctx context.Context, key string) (bool, error) {
	_, err := c.do(ctx, http.MethodGet, fmt.Sprintf("/v2/spaces/%s/types/%s", url.PathEscape(c.SpaceID), url.PathEscape(key)), nil)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// CreateType creates an object type whose fields are the given property keys.
func (c *Client) CreateType(ctx context.Context, name, key, plural string, propertyKeys []string) error {
	defs := make([]map[string]string, 0, len(propertyKeys))
	for _, k := range propertyKeys {
		defs = append(defs, map[string]string{"property": k})
	}
	body := map[string]any{
		"name":                 name,
		"api_key":              key,
		"plural_name":          plural,
		"layout":               "basic",
		"property_definitions": defs,
	}
	_, err := c.do(ctx, http.MethodPost, fmt.Sprintf("/v2/spaces/%s/types", url.PathEscape(c.SpaceID)), body)
	return err
}

// TypePropertyKeys returns the property keys of a type's field list.
func (c *Client) TypePropertyKeys(ctx context.Context, typeKey string) ([]string, error) {
	data, err := c.do(ctx, http.MethodGet, fmt.Sprintf("/v2/spaces/%s/types/%s", url.PathEscape(c.SpaceID), url.PathEscape(typeKey)), nil)
	if err != nil {
		return nil, err
	}
	var doc struct {
		Blocks []struct {
			Properties []struct {
				Property string `json:"property"`
			} `json:"properties"`
		} `json:"blocks"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("type %s: %w", typeKey, err)
	}
	var keys []string
	for _, b := range doc.Blocks {
		for _, p := range b.Properties {
			if p.Property != "" {
				keys = append(keys, p.Property)
			}
		}
	}
	return keys, nil
}

// AddTypeProperties appends properties to a type's field list.
func (c *Client) AddTypeProperties(ctx context.Context, typeKey string, keys []string) error {
	ops := make([]map[string]string, 0, len(keys))
	for _, k := range keys {
		ops = append(ops, map[string]string{"op": "add_property", "property": k})
	}
	_, err := c.do(ctx, http.MethodPatch, fmt.Sprintf("/v2/spaces/%s/types/%s", url.PathEscape(c.SpaceID), url.PathEscape(typeKey)), map[string]any{"ops": ops})
	return err
}

// PropertyOptions lists the option names of a select or multi_select property.
func (c *Client) PropertyOptions(ctx context.Context, key string) ([]string, error) {
	data, err := c.do(ctx, http.MethodGet, fmt.Sprintf("/v2/spaces/%s/properties/%s/options", url.PathEscape(c.SpaceID), url.PathEscape(key)), nil)
	if err != nil {
		return nil, err
	}
	var resp struct {
		Data []struct {
			Name string `json:"name"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("property options %s: %w", key, err)
	}
	names := make([]string, 0, len(resp.Data))
	for _, o := range resp.Data {
		names = append(names, o.Name)
	}
	return names, nil
}

// AddMissingOptions adds the options of p that its property lacks. Anytype
// only lets an existing select vocabulary grow through a type-wide field list,
// so it replaces the type's list (same keys, p with its full options) with
// create_missing_options=true. It reports whether anything was added.
func (c *Client) AddMissingOptions(ctx context.Context, typeKey string, p PropertyDef) (bool, error) {
	have, err := c.PropertyOptions(ctx, p.Key)
	if err != nil {
		return false, err
	}
	seen := make(map[string]bool, len(have))
	for _, n := range have {
		seen[n] = true
	}
	missing := false
	for _, o := range p.Options {
		if !seen[o.Name] {
			missing = true
			break
		}
	}
	if !missing {
		return false, nil
	}
	keys, err := c.TypePropertyKeys(ctx, typeKey)
	if err != nil {
		return false, err
	}
	defs := make([]map[string]any, 0, len(keys))
	found := false
	for _, k := range keys {
		if k == p.Key {
			found = true
			defs = append(defs, map[string]any{"property": p.Key, "format": p.Format, "options": p.Options})
			continue
		}
		defs = append(defs, map[string]any{"property": k})
	}
	if !found {
		return false, fmt.Errorf("property %q is not a field of type %q", p.Key, typeKey)
	}
	body := map[string]any{"property_definitions": defs}
	path := fmt.Sprintf("/v2/spaces/%s/types/%s?create_missing_options=true", url.PathEscape(c.SpaceID), url.PathEscape(typeKey))
	if _, err := c.do(ctx, http.MethodPatch, path, body); err != nil {
		return false, err
	}
	return true, nil
}

// Query is a created saved query and the id of its first view.
type Query struct {
	ID     string
	ViewID string
}

// CreateQuery creates a saved query over typeKey, sorted by name, and reads
// back the id of its first view.
func (c *Client) CreateQuery(ctx context.Context, name, typeKey string) (Query, error) {
	body := map[string]any{
		"name":  name,
		"type":  typeKey,
		"sorts": []map[string]string{{"property": "name", "direction": "asc"}},
	}
	data, err := c.do(ctx, http.MethodPost, fmt.Sprintf("/v2/spaces/%s/queries", url.PathEscape(c.SpaceID)), body)
	if err != nil {
		return Query{}, err
	}
	var res struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(data, &res); err != nil {
		return Query{}, fmt.Errorf("create query: %w", err)
	}
	if res.ID == "" {
		return Query{}, errors.New("create query: response has no id")
	}
	q := Query{ID: res.ID}

	vdata, err := c.do(ctx, http.MethodGet, fmt.Sprintf("/v2/spaces/%s/queries/%s/views", url.PathEscape(c.SpaceID), url.PathEscape(res.ID)), nil)
	if err != nil {
		return Query{}, err
	}
	var views struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(vdata, &views); err != nil {
		return Query{}, fmt.Errorf("query views: %w", err)
	}
	if len(views.Data) > 0 {
		q.ViewID = views.Data[0].ID
	}
	return q, nil
}

// CreateWidget adds a space-sidebar widget showing the view of target.
func (c *Client) CreateWidget(ctx context.Context, target, viewID string) (string, error) {
	body := map[string]any{
		"target":   target,
		"scope":    "space",
		"layout":   "view",
		"view_id":  viewID,
		"position": "first",
		"limit":    10,
	}
	data, err := c.do(ctx, http.MethodPost, fmt.Sprintf("/v2/spaces/%s/widgets", url.PathEscape(c.SpaceID)), body)
	if err != nil {
		return "", err
	}
	var res struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(data, &res); err != nil {
		return "", fmt.Errorf("create widget: %w", err)
	}
	if res.ID == "" {
		return "", errors.New("create widget: response has no id")
	}
	return res.ID, nil
}
