// Package publish mirrors anyplug's plugin state into an Anytype space and
// reads back the space's two controls: the enabled checkbox and run_now.
//
// The space schema (type "plugin", its properties, the "Plugins" query, the
// sidebar widget and the AnyPlug page) is created by `anyplug space init`.
package publish

import (
	"context"
	"strings"
	"time"

	"anyplug/internal/anclient"
	"anyplug/internal/config"
	"anyplug/internal/manifest"
	"anyplug/internal/state"
	"anyplug/internal/text"
)

// Property keys of the plugin type in the AnyPlug space.
const (
	PropEnabled     = "plugin_enabled"
	PropEvery       = "plugin_every"
	PropStatus      = "plugin_status"
	PropLastRun     = "plugin_last_run"
	PropNextRun     = "plugin_next_run"
	PropLastExit    = "plugin_last_exit"
	PropDuration    = "plugin_duration_ms"
	PropMessage     = "plugin_message"
	PropOutput      = "plugin_output"
	PropRunNow      = "plugin_run_now"
	PropVersion     = "plugin_version"
	PropAuthor      = "plugin_author"
	PropHomepage    = "plugin_homepage"
	PropLicense     = "plugin_license"
	PropRequires    = "plugin_requires"
	PropInstall     = "plugin_install"
	PropHowTo       = "plugin_howto"
	PropDescription = "description"
)

// TypeKey is the default object type key of the AnyPlug space.
const TypeKey = "plugin"

// Schema is the property vocabulary `anyplug space init` ensures exists.
// The description property reuses the space's built-in property.
var Schema = []anclient.PropertyDef{
	{Key: PropEnabled, Name: "Enabled", Format: "checkbox"},
	{Key: PropEvery, Name: "Every", Format: "text"},
	{Key: PropStatus, Name: "Status", Format: "select", Options: []anclient.OptionDef{
		{Name: state.StatusNever, Color: "grey"},
		{Name: state.StatusOK, Color: "lime"},
		{Name: state.StatusFailed, Color: "red"},
		{Name: state.StatusTimeout, Color: "orange"},
	}},
	{Key: PropLastRun, Name: "Last run", Format: "date"},
	{Key: PropNextRun, Name: "Next run", Format: "date"},
	{Key: PropLastExit, Name: "Last exit", Format: "number"},
	{Key: PropDuration, Name: "Duration ms", Format: "number"},
	{Key: PropMessage, Name: "Message", Format: "text"},
	{Key: PropOutput, Name: "Output", Format: "text"},
	{Key: PropRunNow, Name: "Run now", Format: "checkbox"},
	{Key: PropVersion, Name: "Version", Format: "text"},
	{Key: PropAuthor, Name: "Author", Format: "text"},
	{Key: PropHomepage, Name: "Homepage", Format: "url"},
	{Key: PropLicense, Name: "License", Format: "text"},
	{Key: PropRequires, Name: "Requires", Format: "text"},
	{Key: PropInstall, Name: "Install", Format: "text"},
	{Key: PropHowTo, Name: "How to use", Format: "text"},
}

// Doc is the landing page text of the AnyPlug space.
const Doc = `## What this space is

Plugin status published by anyplug from ~/.local/state/anyplug/state.json.
Each object is one plugin manifest from ~/.config/anyplug/plugins/.

## Controls

- Enabled — toggled here, written back to the plugin's manifest by the daemon.
- Run now — tick it, the daemon runs the plugin on its next tick and clears it.

## Status

Never · OK · Failed · Timeout. Next run is Last run + Every.
Output holds the tail of the plugin's last run.
`

// Client publishes to one space.
type Client struct {
	API     *anclient.Client
	TypeKey string
}

// New returns a publisher for the configured space.
func New(api *anclient.Client, pub *config.Publish) *Client {
	key := pub.TypeKey
	if key == "" {
		key = TypeKey
	}
	return &Client{API: api, TypeKey: key}
}

// Remote is the control state read back from one plugin object.
type Remote struct {
	ID      string
	Enabled bool
	RunNow  bool
}

// Read returns the plugin objects of the space keyed by plugin name.
func (c *Client) Read(ctx context.Context) (map[string]Remote, error) {
	objs, err := c.API.Search(ctx, c.TypeKey, []string{"name", PropEnabled, PropRunNow})
	if err != nil {
		return nil, err
	}
	out := make(map[string]Remote, len(objs))
	for _, o := range objs {
		out[o.Name] = Remote{
			ID:      o.ID,
			Enabled: asBool(o.Properties[PropEnabled]),
			RunNow:  asBool(o.Properties[PropRunNow]),
		}
	}
	return out, nil
}

// Properties builds the mirrored property map for one plugin.
func Properties(m manifest.Manifest, st *state.PluginState) map[string]any {
	props := map[string]any{
		PropEnabled: m.IsEnabled(),
		PropEvery:   m.Every,
		PropVersion: m.Version,
	}
	for k, v := range map[string]string{
		PropDescription: m.Description,
		PropAuthor:      m.Author,
		PropHomepage:    m.Homepage,
		PropLicense:     m.License,
		PropRequires:    m.Requires,
		PropInstall:     m.Install,
		PropHowTo:       m.HowTo,
	} {
		if strings.TrimSpace(v) != "" {
			props[k] = v
		}
	}
	if st == nil || st.LastRun == nil {
		props[PropStatus] = state.StatusNever
		return props
	}
	props[PropLastRun] = st.LastRun.UTC().Format(time.RFC3339)
	props[PropLastExit] = st.LastExit
	props[PropDuration] = st.LastDurationMs
	props[PropMessage] = text.FirstLine(st.LastMessage)
	props[PropOutput] = text.Truncate(st.LastOutput, 2000)
	status := st.LastStatus
	if status == "" {
		status = state.StatusNever
	}
	props[PropStatus] = status
	if iv, err := m.Interval(); err == nil {
		props[PropNextRun] = st.LastRun.Add(iv).UTC().Format(time.RFC3339)
	}
	return props
}

// Publish upserts the object for m: it updates id when given, else the object
// named m.Name, else creates one. It returns the object id.
func (c *Client) Publish(ctx context.Context, id string, m manifest.Manifest, st *state.PluginState) (string, error) {
	props := Properties(m, st)
	if id != "" {
		if err := c.API.SetProperties(ctx, id, props); err != nil {
			return "", err
		}
		return id, nil
	}
	objs, err := c.API.Search(ctx, c.TypeKey, []string{"name"})
	if err != nil {
		return "", err
	}
	for _, o := range objs {
		if o.Name == m.Name {
			if err := c.API.SetProperties(ctx, o.ID, props); err != nil {
				return "", err
			}
			return o.ID, nil
		}
	}
	return c.API.Create(ctx, anclient.NewObject{Type: c.TypeKey, Name: m.Name, Properties: props})
}

// ClearRunNow resets the run_now control after the requested run.
func (c *Client) ClearRunNow(ctx context.Context, id string) error {
	return c.API.SetProperties(ctx, id, map[string]any{PropRunNow: false})
}

func asBool(v any) bool {
	b, _ := v.(bool)
	return b
}
