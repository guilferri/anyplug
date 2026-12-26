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
	"anyplug/cmd/space"
	"anyplug/internal/manager"
)

var (
	rootCmd = &cobra.Command{
		Use:           "anyplug <command> [flags]",
		Short:         "Plugin manager for the Anytype Local API",
		Long:          "anyplug owns the Anytype Local API credentials, discovers plugin manifests\nand runs each plugin's executable on its schedule, recording every run.",
		Version:       manager.Version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	setupErr error
)

// Execute runs the root command.
func Execute() {
	if err := execute(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "✗ %v\n", err)
		os.Exit(1)
	}
}

// execute runs the root command with args and returns its error instead of
// exiting, so tests can cover the failure paths.
func execute(args []string) error {
	if setupErr != nil {
		return setupErr
	}
	rootCmd.SetArgs(args)
	return rootCmd.Execute()
}

func init() {
	s, err := manager.DefaultSettings()
	if err != nil {
		setupErr = err
	}
	manager.Active = s

	pf := rootCmd.PersistentFlags()
	pf.StringVar(&manager.Active.ConfigPath, "config", s.ConfigPath, "config file")
	pf.StringVar(&manager.Active.PluginsDir, "plugins-dir", s.PluginsDir, "plugin manifest directory")
	pf.StringVar(&manager.Active.StateDir, "state-dir", s.StateDir, "state directory")

	rootCmd.AddCommand(list.NewListCmd())
	rootCmd.AddCommand(run.NewRunCmd())
	rootCmd.AddCommand(daemon.NewDaemonCmd())
	rootCmd.AddCommand(add.NewAddCmd())
	rootCmd.AddCommand(rm.NewRmCmd())
	rootCmd.AddCommand(space.NewSpaceCmd())
}
