// Package list implements `anyplug list`.
package list

import (
	"fmt"
	"os"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"anyplug/internal/manager"
	"anyplug/internal/schedule"
	"anyplug/internal/state"
)

// NewListCmd returns the "anyplug list" command.
func NewListCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "list",
		Aliases: []string{"status"},
		Short:   "List plugins and their last run",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return run()
		},
	}
}

func run() error {
	cfg, err := manager.Active.Config()
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	ms, problems := manager.Active.Plugins()
	st, err := state.Load(manager.Active.StatePath())
	if err != nil {
		return fmt.Errorf("state: %w", err)
	}

	keyState := "missing"
	if k, err := cfg.Key(); err != nil {
		keyState = "unreadable"
		fmt.Fprintln(os.Stderr, "anyplug: api key:", err)
	} else if k != "" {
		keyState = "set"
	}
	fmt.Printf("anyplug %s · api %s · space %s · key %s\n", manager.Version, cfg.APIURL, manager.Short(cfg.SpaceID), keyState)
	for _, p := range problems {
		fmt.Fprintln(os.Stderr, "anyplug: problem:", p)
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(w, "PLUGIN\tON\tEVERY\tLAST RUN\tEXIT\tNEXT RUN\tDESCRIPTION")
	for _, m := range ms {
		// Load validated every manifest, so an error here means the manifest
		// changed on disk since it was read.
		iv, err := m.Interval()
		if err != nil {
			return fmt.Errorf("manifest %s: %w", m.Name, err)
		}
		ps := st.Plugins[m.Name]
		var last, next, exit string
		if ps == nil {
			last, next, exit = "never", "due now", "-"
		} else {
			last = ps.LastRun.Local().Format("2006-01-02 15:04")
			exit = fmt.Sprintf("%d", ps.LastExit)
			n := schedule.Next(ps.LastRun, iv)
			if time.Now().After(n) {
				next = "due now"
			} else {
				next = n.Local().Format("2006-01-02 15:04")
			}
		}
		on := "yes"
		if !m.IsEnabled() {
			on = "no"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n", m.Name, on, manager.HumanInterval(iv), last, exit, next, m.Description)
	}
	if err := w.Flush(); err != nil {
		return err
	}
	if len(ms) == 0 {
		fmt.Println("\nno plugins installed — add one with: anyplug add <manifest.json>")
	}
	return nil
}
