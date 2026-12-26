package manifest

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestInterval(t *testing.T) {
	cases := map[string]time.Duration{
		"1h":      time.Hour,
		"30m":     30 * time.Minute,
		"@hourly": time.Hour,
		"@daily":  24 * time.Hour,
		"@weekly": 7 * 24 * time.Hour,
	}
	for in, want := range cases {
		got, err := (Manifest{Every: in}).Interval()
		if err != nil || got != want {
			t.Errorf("Interval(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "ten minutes", "10s"} {
		if _, err := (Manifest{Every: bad}).Interval(); err == nil {
			t.Errorf("Interval(%q) should fail", bad)
		}
	}
}

func ExampleManifest_Interval() {
	d, err := (Manifest{Every: "@daily"}).Interval()
	fmt.Println(d, err)
	// Output: 24h0m0s <nil>
}

func TestTimeoutDuration(t *testing.T) {
	cases := map[string]time.Duration{
		"":      5 * time.Minute,
		"2m":    2 * time.Minute,
		"bogus": 5 * time.Minute,
		"0s":    5 * time.Minute,
		"-1m":   5 * time.Minute,
		"1h30m": 90 * time.Minute,
	}
	for in, want := range cases {
		if got := (Manifest{Timeout: in}).TimeoutDuration(); got != want {
			t.Errorf("TimeoutDuration(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestIsEnabledDefault(t *testing.T) {
	var m Manifest
	if !m.IsEnabled() {
		t.Fatal("enabled should default to true")
	}
	f := false
	if (Manifest{Enabled: &f}).IsEnabled() {
		t.Fatal("explicit false should disable")
	}
}

func TestValidName(t *testing.T) {
	for name, want := range map[string]bool{
		"demo":         true,
		"anytype-2":    true,
		"a_b":          true,
		"":             false,
		"A":            false,
		"Bad Name":     false,
		"../escape":    false,
		"demo/plugin":  false,
		"demo.plugin":  false,
		"0123456789ab": true,
	} {
		if got := ValidName(name); got != want {
			t.Errorf("ValidName(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestValidate(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	valid := Manifest{
		Name: "demo", Exec: bin, Every: "1h", Homepage: "https://example.com/demo",
		Author: "A", License: "MIT", Requires: "anyplug >= 0.1.0", Install: "anyplug add demo.json", HowTo: "Do the thing.",
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("Validate(%+v) error = %v, want nil", valid, err)
	}

	cases := []struct {
		name string
		m    Manifest
	}{
		{"bad name", Manifest{Name: "Bad Name", Exec: bin, Every: "1h"}},
		{"empty exec", Manifest{Name: "demo", Exec: "  ", Every: "1h"}},
		{"missing exec", Manifest{Name: "demo", Exec: filepath.Join(dir, "nope"), Every: "1h"}},
		{"bad timeout", Manifest{Name: "demo", Exec: bin, Every: "1h", Timeout: "soon"}},
		{"negative timeout", Manifest{Name: "demo", Exec: bin, Every: "1h", Timeout: "-1m"}},
		{"missing every", Manifest{Name: "demo", Exec: bin}},
		{"bad homepage", Manifest{Name: "demo", Exec: bin, Every: "1h", Homepage: "not a url"}},
		{"ftp homepage", Manifest{Name: "demo", Exec: bin, Every: "1h", Homepage: "ftp://example.com/x"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if err := c.m.Validate(); err == nil {
				t.Errorf("Validate(%+v) error = nil, want error", c.m)
			}
		})
	}
}

func TestLoadSkipsInvalid(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"demo.json":    `{"name":"demo","exec":"` + bin + `","every":"1h"}`,
		"bad.json":     `{"name":"Bad Name","exec":"` + bin + `","every":"1h"}`,
		"bad2.json":    `{not json`,
		"dup.json":     `{"name":"demo","exec":"` + bin + `","every":"1h"}`,
		"notes.txt":    `ignored`,
		".hidden.json": `{"name":"hidden"}`,
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "sub.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	ms, errs := Load(dir)
	if len(ms) != 1 || ms[0].Name != "demo" {
		t.Fatalf("Load() = %+v, want [demo]", ms)
	}
	if len(errs) != 3 {
		t.Fatalf("Load() errors = %v, want 3 (invalid name, bad JSON, duplicate)", errs)
	}

	missing, errs := Load(filepath.Join(dir, "does-not-exist"))
	if missing != nil || errs != nil {
		t.Errorf("Load(missing) = %v, %v; want nil, nil", missing, errs)
	}
}

func TestLoadUnreadableDir(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	if ms, errs := Load(dir); len(ms) != 0 || len(errs) != 1 {
		t.Errorf("Load(unreadable) = %v, %v; want nil, one error", ms, errs)
	}
}

func TestAliases(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "bin")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	m := Manifest{Name: "demo", Aliases: []string{"dm", "dem-o"}, Exec: bin, Every: "1h"}
	if err := m.Validate(); err != nil {
		t.Fatalf("Validate(aliases) error = %v", err)
	}
	for _, bad := range [][]string{{"demo"}, {"dm", "dm"}, {"Bad Name"}, {""}} {
		m.Aliases = bad
		if err := m.Validate(); err == nil {
			t.Errorf("Validate(aliases %v) error = nil, want alias error", bad)
		}
	}
}
