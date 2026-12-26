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

func TestLoadSkipsInvalid(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"demo.json": `{"name":"demo","exec":"` + bin + `","every":"1h"}`,
		"bad.json":  `{"name":"Bad Name","exec":"` + bin + `","every":"1h"}`,
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ms, errs := Load(dir)
	if len(ms) != 1 || ms[0].Name != "demo" {
		t.Fatalf("Load() = %+v, want [demo]", ms)
	}
	if len(errs) != 1 {
		t.Fatalf("Load() errors = %v, want 1", errs)
	}
}
