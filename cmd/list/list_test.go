package list

import (
	"os"
	"path/filepath"
	"testing"

	"anyplug/internal/manager"
)

func TestListReportsCorruptState(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "state.json"), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	manager.Active = manager.Settings{
		ConfigPath: filepath.Join(dir, "config.json"),
		PluginsDir: dir,
		StateDir:   dir,
	}
	cmd := NewListCmd()
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true
	if err := cmd.Execute(); err == nil {
		t.Fatal("list ignored a corrupt state file")
	}
}
