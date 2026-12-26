// Package cmd wires the anyplug commands.
package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"anyplug/cmd/add"
	"anyplug/cmd/daemon"
	"anyplug/cmd/list"
	"anyplug/cmd/rm"
	"anyplug/cmd/run"
	"anyplug/internal/manager"
)

var rootCmd = &cobra.Command{
	Use:           "anyplug <command> [flags]",
	Short:         "Plugin manager for the Anytype Local API",
	Long:          "anyplug owns the Anytype Local API credentials, discovers plugin manifests\nand runs each plugin's executable on its schedule, recording every run.",
	Version:       manager.Version,
	SilenceUsage:  true,
	SilenceErrors: true,
}

// Execute runs the root command.
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "✗ %v\n", err)
		os.Exit(1)
	}
}

func init() {
	pf := rootCmd.PersistentFlags()
	pf.StringVar(&manager.Active.ConfigPath, "config", manager.Active.ConfigPath, "config file")
	pf.StringVar(&manager.Active.PluginsDir, "plugins-dir", manager.Active.PluginsDir, "plugin manifest directory")
	pf.StringVar(&manager.Active.StateDir, "state-dir", manager.Active.StateDir, "state directory")

	rootCmd.AddCommand(list.NewListCmd())
	rootCmd.AddCommand(run.NewRunCmd())
	rootCmd.AddCommand(daemon.NewDaemonCmd())
	rootCmd.AddCommand(add.NewAddCmd())
	rootCmd.AddCommand(rm.NewRmCmd())
}
