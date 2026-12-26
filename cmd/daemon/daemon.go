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
	"anyplug/internal/schedule"
	"anyplug/internal/state"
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
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return run(tick, once)
		},
	}
	cmd.Flags().DurationVar(&tick, "tick", 30*time.Second, "how often to look for due plugins")
	cmd.Flags().BoolVar(&once, "once", false, "check once and exit (for tests/systemd timers)")
	return cmd
}

func run(tick time.Duration, once bool) error {
	cfg, err := manager.Active.Config()
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	stPath := manager.Active.StatePath()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	ms, problems := manager.Active.Plugins()
	for _, p := range problems {
		fmt.Fprintln(os.Stderr, "anyplug: problem:", p)
	}
	fmt.Printf("anyplug daemon — %d plugin(s), tick %s\n", len(ms), tick.Round(time.Second))

	check := func() {
		st := state.Load(stPath)
		now := time.Now()
		for _, m := range ms {
			if !m.IsEnabled() {
				continue
			}
			iv, err := m.Interval()
			if err != nil {
				continue
			}
			ps := st.Plugins[m.Name]
			var last *time.Time
			if ps != nil {
				last = ps.LastRun
			}
			if !schedule.Due(last, iv, now) {
				continue
			}
			res := manager.Active.RunOne(ctx, cfg, st, m)
			status := "ok"
			if res.ExitCode != 0 || res.Err != nil {
				status = fmt.Sprintf("exit %d", res.ExitCode)
				if res.TimedOut {
					status = "timeout"
				}
			}
			msg := ""
			if line := manager.FirstLine(res.Output); line != "" {
				msg = " — " + line
			}
			fmt.Printf("%s  %-12s %s (%s)%s\n", time.Now().Format("2006-01-02 15:04:05"), m.Name, status, res.Duration.Round(time.Millisecond), msg)
			if err := st.Save(stPath); err != nil {
				fmt.Fprintln(os.Stderr, "state save:", err)
			}
		}
	}

	check()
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
			check()
		}
	}
}
