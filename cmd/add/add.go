// Package add implements `anyplug add`.
package add

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"anyplug/internal/manager"
	"anyplug/internal/manifest"
)

// NewAddCmd returns the "anyplug add" command.
func NewAddCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "add <manifest.json>",
		Short: "Validate and install a plugin manifest",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return run(args[0])
		},
	}
}

func run(src string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return fmt.Errorf("read %s: %w", src, err)
	}
	var m manifest.Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return fmt.Errorf("parse %s: %w", src, err)
	}
	if err := m.Validate(); err != nil {
		return fmt.Errorf("invalid manifest: %w", err)
	}
	if err := os.MkdirAll(manager.Active.PluginsDir, 0o755); err != nil {
		return fmt.Errorf("create %s: %w", manager.Active.PluginsDir, err)
	}
	dst := filepath.Join(manager.Active.PluginsDir, m.Name+".json")
	if err := os.WriteFile(dst, b, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", dst, err)
	}
	fmt.Printf("installed %s → %s\n", m.Name, dst)
	return nil
}
