// Package manager holds what every anyplug command shares: the settings
// resolved from the root command's persistent flags, the Anytype credentials
// handed to plugins, the plugin runner and the run log.
package manager

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"anyplug/internal/anclient"
	"anyplug/internal/config"
	"anyplug/internal/manifest"
	"anyplug/internal/publish"
	"anyplug/internal/runner"
	"anyplug/internal/state"
	"anyplug/internal/text"
)

// Version is stamped at build time:
//
//	-ldflags "-X anyplug/internal/manager.Version=<version>"
var Version = "0.1.0"

// Settings are the paths shared by every command. cmd/root.go binds its
// persistent flags to Active.
type Settings struct {
	ConfigPath string
	PluginsDir string
	StateDir   string
}

// Active is the Settings every command uses; cmd/root.go fills it in init.
var Active Settings

// DefaultSettings resolves the default paths. It fails when a path needs the
// home directory and none is available.
func DefaultSettings() (Settings, error) {
	cfgPath, err := config.DefaultPath()
	if err != nil {
		return Settings{}, err
	}
	plugins, err := config.PluginsDir()
	if err != nil {
		return Settings{}, err
	}
	stateDir, err := config.StateDir()
	if err != nil {
		return Settings{}, err
	}
	return Settings{ConfigPath: cfgPath, PluginsDir: plugins, StateDir: stateDir}, nil
}

// Config loads config.json and applies the ANYTYPE_* environment overrides.
func (s Settings) Config() (*config.Config, error) {
	cfg, err := config.Load(s.ConfigPath)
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

// Plugins loads the plugin manifests in PluginsDir.
func (s Settings) Plugins() ([]manifest.Manifest, []error) {
	return manifest.Load(s.PluginsDir)
}

// Publisher returns the Anytype publisher for the configured publish space, or
// nil when publishing is not configured.
func (s Settings) Publisher(cfg *config.Config) (*publish.Client, error) {
	if cfg.Publish == nil || cfg.Publish.SpaceID == "" {
		return nil, nil
	}
	key, err := cfg.Key()
	if err != nil {
		return nil, fmt.Errorf("api key: %w", err)
	}
	if key == "" {
		return nil, errors.New("publish space configured but no API key")
	}
	return publish.New(anclient.New(cfg.APIURL, key, cfg.Publish.SpaceID), cfg.Publish), nil
}

// SetPluginEnabled writes the "enabled" flag into the plugin's manifest file,
// keeping the other fields as the user wrote them.
func (s Settings) SetPluginEnabled(m manifest.Manifest, enabled bool) error {
	path := m.Source()
	if path == "" {
		path = filepath.Join(s.PluginsDir, m.Name+".json")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var raw map[string]any
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	raw["enabled"] = enabled
	out, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(out, '\n'), 0o644)
}

// StatePath is state.json inside StateDir.
func (s Settings) StatePath() string {
	return filepath.Join(s.StateDir, "state.json")
}

// PluginEnv builds the environment for one plugin run: the manager's env plus
// the manifest's env plus the Anytype credentials.
func (s Settings) PluginEnv(cfg *config.Config, m manifest.Manifest) []string {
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
	if k, err := cfg.Key(); err != nil {
		fmt.Fprintln(os.Stderr, "anyplug: api key:", err)
	} else if k != "" {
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

// AppendLog appends one run record to log.jsonl in StateDir.
func (s Settings) AppendLog(m manifest.Manifest, res runner.Result) error {
	if err := os.MkdirAll(s.StateDir, 0o755); err != nil {
		return err
	}
	e := logEntry{
		Time:       time.Now().UTC().Format(time.RFC3339),
		Plugin:     m.Name,
		Exit:       res.ExitCode,
		DurationMs: res.Duration.Milliseconds(),
		Output:     text.Truncate(res.Output, 4000),
	}
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(s.StateDir, "log.jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(append(b, '\n')); err != nil {
		return errors.Join(err, f.Close())
	}
	return f.Close()
}

// RunOne runs one plugin, records the run in st, appends the log and mirrors
// the result into the Anytype space when publishing is configured.
func (s Settings) RunOne(ctx context.Context, cfg *config.Config, st *state.State, m manifest.Manifest) runner.Result {
	res := runner.Run(ctx, config.ExpandHome(m.Exec), m.Args, s.PluginEnv(cfg, m), m.TimeoutDuration())
	now := time.Now()
	ps := st.Get(m.Name)
	ps.LastRun = &now
	ps.LastExit = res.ExitCode
	ps.LastDurationMs = res.Duration.Milliseconds()
	ps.LastMessage = text.Truncate(strings.TrimSpace(res.Output), 300)
	ps.LastStatus = statusOf(res)
	ps.LastOutput = text.Truncate(strings.TrimSpace(res.Output), 2000)
	if err := s.AppendLog(m, res); err != nil {
		fmt.Fprintln(os.Stderr, "anyplug: append log:", err)
	}
	if pub, err := s.Publisher(cfg); err != nil {
		fmt.Fprintln(os.Stderr, "anyplug: publish:", err)
	} else if pub != nil {
		if _, err := pub.Publish(ctx, "", m, ps); err != nil {
			fmt.Fprintln(os.Stderr, "anyplug: publish:", err)
		}
	}
	return res
}

// RunCLI runs the plugin executable with the given arguments, streaming its
// stdin/stdout/stderr. anyplug's plugin subcommands (`anyplug <plugin> ...`)
// use it to expose each plugin's own CLI.
func (s Settings) RunCLI(ctx context.Context, cfg *config.Config, m manifest.Manifest, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	cmd := exec.CommandContext(ctx, config.ExpandHome(m.Exec), args...)
	cmd.Env = s.PluginEnv(cfg, m)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w", m.Name, err)
	}
	return nil
}

// statusOf maps a run result to the word published in plugin_status.
func statusOf(res runner.Result) string {
	switch {
	case res.TimedOut:
		return state.StatusTimeout
	case res.ExitCode == 0 && res.Err == nil:
		return state.StatusOK
	default:
		return state.StatusFailed
	}
}

// Short returns the readable suffix of a long Anytype space id.
func Short(s string) string {
	if len(s) <= 8 {
		return s
	}
	if i := strings.Index(s, "."); i > 0 {
		s = s[i+1:]
	}
	if len(s) > 14 {
		return s[:14]
	}
	return s
}

// HumanInterval renders well-known intervals as the shorthand the manifest
// accepts ("@hourly" rather than "1h0m0s").
func HumanInterval(d time.Duration) string {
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
