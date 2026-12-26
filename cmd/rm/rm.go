// Package rm implements `anyplug rm`.
package rm

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"anyplug/internal/manager"
	"anyplug/internal/manifest"
)

// NewRmCmd returns the "anyplug rm" command.
func NewRmCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "rm <name>",
		Aliases: []string{"remove"},
		Short:   "Remove a plugin manifest",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !manifest.ValidName(args[0]) {
				return fmt.Errorf("invalid plugin name %q", args[0])
			}
			p := filepath.Join(manager.Active.PluginsDir, args[0]+".json")
			if err := os.Remove(p); err != nil {
				return fmt.Errorf("remove %s: %w", p, err)
			}
			fmt.Println("removed", p)
			return nil
		},
	}
}
