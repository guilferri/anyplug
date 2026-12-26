// Package runner executes one plugin run as a subprocess.
package runner

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"time"
)

// Result is the outcome of one run.
type Result struct {
	ExitCode int
	Duration time.Duration
	Output   string
	TimedOut bool
	Err      error
}

// Run executes execPath with args and env. Output is the combined stdout and
// stderr. A non-zero exit is reported in ExitCode (Err is nil); a failure to
// start or a timeout sets Err.
func Run(ctx context.Context, execPath string, args, env []string, timeout time.Duration) Result {
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(runCtx, execPath, args...)
	cmd.Env = env
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf

	start := time.Now()
	err := cmd.Run()
	res := Result{Duration: time.Since(start), Output: buf.String()}

	if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
		res.TimedOut = true
		res.ExitCode = -1
		res.Err = runCtx.Err()
		return res
	}
	if err == nil {
		res.ExitCode = 0
		return res
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		res.ExitCode = ee.ExitCode()
		return res
	}
	res.ExitCode = -1
	res.Err = err
	return res
}
