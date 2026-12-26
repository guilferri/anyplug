// Package space implements the `anyplug space` command group.
package space

import (
	"github.com/spf13/cobra"

	"anyplug/cmd/space/setup"
)

// NewSpaceCmd returns the "anyplug space" command group.
func NewSpaceCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "space",
		Short: "Manage the AnyPlug dashboard space in Anytype",
	}
	cmd.AddCommand(setup.NewInitCmd())
	return cmd
}
