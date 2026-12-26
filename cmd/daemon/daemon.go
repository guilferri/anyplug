// Package daemon implements `anyplug daemon`, the scheduler loop.
package daemon

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"anyplug/internal/manager"
	"anyplug/internal/publish"
	"anyplug/internal/schedule"
	"anyplug/internal/state"
	"anyplug/internal/text"
)

// NewDaemonCmd returns the "anyplug daemon" command.
func NewDaemonCmd() *cobra.Command {
	var (
		tick time.Duration
		once bool
	)

	cmd := &cobra.Command{
		Use:   "daemon",
		Short: "Run the scheduler loop",
		Long: "Run the scheduler loop: every tick, run the enabled plugins that are due.\n" +
			"Manifests are read once at startup — restart the daemon after adding or\nediting a plugin.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if tick <= 0 {
				return fmt.Errorf("--tick must be positive, got %s", tick)
			}
			return run(cmd.Context(), tick, once)
		},
	}
	cmd.Flags().DurationVar(&tick, "tick", 30*time.Second, "how often to look for due plugins")
	cmd.Flags().BoolVar(&once, "once", false, "check once and exit (for tests/systemd timers)")
	return cmd
}

func run(parent context.Context, tick time.Duration, once bool) error {
	if tick <= 0 {
		return fmt.Errorf("tick must be positive, got %s", tick)
	}
	if parent == nil {
		parent = context.Background()
	}
	cfg, err := manager.Active.Config()
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	stPath := manager.Active.StatePath()

	ctx, stop := signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
	defer stop()

	ms, problems := manager.Active.Plugins()
	for _, p := range problems {
		fmt.Fprintln(os.Stderr, "anyplug: problem:", p)
	}
	fmt.Printf("anyplug daemon — %d plugin(s), tick %s\n", len(ms), tick.Round(time.Second))

	check := func() error {
		st, err := state.Load(stPath)
		if err != nil {
			return fmt.Errorf("state: %w", err)
		}
		pub, err := manager.Active.Publisher(cfg)
		if err != nil {
			fmt.Fprintln(os.Stderr, "anyplug: publish:", err)
			pub = nil
		}
		var remote map[string]publish.Remote
		if pub != nil {
			remote, err = pub.Read(ctx)
			if err != nil {
				fmt.Fprintln(os.Stderr, "anyplug: publish:", err)
				pub = nil
			}
		}
		if pub != nil {
			// Enabled is controlled from the Anytype object.
			for i := range ms {
				r, ok := remote[ms[i].Name]
				if !ok || r.Enabled == ms[i].IsEnabled() {
					continue
				}
				if err := manager.Active.SetPluginEnabled(ms[i], r.Enabled); err != nil {
					fmt.Fprintln(os.Stderr, "anyplug: manifest:", err)
					continue
				}
				enabled := r.Enabled
				ms[i].Enabled = &enabled
			}
		}
		now := time.Now()
		var saveErr error
		for _, m := range ms {
			r, hasRemote := remote[m.Name]
			runNow := hasRemote && r.RunNow
			if !runNow && !m.IsEnabled() {
				continue
			}
			iv, err := m.Interval()
			if err != nil {
				fmt.Fprintln(os.Stderr, "anyplug: problem:", m.Name+":", err)
				continue
			}
			if !runNow {
				ps := st.Plugins[m.Name]
				var last *time.Time
				if ps != nil {
					last = ps.LastRun
				}
				if !schedule.Due(last, iv, now) {
					continue
				}
			}
			res := manager.Active.RunOne(ctx, cfg, st, m)
			if runNow && pub != nil {
				if err := pub.ClearRunNow(ctx, r.ID); err != nil {
					fmt.Fprintln(os.Stderr, "anyplug: publish:", err)
				}
			}
			status := "ok"
			switch {
			case res.TimedOut:
				status = "timeout"
			case res.Err != nil:
				status = "error"
			case res.ExitCode != 0:
				status = fmt.Sprintf("exit %d", res.ExitCode)
			}
			msg := ""
			if line := text.FirstLine(res.Output); line != "" {
				msg = " — " + line
			}
			fmt.Printf("%s  %-12s %s (%s)%s\n", time.Now().Format("2006-01-02 15:04:05"), m.Name, status, res.Duration.Round(time.Millisecond), msg)
			if err := st.Save(stPath); err != nil {
				saveErr = fmt.Errorf("state save: %w", err)
			}
		}
		return saveErr
	}

	if err := check(); err != nil {
		return err
	}
	if once {
		return nil
	}
	t := time.NewTicker(tick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			fmt.Println("anyplug daemon: stopping")
			return nil
		case <-t.C:
			if err := check(); err != nil {
				fmt.Fprintln(os.Stderr, "anyplug:", err)
			}
		}
	}
}
