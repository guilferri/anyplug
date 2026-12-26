// anyplug — a plugin manager for the Anytype Local API.
//
// Anytype has no in-app plugin system; the Local API is its extension surface.
// anyplug owns the API credentials, discovers plugin manifests and runs each
// plugin's executable on its schedule, recording every run.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"anyplug/internal/anclient"
	"anyplug/internal/config"
	"anyplug/internal/manifest"
	"anyplug/internal/runner"
	"anyplug/internal/schedule"
	"anyplug/internal/state"
)

const version = "0.1.0"

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		usage()
		os.Exit(2)
	}
	switch args[0] {
	case "list", "status":
		cmdList(args[1:])
	case "run":
		cmdRun(args[1:])
	case "daemon":
		cmdDaemon(args[1:])
	case "add":
		cmdAdd(args[1:])
	case "rm", "remove":
		cmdRm(args[1:])
	case "version", "--version", "-v":
		fmt.Println("anyplug", version)
	case "help", "-h", "--help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "anyplug: unknown command %q\n\n", args[0])
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `anyplug — plugin manager for the Anytype Local API

Usage:
  anyplug list                         list plugins and their last run
  anyplug run <name> | --all           run one plugin (or every enabled one) now
  anyplug daemon [--tick 30s] [--once] run the scheduler loop
  anyplug add <manifest.json>          install a plugin manifest
  anyplug rm <name>                    remove a plugin manifest
  anyplug version

Common flags:
  --config PATH        config file (default ~/.config/anyplug/config.json)
  --plugins-dir DIR    plugin manifests (default ~/.config/anyplug/plugins)
  --state-dir DIR      state + log (default ~/.local/state/anyplug)

Config (config.json):
  {"api_url":"http://127.0.0.1:31009","space_id":"<space>","key_file":"~/.config/anyplug/anytype.key"}

Plugins receive ANYTYPE_API_URL, ANYTYPE_API_KEY, ANYTYPE_SPACE_ID,
ANYPLUG=1 and ANYPLUG_PLUGIN=<name> in their environment.
`)
}

// --- shared helpers ------------------------------------------------------

type commonFlags struct {
	configPath string
	pluginsDir string
	stateDir   string
}

func addCommon(fs *flag.FlagSet, c *commonFlags) {
	fs.StringVar(&c.configPath, "config", config.DefaultPath(), "config file")
	fs.StringVar(&c.pluginsDir, "plugins-dir", config.PluginsDir(), "plugin manifest directory")
	fs.StringVar(&c.stateDir, "state-dir", config.StateDir(), "state directory")
}

// effectiveConfig loads config.json and applies environment overrides.
func effectiveConfig(path string) (*config.Config, error) {
	cfg, err := config.Load(path)
	if err != nil {
		return cfg, err
	}
	if v := os.Getenv("ANYTYPE_API_URL"); v != "" {
		cfg.APIURL = v
	}
	if v := os.Getenv("ANYTYPE_SPACE_ID"); v != "" {
		cfg.SpaceID = v
	}
	if cfg.APIURL == "" {
		cfg.APIURL = anclient.DefaultBaseURL
	}
	return cfg, nil
}

// pluginEnv builds the environment for one plugin run: the manager's env plus
// the manifest's env plus the Anytype credentials.
func pluginEnv(cfg *config.Config, m manifest.Manifest) []string {
	env := os.Environ()
	for k, v := range m.Env {
		env = append(env, k+"="+v)
	}
	env = append(env, "ANYPLUG=1", "ANYPLUG_PLUGIN="+m.Name)
	if cfg.APIURL != "" {
		env = append(env, "ANYTYPE_API_URL="+cfg.APIURL)
	}
	if cfg.SpaceID != "" {
		env = append(env, "ANYTYPE_SPACE_ID="+cfg.SpaceID)
	}
	if k, err := cfg.Key(); err == nil && k != "" {
		env = append(env, "ANYTYPE_API_KEY="+k)
	}
	return env
}

