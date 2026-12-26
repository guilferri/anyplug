package state

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadMissingIsEmpty(t *testing.T) {
	s, err := Load(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatalf("Load() error = %v, want nil", err)
	}
	if len(s.Plugins) != 0 {
		t.Fatalf("Load() = %+v, want empty state", s)
	}
}

func TestLoadCorruptIsError(t *testing.T) {
	p := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(p, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(p); err == nil {
		t.Fatal("Load() error = nil, want parse error")
	}
}

func TestSaveRoundTrip(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "nested", "state.json")
	s := &State{Plugins: map[string]*PluginState{}}
	now := time.Now().UTC().Truncate(time.Second)
	ps := s.Get("demo")
	ps.LastRun = &now
	ps.LastExit = 2
	ps.LastMessage = "boom"
	if err := s.Save(p); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	got, err := Load(p)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	gp := got.Plugins["demo"]
	if gp == nil || gp.LastExit != 2 || gp.LastMessage != "boom" || gp.LastRun == nil || !gp.LastRun.Equal(now) {
		t.Fatalf("Load() = %+v, want demo with exit 2, message boom, last run %v", gp, now)
	}
	entries, err := os.ReadDir(filepath.Dir(p))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "state.json" {
		t.Errorf("state dir entries = %v, want only state.json", entries)
	}
}
