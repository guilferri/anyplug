// Command anytype-recur is the first anyplug plugin: it rolls recurring tasks
// forward.
//
// It reads every task with the "recurrent" checkbox, plans the rollover with
// the pure rules in internal/recur, and (unless --dry-run) writes the new
// status and dates back through the Anytype Local API v2.
//
// Configuration (flags win over env): --url / ANYTYPE_API_URL,
// --space / ANYTYPE_SPACE_ID, --key / ANYTYPE_API_KEY / --key-file.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"anyplug/internal/anclient"
	"anyplug/internal/config"
	"anyplug/internal/recur"
	"anyplug/internal/text"
)

func main() {
	dry := flag.Bool("dry-run", false, "print what would change, write nothing")
	url := flag.String("url", "", "Anytype Local API base URL (env ANYTYPE_API_URL)")
	space := flag.String("space", "", "space id (env ANYTYPE_SPACE_ID)")
	key := flag.String("key", "", "API key (env ANYTYPE_API_KEY)")
	keyFile := flag.String("key-file", "", "file holding the API key (env ANYTYPE_API_KEY_FILE)")
	typeKey := flag.String("type", "task", "object type key to scan")
	quiet := flag.Bool("quiet", false, "only print the summary")
	flag.Parse()

	cfgPath, err := config.DefaultPath()
	if err != nil {
		fatalf("config path: %v", err)
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		fatalf("config: %v", err)
	}

	base := firstNonEmpty(*url, os.Getenv("ANYTYPE_API_URL"), cfg.APIURL, anclient.DefaultBaseURL)
	spaceID := firstNonEmpty(*space, os.Getenv("ANYTYPE_SPACE_ID"), cfg.SpaceID)
	apiKey := firstNonEmpty(*key, os.Getenv("ANYTYPE_API_KEY"))
	if apiKey == "" {
		if f := firstNonEmpty(*keyFile, os.Getenv("ANYTYPE_API_KEY_FILE"), cfg.KeyFile); f != "" {
			b, err := os.ReadFile(config.ExpandHome(f))
			if err != nil {
				fatalf("read key file: %v", err)
			}
			apiKey = strings.TrimSpace(string(b))
		} else if k, err := cfg.Key(); err != nil {
			fatalf("api key: %v", err)
		} else {
			apiKey = k
		}
	}
	if spaceID == "" {
		fatalf("no space id: pass --space or set ANYTYPE_SPACE_ID")
	}
	if apiKey == "" {
		fatalf("no API key: pass --key / --key-file or set ANYTYPE_API_KEY")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	cl := anclient.New(base, apiKey, spaceID)
	rows, err := cl.SearchTasks(ctx, *typeKey)
	if err != nil {
		fatalf("search tasks: %v", err)
	}

	var tasks []recur.Task
	for _, r := range rows {
		interval := ""
		if len(r.RecurInterval) > 0 {
			interval = r.RecurInterval[0]
		}
		tasks = append(tasks, recur.Task{
			ID: r.ID, Name: r.Name, Recurrent: r.Recurrent, Done: r.Done,
			Status: r.Status, Due: r.DueDate, NextDue: r.NextDueDate, IntervalName: interval,
		})
	}

	now := time.Now()
	acts := recur.Plan(tasks, now)
	var toRoll, skipped int
	for _, a := range acts {
		if a.Roll {
			toRoll++
		} else {
			skipped++
		}
	}
	if !*quiet {
		fmt.Printf("anytype-recur %s — %d task(s) scanned, %d recurring, %d to roll, %d skipped\n",
			now.Format("2006-01-02 15:04"), len(tasks), len(acts), toRoll, skipped)
	}

	failed := 0
	for _, a := range acts {
		if !a.Roll {
			if !*quiet {
				fmt.Printf("  skip  %-28s %s\n", text.Truncate(a.Task.Name, 27), a.Reason)
			}
			continue
		}
		due := a.NewDue.Format("2006-01-02")
		next := a.NewNext.Format("2006-01-02")
		if *dry {
			if !*quiet {
				fmt.Printf("  would roll  %-22s due %s → %s, next %s\n", text.Truncate(a.Task.Name, 21), fmtDate(a.Task.Due), due, next)
			}
			continue
		}
		err := cl.SetProperties(ctx, a.Task.ID, map[string]any{
			"status":        "To Do",
			"done":          false,
			"due_date":      a.NewDue.UTC().Format(time.RFC3339),
			"next_due_date": a.NewNext.UTC().Format(time.RFC3339),
		})
		if err != nil {
			failed++
			fmt.Fprintf(os.Stderr, "  FAILED  %s: %v\n", a.Task.Name, err)
			continue
		}
		if !*quiet {
			fmt.Printf("  rolled  %-28s due %s → %s, next %s\n", text.Truncate(a.Task.Name, 27), fmtDate(a.Task.Due), due, next)
		}
	}
	fmt.Println(summaryLine(toRoll, failed, *dry))
	if failed > 0 {
		os.Exit(1)
	}
}

// summaryLine is the last line anytype-recur prints: what happened, or what
// --dry-run would have done. --quiet keeps the summary.
func summaryLine(toRoll, failed int, dry bool) string {
	switch {
	case toRoll == 0:
		return "nothing to roll"
	case dry:
		return fmt.Sprintf("would roll %d task(s)", toRoll)
	default:
		return fmt.Sprintf("rolled %d task(s)", toRoll-failed)
	}
}

func firstNonEmpty(vs ...string) string {
	for _, v := range vs {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func fmtDate(t *time.Time) string {
	if t == nil {
		return "—"
	}
	return t.Local().Format("2006-01-02")
}

func fatalf(format string, a ...any) {
	fmt.Fprintf(os.Stderr, "anytype-recur: "+format+"\n", a...)
	os.Exit(1)
}