type logEntry struct {
	Time       string `json:"time"`
	Plugin     string `json:"plugin"`
	Exit       int    `json:"exit"`
	DurationMs int64  `json:"duration_ms"`
	Output     string `json:"output,omitempty"`
}

func appendLog(stateDir string, m manifest.Manifest, res runner.Result) {
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		return
	}
	e := logEntry{
		Time:       time.Now().UTC().Format(time.RFC3339),
		Plugin:     m.Name,
		Exit:       res.ExitCode,
		DurationMs: res.Duration.Milliseconds(),
		Output:     truncate(res.Output, 4000),
	}
	b, err := json.Marshal(e)
	if err != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(stateDir, "log.jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	f.Write(append(b, '\n'))
}

func runOne(ctx context.Context, cfg *config.Config, st *state.State, stateDir string, m manifest.Manifest) runner.Result {
	res := runner.Run(ctx, manifest.ExpandHome(m.Exec), m.Args, pluginEnv(cfg, m), m.TimeoutDuration())
	now := time.Now()
	ps := st.Get(m.Name)
	ps.LastRun = &now
	ps.LastExit = res.ExitCode
	ps.LastDurationMs = res.Duration.Milliseconds()
	ps.LastMessage = truncate(strings.TrimSpace(res.Output), 300)
	appendLog(stateDir, m, res)
	return res
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

func short(s string) string {
	if len(s) <= 8 {
		return s
	}
	if i := strings.Index(s, "."); i > 0 {
		s = s[i+1:] // the readable suffix of an anytype space id
	}
	if len(s) > 14 {
		return s[:14]
	}
	return s
}

// --- list ----------------------------------------------------------------

func cmdList(args []string) {
	fs := flag.NewFlagSet("list", flag.ExitOnError)
	var c commonFlags
	addCommon(fs, &c)
	fs.Parse(args)

	cfg, err := effectiveConfig(c.configPath)
	if err != nil {
		fatal("config: %v", err)
	}
	ms, problems := manifest.Load(c.pluginsDir)
	st := state.Load(filepath.Join(c.stateDir, "state.json"))

	key, _ := cfg.Key()
	keyState := "missing"
	if key != "" {
		keyState = "set"
	}
	fmt.Printf("anyplug %s · api %s · space %s · key %s\n", version, cfg.APIURL, short(cfg.SpaceID), keyState)
	if len(problems) > 0 {
		for _, p := range problems {
			fmt.Fprintln(os.Stderr, "  problem:", p)
		}
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(w, "PLUGIN\tON\tEVERY\tLAST RUN\tEXIT\tNEXT RUN\tDESCRIPTION")
	for _, m := range ms {
		iv, _ := m.Interval()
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
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n", m.Name, on, humanInterval(iv), last, exit, next, m.Description)
	}
	w.Flush()
	if len(ms) == 0 {
		fmt.Println("\nno plugins installed — add one with: anyplug add <manifest.json>")
	}
}

func humanInterval(d time.Duration) string {
	switch d {
	case time.Hour:
		return "@hourly"
	case 24 * time.Hour:
		return "@daily"
	case 7 * 24 * time.Hour:
		return "@weekly"
	}
	return d.String()
}

// --- run -----------------------------------------------------------------

func cmdRun(args []string) {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	var c commonFlags
	addCommon(fs, &c)
	all := fs.Bool("all", false, "run every enabled plugin")
	fs.Parse(args)

	cfg, err := effectiveConfig(c.configPath)
	if err != nil {
		fatal("config: %v", err)
	}
	ms, _ := manifest.Load(c.pluginsDir)
	byName := map[string]manifest.Manifest{}
	for _, m := range ms {
		byName[m.Name] = m
	}
	var targets []manifest.Manifest
	if *all {
		for _, m := range ms {
			if m.IsEnabled() {
				targets = append(targets, m)
			}
		}
	} else {
		if fs.NArg() != 1 {
			fatal("usage: anyplug run <name> | --all")
		}
		m, ok := byName[fs.Arg(0)]
		if !ok {
			fatal("no such plugin %q", fs.Arg(0))
		}
		targets = []manifest.Manifest{m}
	}
	if len(targets) == 0 {
		fmt.Println("no plugins to run")
		return
	}

	stPath := filepath.Join(c.stateDir, "state.json")
	st := state.Load(stPath)
	ctx := context.Background()
	code := 0
	for _, m := range targets {
		start := time.Now()
		res := runOne(ctx, cfg, st, c.stateDir, m)
		if res.Err != nil || res.ExitCode != 0 {
			code = 1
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
		fmt.Fprintln(os.Stderr, "state save:", err)
	}
	if code != 0 {
		os.Exit(code)
	}
}

// --- daemon --------------------------------------------------------------

func cmdDaemon(args []string) {
	fs := flag.NewFlagSet("daemon", flag.ExitOnError)
	var c commonFlags
	addCommon(fs, &c)
	tick := fs.Duration("tick", 30*time.Second, "how often to look for due plugins")
	once := fs.Bool("once", false, "check once and exit (for tests/systemd timers)")
	fs.Parse(args)

	cfg, err := effectiveConfig(c.configPath)
	if err != nil {
		fatal("config: %v", err)
	}
	stPath := filepath.Join(c.stateDir, "state.json")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// First pass for announcements, then tick.
	ms, problems := manifest.Load(c.pluginsDir)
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
			res := runOne(ctx, cfg, st, c.stateDir, m)
			status := "ok"
			if res.ExitCode != 0 || res.Err != nil {
				status = fmt.Sprintf("exit %d", res.ExitCode)
				if res.TimedOut {
					status = "timeout"
				}
			}
			msg := ""
			if line := firstLine(res.Output); line != "" {
				msg = " — " + line
			}
			fmt.Printf("%s  %-12s %s (%s)%s\n", time.Now().Format("2006-01-02 15:04:05"), m.Name, status, res.Duration.Round(time.Millisecond), msg)
			if err := st.Save(stPath); err != nil {
				fmt.Fprintln(os.Stderr, "state save:", err)
			}
		}
	}

	check()
	if *once {
		return
	}
	t := time.NewTicker(*tick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			fmt.Println("anyplug daemon: stopping")
			return
		case <-t.C:
			check()
		}
	}
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return truncate(s, 120)
}

