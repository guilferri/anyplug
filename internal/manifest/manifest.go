// Package manifest defines the plugin manifest format used by anyplug.
//
// A plugin is a manifest file (JSON) plus an executable that the manager runs
// on a schedule. The manager owns the Anytype Local API credentials and passes
// them to the plugin through environment variables.
package manifest

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"anyplug/internal/config"
)

// Manifest is one plugin definition, stored as <name>.json.
type Manifest struct {
	Name        string            `json:"name"`
	Aliases     []string          `json:"aliases,omitempty"` // extra CLI names: anyplug <alias> ...
	Version     string            `json:"version,omitempty"`
	Description string            `json:"description,omitempty"`
	Author      string            `json:"author,omitempty"`
	Homepage    string            `json:"homepage,omitempty"`
	License     string            `json:"license,omitempty"`
	Requires    string            `json:"requires,omitempty"`
	Install     string            `json:"install,omitempty"`
	HowTo       string            `json:"howto,omitempty"`
	Exec        string            `json:"exec"`
	Args        []string          `json:"args,omitempty"`
	Every       string            `json:"every,omitempty"` // "1h" or "@hourly" / "@daily" / "@weekly"
	Enabled     *bool             `json:"enabled,omitempty"`
	Timeout     string            `json:"timeout,omitempty"`
	Env         map[string]string `json:"env,omitempty"`

	sourcePath string // file the manifest was loaded from
}

// Source returns the file the manifest was loaded from ("" if built in code).
func (m Manifest) Source() string { return m.sourcePath }

// IsEnabled defaults to true when "enabled" is absent.
func (m Manifest) IsEnabled() bool { return m.Enabled == nil || *m.Enabled }

// TimeoutDuration returns the timeout to apply to one run.
func (m Manifest) TimeoutDuration() time.Duration {
	if m.Timeout == "" {
		return 5 * time.Minute
	}
	d, err := time.ParseDuration(m.Timeout)
	if err != nil || d <= 0 {
		return 5 * time.Minute
	}
	return d
}

// Interval turns Every into a duration. It accepts Go durations ("30m",
// "1h", "24h") and the shorthands @hourly, @daily and @weekly.
func (m Manifest) Interval() (time.Duration, error) {
	s := strings.TrimSpace(m.Every)
	switch strings.ToLower(s) {
	case "@hourly":
		return time.Hour, nil
	case "@daily":
		return 24 * time.Hour, nil
	case "@weekly":
		return 7 * 24 * time.Hour, nil
	case "":
		return 0, errors.New("every is required (e.g. \"1h\", \"@hourly\", \"@daily\")")
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, fmt.Errorf("every %q: %w", s, err)
	}
	if d < time.Minute {
		return 0, fmt.Errorf("every %q is below the 1 minute minimum", s)
	}
	return d, nil
}

var nameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,31}$`)

// ValidName reports whether name is a valid plugin name.
func ValidName(name string) bool { return nameRe.MatchString(name) }

// Validate checks the manifest without touching the filesystem beyond the
// executable's presence.
func (m Manifest) Validate() error {
	if !ValidName(m.Name) {
		return fmt.Errorf("invalid name %q: lowercase letters, digits, - and _ (2-32 chars)", m.Name)
	}
	seen := map[string]bool{m.Name: true}
	for _, a := range m.Aliases {
		if !ValidName(a) || seen[a] {
			return fmt.Errorf("alias %q: must be a valid plugin name, distinct from the name and other aliases", a)
		}
		seen[a] = true
	}
	if strings.TrimSpace(m.Exec) == "" {
		return errors.New("exec is required")
	}
	if _, err := os.Stat(config.ExpandHome(m.Exec)); err != nil {
		return fmt.Errorf("exec %q: %w", m.Exec, err)
	}
	if m.Timeout != "" {
		if d, err := time.ParseDuration(m.Timeout); err != nil || d <= 0 {
			return fmt.Errorf("timeout %q: must be a positive duration like \"2m\"", m.Timeout)
		}
	}
	if _, err := m.Interval(); err != nil {
		return err
	}
	if m.Homepage != "" {
		u, err := url.Parse(m.Homepage)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("homepage %q: must be an http(s) URL", m.Homepage)
		}
	}
	return nil
}

// Load reads every *.json manifest in dir. Invalid files are reported in the
// returned error slice and left out of the result; loading never fails hard.
func Load(dir string) ([]Manifest, []error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, []error{err}
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		names = append(names, e.Name())
	}
	sort.Strings(names)

	var out []Manifest
	var errs []error
	seen := map[string]string{}
	for _, n := range names {
		path := filepath.Join(dir, n)
		b, err := os.ReadFile(path)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", n, err))
			continue
		}
		var m Manifest
		if err := json.Unmarshal(b, &m); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", n, err))
			continue
		}
		if prev, dup := seen[m.Name]; dup {
			errs = append(errs, fmt.Errorf("%s: duplicate plugin name %q (also in %s)", n, m.Name, prev))
			continue
		}
		if err := m.Validate(); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", n, err))
			continue
		}
		m.sourcePath = path
		seen[m.Name] = n
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, errs
}
