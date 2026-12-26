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
	if info, err := os.Stat(p); err != nil || info.Mode().Perm() != 0o644 {
		t.Errorf("state file mode = %v, %v; want 0644", info, err)
	}
}

func TestGetCreates(t *testing.T) {
	s := &State{}
	a := s.Get("demo")
	b := s.Get("demo")
	if a == nil || a != b {
		t.Fatalf("Get() = %p, %p; want the same non-nil record", a, b)
	}
}

func TestLoadNullPlugins(t *testing.T) {
	p := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(p, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := Load(p)
	if err != nil {
		t.Fatalf("Load() error = %v, want nil", err)
	}
	if s.Plugins == nil || len(s.Plugins) != 0 {
		t.Errorf("Load() = %+v, want an initialized empty map", s)
	}
}

func TestLoadUnreadableFile(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores file permissions")
	}
	p := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(p, []byte("{}"), 0o000); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(p); err == nil {
		t.Error("Load(unreadable) error = nil, want read error")
	}
}

func TestSaveErrors(t *testing.T) {
	t.Run("parent is a file", func(t *testing.T) {
		dir := t.TempDir()
		file := filepath.Join(dir, "file")
		if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := (&State{}).Save(filepath.Join(file, "state.json")); err == nil {
			t.Error("Save() error = nil, want mkdir error")
		}
	})

	t.Run("read-only dir", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root ignores directory permissions")
		}
		dir := t.TempDir()
		if err := os.Chmod(dir, 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
		if err := (&State{}).Save(filepath.Join(dir, "state.json")); err == nil {
			t.Error("Save() error = nil, want create-temp error")
		}
	})

	t.Run("target is a directory", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, "state.json")
		if err := os.Mkdir(target, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := (&State{}).Save(target); err == nil {
			t.Error("Save() error = nil, want rename error")
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 1 || entries[0].Name() != "state.json" {
			t.Errorf("state dir entries = %v, want only the target directory (temp file cleaned up)", entries)
		}
	})
}