// --- add / rm ------------------------------------------------------------

func cmdAdd(args []string) {
	fs := flag.NewFlagSet("add", flag.ExitOnError)
	var c commonFlags
	addCommon(fs, &c)
	fs.Parse(args)
	if fs.NArg() != 1 {
		fatal("usage: anyplug add <manifest.json>")
	}
	src := fs.Arg(0)
	b, err := os.ReadFile(src)
	if err != nil {
		fatal("read %s: %v", src, err)
	}
	var m manifest.Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		fatal("parse %s: %v", src, err)
	}
	if err := m.Validate(); err != nil {
		fatal("invalid manifest: %v", err)
	}
	if err := os.MkdirAll(c.pluginsDir, 0o755); err != nil {
		fatal("%v", err)
	}
	dst := filepath.Join(c.pluginsDir, m.Name+".json")
	if err := os.WriteFile(dst, b, 0o644); err != nil {
		fatal("write %s: %v", dst, err)
	}
	fmt.Printf("installed %s → %s\n", m.Name, dst)
}

func cmdRm(args []string) {
	fs := flag.NewFlagSet("rm", flag.ExitOnError)
	var c commonFlags
	addCommon(fs, &c)
	fs.Parse(args)
	if fs.NArg() != 1 {
		fatal("usage: anyplug rm <name>")
	}
	p := filepath.Join(c.pluginsDir, fs.Arg(0)+".json")
	if err := os.Remove(p); err != nil {
		fatal("%v", err)
	}
	fmt.Println("removed", p)
}

func fatal(format string, a ...any) {
	fmt.Fprintf(os.Stderr, "anyplug: "+format+"\n", a...)
	os.Exit(1)
}
