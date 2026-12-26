// Package state persists what the manager knows about each plugin's last run.
package state

import (
	"encoding/json"
	"errors"
	"fmt"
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
	LastStatus     string     `json:"last_status,omitempty"` // OK, Failed or Timeout
	LastOutput     string     `json:"last_output,omitempty"`
}

// Status words recorded for a plugin's last run.
const (
	StatusNever   = "Never"
	StatusOK      = "OK"
	StatusFailed  = "Failed"
	StatusTimeout = "Timeout"
)

// State is the whole state file.
type State struct {
	Plugins map[string]*PluginState `json:"plugins"`
}

// Load reads the state file; a missing file is an empty state. A file that
// exists but cannot be read or parsed is an error: the caller must decide
// whether to overwrite lost history.
func Load(path string) (*State, error) {
	s := &State{Plugins: map[string]*PluginState{}}
	b, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return s, nil
		}
		return nil, err
	}
	if err := json.Unmarshal(b, s); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if s.Plugins == nil {
		s.Plugins = map[string]*PluginState{}
	}
	return s, nil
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

// Save writes the state atomically: a unique temp file in the same directory
// is renamed over path, so a concurrent Save cannot expose a partial file.
func (s *State) Save(path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	tmp, err := os.CreateTemp(dir, ".state-*.json")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(b); err != nil {
		return errors.Join(err, tmp.Close(), os.Remove(tmpName))
	}
	if err := tmp.Close(); err != nil {
		return errors.Join(err, os.Remove(tmpName))
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return errors.Join(err, os.Remove(tmpName))
	}
	if err := os.Rename(tmpName, path); err != nil {
		return errors.Join(err, os.Remove(tmpName))
	}
	return nil
}
