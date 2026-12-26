package manifest

import (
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

func TestLoadSkipsInvalid(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	good := `{"name":"demo","exec":"` + bin + `","every":"1h"}`
	bad := `{"name":"Bad Name","exec":"` + bin + `","every":"1h"}`
	os.WriteFile(filepath.Join(dir, "demo.json"), []byte(good), 0o644)
	os.WriteFile(filepath.Join(dir, "bad.json"), []byte(bad), 0o644)
	ms, errs := Load(dir)
	if len(ms) != 1 || ms[0].Name != "demo" {
		t.Fatalf("got %+v", ms)
	}
	if len(errs) != 1 {
		t.Fatalf("want 1 error, got %v", errs)
	}
}
