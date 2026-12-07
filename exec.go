package act

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"
)

func executeProcess(ctx context.Context, dir, logPath string, name string, args ...string) (int, error) {
	log, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return -1, fmt.Errorf("open step log: %w", err)
	}
	defer log.Close()

	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Stdout = log
	cmd.Stderr = log

	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setpgid: true,
	}

	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)

		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}

		return err
	}

	cmd.WaitDelay = 5 * time.Second

	err = cmd.Run()
	exitCode := -1
	if cmd.ProcessState != nil {
		exitCode = cmd.ProcessState.ExitCode()
	}

	if ctx.Err() != nil {
		return exitCode, ctx.Err()
	}

	if err != nil {
		return exitCode, fmt.Errorf("execute %q: %w", name, err)
	}

	return exitCode, nil
}

func (r Run) executeShell(ctx context.Context, id string, command string) (int, error) {
	if _, exists := r.config.Steps[id]; !exists {
		return -1, fmt.Errorf("unknown step %q", id)
	}

	return executeProcess(ctx, r.StepDir(id), r.StepLogPath(id), "/bin/sh", "-e", "-c", command)
}
