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
	"errors"
	"flag"
	"fmt"
	"io"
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
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "anytype-recur: %v\n", err)
		os.Exit(1)
	}
}

type options struct {
	dryRun  bool
	quiet   bool
	url     string
	space   string
	key     string
	keyFile string
	typeKey string
}

// parseFlags reads the plugin's flags.
func parseFlags(args []string, stderr io.Writer) (options, error) {
	var o options
	fs := flag.NewFlagSet("anytype-recur", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.BoolVar(&o.dryRun, "dry-run", false, "print what would change, write nothing")
	fs.StringVar(&o.url, "url", "", "Anytype Local API base URL (env ANYTYPE_API_URL)")
	fs.StringVar(&o.space, "space", "", "space id (env ANYTYPE_SPACE_ID)")
	fs.StringVar(&o.key, "key", "", "API key (env ANYTYPE_API_KEY)")
	fs.StringVar(&o.keyFile, "key-file", "", "file holding the API key (env ANYTYPE_API_KEY_FILE)")
	fs.StringVar(&o.typeKey, "type", "task", "object type key to scan")
	fs.BoolVar(&o.quiet, "quiet", false, "only print the summary")
	if err := fs.Parse(args); err != nil {
		return options{}, err
	}
	return o, nil
}

// conn is the resolved Anytype connection for one plugin invocation.
type conn struct {
	base    string
	spaceID string
	apiKey  string
}

// resolveConn turns flags, environment variables and config.json into a
// connection (flags win over env, env over config).
func resolveConn(o options) (conn, error) {
	cfgPath, err := config.DefaultPath()
	if err != nil {
		return conn{}, fmt.Errorf("config path: %w", err)
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return conn{}, fmt.Errorf("config: %w", err)
	}
	c := conn{
		base:    firstNonEmpty(o.url, os.Getenv("ANYTYPE_API_URL"), cfg.APIURL, anclient.DefaultBaseURL),
		spaceID: firstNonEmpty(o.space, os.Getenv("ANYTYPE_SPACE_ID"), cfg.SpaceID),
		apiKey:  firstNonEmpty(o.key, os.Getenv("ANYTYPE_API_KEY")),
	}
	if c.apiKey == "" {
		if f := firstNonEmpty(o.keyFile, os.Getenv("ANYTYPE_API_KEY_FILE"), cfg.KeyFile); f != "" {
			b, err := os.ReadFile(config.ExpandHome(f))
			if err != nil {
				return conn{}, fmt.Errorf("read key file: %w", err)
			}
			c.apiKey = strings.TrimSpace(string(b))
		} else {
			c.apiKey = cfg.APIKey
		}
	}
	if c.spaceID == "" {
		return conn{}, errors.New("no space id: pass --space or set ANYTYPE_SPACE_ID")
	}
	if c.apiKey == "" {
		return conn{}, errors.New("no API key: pass --key / --key-file or set ANYTYPE_API_KEY")
	}
	return c, nil
}

// recurrenceProps are the task properties anytype-recur reads and writes.
var recurrenceProps = []anclient.PropertyDef{
	{Key: "recurrent", Name: "Recurrent", Format: "checkbox"},
	{Key: "recur_interval", Name: "Recur interval", Format: "multi_select", Options: []anclient.OptionDef{
		{Name: "Day(s)"}, {Name: "Week(s)"}, {Name: "Month(s)"}, {Name: "Year(s)"},
	}},
	{Key: "next_due_date", Name: "Next due date", Format: "date"},
}

// runInit makes the space ready for the plugin: ensures the three properties
// exist, the task type lists them as fields, and the interval property carries
// every supported option. It is idempotent and safe to re-run.
func runInit(args []string, stdout, stderr io.Writer) error {
	o, err := parseFlags(args, stderr)
	if err != nil {
		return err
	}
	c, err := resolveConn(o)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	cl := anclient.New(c.base, c.apiKey, c.spaceID)

	hasType, err := cl.HasType(ctx, o.typeKey)
	if err != nil {
		return fmt.Errorf("type %s: %w", o.typeKey, err)
	}
	if !hasType {
		return fmt.Errorf("type %q not found in space %s", o.typeKey, c.spaceID)
	}

	created := 0
	for _, p := range recurrenceProps {
		has, err := cl.HasProperty(ctx, p.Key)
		if err != nil {
			return fmt.Errorf("properties: %w", err)
		}
		if has {
			continue
		}
		if err := cl.CreateProperty(ctx, p); err != nil {
			return fmt.Errorf("create property %s: %w", p.Key, err)
		}
		created++
	}

	keys, err := cl.TypePropertyKeys(ctx, o.typeKey)
	if err != nil {
		return fmt.Errorf("type fields: %w", err)
	}
	have := make(map[string]bool, len(keys))
	for _, k := range keys {
		have[k] = true
	}
	var missing []string
	for _, p := range recurrenceProps {
		if !have[p.Key] {
			missing = append(missing, p.Key)
		}
	}
	fieldsAdded := 0
	if len(missing) > 0 {
		if err := cl.AddTypeProperties(ctx, o.typeKey, missing); err != nil {
			return fmt.Errorf("add type fields: %w", err)
		}
		fieldsAdded = len(missing)
	}

	optionsExtended := 0
	for _, p := range recurrenceProps {
		if len(p.Options) == 0 {
			continue
		}
		added, err := cl.AddMissingOptions(ctx, o.typeKey, p)
		if err != nil {
			return fmt.Errorf("options %s: %w", p.Key, err)
		}
		if added {
			optionsExtended++
		}
	}

	fmt.Fprintf(stdout, "anytype-recur init — space %s, type %s\n", c.spaceID, o.typeKey)
	fmt.Fprintf(stdout, "  properties created: %d, type fields added: %d, option sets extended: %d\n", created, fieldsAdded, optionsExtended)
	if created == 0 && fieldsAdded == 0 && optionsExtended == 0 {
		fmt.Fprintln(stdout, "  already initialized")
	}
	return nil
}

func run(args []string, stdout, stderr io.Writer) error {
	if len(args) > 0 && args[0] == "init" {
		return runInit(args[1:], stdout, stderr)
	}
	if len(args) > 0 && args[0] == "run" {
		args = args[1:]
	}
	o, err := parseFlags(args, stderr)
	if err != nil {
		return err
	}

	c, err := resolveConn(o)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	cl := anclient.New(c.base, c.apiKey, c.spaceID)
	rows, err := cl.SearchTasks(ctx, o.typeKey)
	if err != nil {
		return fmt.Errorf("search tasks: %w", err)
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
	if !o.quiet {
		fmt.Fprintf(stdout, "anytype-recur %s — %d task(s) scanned, %d recurring, %d to roll, %d skipped\n",
			now.Format("2006-01-02 15:04"), len(tasks), len(acts), toRoll, skipped)
	}

	failed := 0
	for _, a := range acts {
		if !a.Roll {
			if !o.quiet {
				fmt.Fprintf(stdout, "  skip  %-28s %s\n", text.Truncate(a.Task.Name, 27), a.Reason)
			}
			continue
		}
		due := a.NewDue.Format("2006-01-02")
		next := a.NewNext.Format("2006-01-02")
		if o.dryRun {
			if !o.quiet {
				fmt.Fprintf(stdout, "  would roll  %-22s due %s → %s, next %s\n", text.Truncate(a.Task.Name, 21), fmtDate(a.Task.Due), due, next)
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
			fmt.Fprintf(stderr, "  FAILED  %s: %v\n", a.Task.Name, err)
			continue
		}
		if !o.quiet {
			fmt.Fprintf(stdout, "  rolled  %-28s due %s → %s, next %s\n", text.Truncate(a.Task.Name, 27), fmtDate(a.Task.Due), due, next)
		}
	}
	fmt.Fprintln(stdout, summaryLine(toRoll, failed, o.dryRun))
	if failed > 0 {
		return fmt.Errorf("%d task(s) failed", failed)
	}
	return nil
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
