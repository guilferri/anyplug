// Package runner executes one plugin run as a subprocess.
package runner

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"time"
)

// ExitCodeNotRun is the ExitCode of a run that never produced an exit status:
// a failure to start, a timeout or a cancelled context (Err is set).
const ExitCodeNotRun = -1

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
// start, a timeout or a cancelled ctx sets Err and ExitCodeNotRun.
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

	switch {
	case errors.Is(runCtx.Err(), context.DeadlineExceeded):
		res.TimedOut = true
		res.ExitCode = ExitCodeNotRun
		res.Err = runCtx.Err()
	case runCtx.Err() != nil:
		res.ExitCode = ExitCodeNotRun
		res.Err = runCtx.Err()
	case err == nil:
		res.ExitCode = 0
	default:
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			res.ExitCode = ee.ExitCode()
		} else {
			res.ExitCode = ExitCodeNotRun
			res.Err = err
		}
	}
	return res
}
