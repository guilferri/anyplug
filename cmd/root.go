// Package cmd wires the anyplug commands.
package cmd

import (
	"context"
	"fmt"
	"os"
	"strings"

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
	registerPluginCommands()
	rootCmd.SetArgs(args)
	return rootCmd.Execute()
}

// pluginCmds are the plugin subcommands registerPluginCommands added, so a
// later call can replace them after --plugins-dir changes.
var pluginCmds []*cobra.Command

// registerPluginCommands exposes every installed plugin as a root subcommand:
// `anyplug <name|alias> <args...>` runs the plugin's own CLI.
func registerPluginCommands() {
	for _, c := range pluginCmds {
		rootCmd.RemoveCommand(c)
	}
	pluginCmds = nil

	ms, _ := manager.Active.Plugins()
	taken := map[string]bool{"help": true, "completion": true}
	for _, c := range rootCmd.Commands() {
		taken[c.Name()] = true
		for _, a := range c.Aliases {
			taken[a] = true
		}
	}
	for _, m := range ms {
		if taken[m.Name] {
			continue
		}
		var aliases []string
		for _, a := range m.Aliases {
			if !taken[a] {
				aliases = append(aliases, a)
				taken[a] = true
			}
		}
		m := m
		short := strings.TrimSpace(m.Description)
		if short == "" {
			short = "Run the " + m.Name + " plugin CLI"
		}
		c := &cobra.Command{
			Use:                m.Name + " [args...]",
			Short:              short,
			Aliases:            aliases,
			DisableFlagParsing: true,
			SilenceUsage:       true,
			RunE: func(cmd *cobra.Command, args []string) error {
				cfg, err := manager.Active.Config()
				if err != nil {
					return fmt.Errorf("config: %w", err)
				}
				ctx := cmd.Context()
				if ctx == nil {
					ctx = context.Background()
				}
				return manager.Active.RunCLI(ctx, cfg, m, args, cmd.InOrStdin(), cmd.OutOrStdout(), cmd.ErrOrStderr())
			},
		}
		taken[m.Name] = true
		rootCmd.AddCommand(c)
		pluginCmds = append(pluginCmds, c)
	}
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
