// Package config locates anyplug's config, plugin and state directories and
// reads the shared Anytype credentials.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Publish is the Anytype space where anyplug mirrors plugin status and takes
// its two controls (enabled, run_now). `anyplug space init` fills it in.
type Publish struct {
	SpaceID  string `json:"space_id,omitempty"`
	TypeKey  string `json:"type_key,omitempty"`
	QueryID  string `json:"query_id,omitempty"`
	ViewID   string `json:"view_id,omitempty"`
	WidgetID string `json:"widget_id,omitempty"`
	PageID   string `json:"page_id,omitempty"`
}

// Config is ~/.config/anyplug/config.json. The manager owns the Anytype Local
// API credentials: plugins receive them as environment variables.
type Config struct {
	APIURL  string   `json:"api_url,omitempty"`
	SpaceID string   `json:"space_id,omitempty"`
	KeyFile string   `json:"key_file,omitempty"`
	APIKey  string   `json:"api_key,omitempty"` // discouraged; prefer key_file
	Publish *Publish `json:"publish,omitempty"`
}

// ConfigDir is $XDG_CONFIG_HOME/anyplug, or ~/.config/anyplug.
func ConfigDir() (string, error) {
	if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
		return filepath.Join(x, "anyplug"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("config dir: %w", err)
	}
	return filepath.Join(home, ".config", "anyplug"), nil
}

// DefaultPath is the config file path.
func DefaultPath() (string, error) {
	dir, err := ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

// PluginsDir is where plugin manifests (*.json) live.
func PluginsDir() (string, error) {
	if x := os.Getenv("ANYPLUG_PLUGINS_DIR"); x != "" {
		return x, nil
	}
	dir, err := ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "plugins"), nil
}

// StateDir is where state.json and log.jsonl live.
func StateDir() (string, error) {
	if x := os.Getenv("ANYPLUG_STATE_DIR"); x != "" {
		return x, nil
	}
	if x := os.Getenv("XDG_STATE_HOME"); x != "" {
		return filepath.Join(x, "anyplug"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("state dir: %w", err)
	}
	return filepath.Join(home, ".local", "state", "anyplug"), nil
}

// Load reads the config file; a missing file is an empty config.
func Load(path string) (*Config, error) {
	c := &Config{}
	b, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return c, nil
		}
		return c, err
	}
	if err := json.Unmarshal(b, c); err != nil {
		return c, err
	}
	return c, nil
}

// Save writes the config file with 0600 permissions (it may hold an api_key).
func Save(path string, c *Config) error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o600)
}

// Key returns the Anytype API key: api_key, else the contents of key_file.
func (c *Config) Key() (string, error) {
	if c.APIKey != "" {
		return c.APIKey, nil
	}
	if c.KeyFile != "" {
		b, err := os.ReadFile(ExpandHome(c.KeyFile))
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(string(b)), nil
	}
	return "", nil
}

// ExpandHome replaces a leading "~" with the home directory. A path that
// cannot be expanded is returned unchanged.
func ExpandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, strings.TrimPrefix(p, "~"))
		}
	}
	return p
}
