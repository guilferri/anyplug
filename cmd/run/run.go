// Package run implements `anyplug run`.
package run

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"anyplug/internal/manager"
	"anyplug/internal/manifest"
	"anyplug/internal/state"
)

// NewRunCmd returns the "anyplug run" command.
func NewRunCmd() *cobra.Command {
	var all bool

	cmd := &cobra.Command{
		Use:   "run <name>",
		Short: "Run one plugin now (or every enabled plugin with --all)",
		Long: "Run one plugin now, or every enabled plugin with --all.\n" +
			"Naming a plugin runs it even when it is disabled; --all runs enabled plugins only.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return run(cmd.Context(), all, args)
		},
	}
	cmd.Flags().BoolVar(&all, "all", false, "run every enabled plugin")
	return cmd
}

func run(parent context.Context, all bool, args []string) error {
	if parent == nil {
		parent = context.Background()
	}
	ctx, stop := signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := manager.Active.Config()
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	ms, problems := manager.Active.Plugins()
	for _, p := range problems {
		fmt.Fprintln(os.Stderr, "anyplug: problem:", p)
	}
	byName := map[string]manifest.Manifest{}
	for _, m := range ms {
		byName[m.Name] = m
	}

	var targets []manifest.Manifest
	if all {
		for _, m := range ms {
			if m.IsEnabled() {
				targets = append(targets, m)
			}
		}
	} else {
		if len(args) != 1 {
			return fmt.Errorf("usage: anyplug run <name> | --all")
		}
		m, ok := byName[args[0]]
		if !ok {
			return fmt.Errorf("no such plugin %q", args[0])
		}
		targets = []manifest.Manifest{m}
	}
	if len(targets) == 0 {
		fmt.Println("no plugins to run")
		return nil
	}

	stPath := manager.Active.StatePath()
	st, err := state.Load(stPath)
	if err != nil {
		return fmt.Errorf("state: %w", err)
	}
	failed := false
	for _, m := range targets {
		start := time.Now()
		res := manager.Active.RunOne(ctx, cfg, st, m)
		if res.Err != nil || res.ExitCode != 0 {
			failed = true
		}
		fmt.Printf("== %s (%s, exit %d)\n", m.Name, time.Since(start).Round(time.Millisecond), res.ExitCode)
		if out := strings.TrimRight(res.Output, "\n"); out != "" {
			fmt.Println(out)
		}
		if res.TimedOut {
			fmt.Fprintln(os.Stderr, "  timed out")
		}
		if res.Err != nil {
			fmt.Fprintln(os.Stderr, "  error:", res.Err)
		}
	}
	if err := st.Save(stPath); err != nil {
		if failed {
			return fmt.Errorf("one or more plugins failed; state save: %w", err)
		}
		return fmt.Errorf("state save: %w", err)
	}
	if failed {
		return fmt.Errorf("one or more plugins failed")
	}
	return nil
}
