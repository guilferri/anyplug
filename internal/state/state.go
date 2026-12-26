// Package state persists what the manager knows about each plugin's last run.
package state

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// PluginState is the last-run record for one plugin.
type PluginState struct {
	LastRun        *time.Time `json:"last_run,omitempty"`
	LastExit       int        `json:"last_exit"`
	LastDurationMs int64      `json:"last_duration_ms,omitempty"`
	LastMessage    string     `json:"last_message,omitempty"`
}

// State is the whole state file.
type State struct {
	Plugins map[string]*PluginState `json:"plugins"`
}

// Load reads the state file; a missing file is an empty state.
func Load(path string) *State {
	s := &State{Plugins: map[string]*PluginState{}}
	b, err := os.ReadFile(path)
	if err != nil {
		return s
	}
	_ = json.Unmarshal(b, s)
	if s.Plugins == nil {
		s.Plugins = map[string]*PluginState{}
	}
	return s
}

// Get returns the state record for a plugin, creating it if needed.
func (s *State) Get(name string) *PluginState {
	if s.Plugins == nil {
		s.Plugins = map[string]*PluginState{}
	}
	p, ok := s.Plugins[name]
	if !ok {
		p = &PluginState{}
		s.Plugins[name] = p
	}
	return p
}

// Save writes the state atomically.
func (s *State) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
