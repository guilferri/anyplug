// Package config locates anyplug's config, plugin and state directories and
// reads the shared Anytype credentials.
package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Config is ~/.config/anyplug/config.json. The manager owns the Anytype Local
// API credentials: plugins receive them as environment variables.
type Config struct {
	APIURL  string `json:"api_url,omitempty"`
	SpaceID string `json:"space_id,omitempty"`
	KeyFile string `json:"key_file,omitempty"`
	APIKey  string `json:"api_key,omitempty"` // discouraged; prefer key_file
}

// ConfigDir is $XDG_CONFIG_HOME/anyplug (default ~/.config/anyplug).
func ConfigDir() string {
	if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
		return filepath.Join(x, "anyplug")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "anyplug")
}

// DefaultPath is the config file path.
func DefaultPath() string { return filepath.Join(ConfigDir(), "config.json") }

// PluginsDir is where plugin manifests (*.json) live.
func PluginsDir() string {
	if x := os.Getenv("ANYPLUG_PLUGINS_DIR"); x != "" {
		return x
	}
	return filepath.Join(ConfigDir(), "plugins")
}

// StateDir is where state.json and log.jsonl live.
func StateDir() string {
	if x := os.Getenv("ANYPLUG_STATE_DIR"); x != "" {
		return x
	}
	if x := os.Getenv("XDG_STATE_HOME"); x != "" {
		return filepath.Join(x, "anyplug")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "state", "anyplug")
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

// ExpandHome replaces a leading "~/" with the home directory.
func ExpandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, strings.TrimPrefix(p, "~"))
		}
	}
	return p
}
