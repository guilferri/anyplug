// anytype-recur — the first anyplug plugin: rolls recurring tasks forward.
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

	cfg, _ := config.Load(config.DefaultPath())

	base := firstNonEmpty(*url, os.Getenv("ANYTYPE_API_URL"), cfg.APIURL, anclient.DefaultBaseURL)
	spaceID := firstNonEmpty(*space, os.Getenv("ANYTYPE_SPACE_ID"), cfg.SpaceID)
	apiKey := firstNonEmpty(*key, os.Getenv("ANYTYPE_API_KEY"))
	if apiKey == "" {
		if f := firstNonEmpty(*keyFile, os.Getenv("ANYTYPE_API_KEY_FILE"), cfg.KeyFile); f != "" {
			if b, err := os.ReadFile(config.ExpandHome(f)); err == nil {
				apiKey = strings.TrimSpace(string(b))
			}
		} else if k, err := cfg.Key(); err == nil {
			apiKey = k
		}
	}
	if spaceID == "" {
		fatal("no space id: pass --space or set ANYTYPE_SPACE_ID")
	}
	if apiKey == "" {
		fatal("no API key: pass --key / --key-file or set ANYTYPE_API_KEY")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	cl := anclient.New(base, apiKey, spaceID)
	objs, err := cl.ListObjects(ctx)
	if err != nil {
		fatal("list objects: %v", err)
	}

	var tasks []recur.Task
	for _, o := range objs {
		if o.Type == nil || o.Type.Key != *typeKey {
			continue
		}
		tasks = append(tasks, toTask(o))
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
				fmt.Printf("  skip  %-28s %s\n", trunc(a.Task.Name, 28), a.Reason)
			}
			continue
		}
		due := a.NewDue.Format("2006-01-02")
		next := a.NewNext.Format("2006-01-02")
		if *dry {
			if !*quiet {
				fmt.Printf("  would roll  %-22s due %s → %s, next %s\n", trunc(a.Task.Name, 22), fmtDate(a.Task.Due), due, next)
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
			fmt.Printf("  rolled  %-28s due %s → %s, next %s\n", trunc(a.Task.Name, 28), fmtDate(a.Task.Due), due, next)
		}
	}
	if toRoll > 0 && !*dry {
		fmt.Printf("rolled %d task(s)\n", toRoll-failed)
	} else if !*quiet {
		fmt.Printf("nothing to roll\n")
	}
	if failed > 0 {
		os.Exit(1)
	}
}

func toTask(o anclient.Object) recur.Task {
	t := recur.Task{ID: o.ID, Name: o.Name}
	if p := o.Prop("recurrent"); p != nil && p.Checkbox != nil {
		t.Recurrent = *p.Checkbox
	}
	if p := o.Prop("done"); p != nil && p.Checkbox != nil {
		t.Done = *p.Checkbox
	}
	if p := o.Prop("status"); p != nil && p.Select != nil {
		t.Status = p.Select.Name
	}
	if p := o.Prop("due_date"); p != nil && p.Date != nil {
		if v, err := time.Parse(time.RFC3339, *p.Date); err == nil {
			t.Due = &v
		}
	}
	if p := o.Prop("next_due_date"); p != nil && p.Date != nil {
		if v, err := time.Parse(time.RFC3339, *p.Date); err == nil {
			t.NextDue = &v
		}
	}
	if p := o.Prop("recur_interval"); p != nil && len(p.MultiSelect) > 0 {
		t.IntervalName = p.MultiSelect[0].Name
	}
	return t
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

func trunc(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func fatal(format string, a ...any) {
	fmt.Fprintf(os.Stderr, "anytype-recur: "+format+"\n", a...)
	os.Exit(1)
}
