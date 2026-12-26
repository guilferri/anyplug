package runner

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestRunSuccess(t *testing.T) {
	res := Run(context.Background(), "/bin/sh", []string{"-c", "echo hi"}, nil, time.Minute)
	if res.Err != nil || res.ExitCode != 0 {
		t.Fatalf("Run() = %+v, want exit 0 and no error", res)
	}
	if got := strings.TrimSpace(res.Output); got != "hi" {
		t.Errorf("Output = %q, want %q", got, "hi")
	}
}

func TestRunNonZeroExit(t *testing.T) {
	res := Run(context.Background(), "/bin/sh", []string{"-c", "echo bad >&2; exit 3"}, nil, time.Minute)
	if res.Err != nil || res.ExitCode != 3 {
		t.Fatalf("Run() = %+v, want exit 3 and no error", res)
	}
	if !strings.Contains(res.Output, "bad") {
		t.Errorf("Output = %q, want it to contain %q", res.Output, "bad")
	}
}

func TestRunStartError(t *testing.T) {
	res := Run(context.Background(), "/nonexistent/plugin", nil, nil, time.Minute)
	if res.Err == nil || res.ExitCode != ExitCodeNotRun {
		t.Fatalf("Run() = %+v, want Err set and exit %d", res, ExitCodeNotRun)
	}
}

func TestRunTimeout(t *testing.T) {
	res := Run(context.Background(), "/bin/sh", []string{"-c", "sleep 5"}, nil, 50*time.Millisecond)
	if !res.TimedOut || res.Err == nil || res.ExitCode != ExitCodeNotRun {
		t.Fatalf("Run() = %+v, want TimedOut with Err and exit %d", res, ExitCodeNotRun)
	}
}

func TestRunCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(50 * time.Millisecond)
		cancel()
	}()
	res := Run(ctx, "/bin/sh", []string{"-c", "sleep 5"}, nil, time.Minute)
	if res.TimedOut || !errors.Is(res.Err, context.Canceled) || res.ExitCode != ExitCodeNotRun {
		t.Fatalf("Run() = %+v, want Err context.Canceled and exit %d", res, ExitCodeNotRun)
	}
}

func TestRunDefaultTimeout(t *testing.T) {
	res := Run(context.Background(), "/bin/sh", []string{"-c", "true"}, nil, 0)
	if res.Err != nil || res.ExitCode != 0 {
		t.Fatalf("Run(..., timeout 0) = %+v, want exit 0 and no error", res)
	}
}
