// Package rm implements `anyplug rm`.
package rm

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"anyplug/internal/manager"
)

// NewRmCmd returns the "anyplug rm" command.
func NewRmCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "rm <name>",
		Aliases: []string{"remove"},
		Short:   "Remove a plugin manifest",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p := filepath.Join(manager.Active.PluginsDir, args[0]+".json")
			if err := os.Remove(p); err != nil {
				return err
			}
			fmt.Println("removed", p)
			return nil
		},
	}
}
