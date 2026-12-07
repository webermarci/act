package act_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/webermarci/act"
)

func TestExecuteWorkflow(t *testing.T) {
	for _, name := range []string{"simple", "sequential", "parallel"} {
		t.Run(name, func(t *testing.T) {
			run := runFixture(t, name)
			requireRunStatus(t, run, act.StatusQueued)

			ctx, cancel := context.WithTimeout(t.Context(), testRunTimeout)
			defer cancel()

			if err := run.Execute(ctx); err != nil {
				t.Fatal(err)
			}

			requireRunStatus(t, run, act.StatusSucceeded)
			for _, id := range run.Config().StepIDs() {
				requireStepStatus(t, run, id, act.StatusSucceeded)
			}
			requireFileContent(t, filepath.Join(run.OutputDir(), "final", "result.txt"), "hello\n")
		})
	}
}

func TestExecuteWorkflowWithFailedStep(t *testing.T) {
	run := runFixture(t, "failure")
	ctx, cancel := context.WithTimeout(t.Context(), testRunTimeout)
	defer cancel()

	if err := run.Execute(ctx); err == nil {
		t.Fatal("expected failure")
	}

	requireRunStatus(t, run, act.StatusFailed)
	requireStepStatus(t, run, "fail", act.StatusFailed)
	requireStepStatus(t, run, "blocked", act.StatusSkipped)
	requireStepStatus(t, run, "independent", act.StatusSucceeded)

	failed, err := run.StepState("fail")
	if err != nil {
		t.Fatal(err)
	}
	if failed.ExitCode == nil || *failed.ExitCode != 7 {
		t.Fatalf("failed step should record exit code 7: %+v", failed)
	}

	requireFileContent(t, filepath.Join(run.StepOutputDir("independent"), "result.txt"), "independent\n")

	_, err = os.Stat(filepath.Join(run.OutputDir(), "independent"))
	requireErrorIs(t, err, os.ErrNotExist)

	_, err = run.ListOutputFiles()
	requireErrorIs(t, err, act.ErrOutputUnavailable)
}

func TestExecuteWorkflowCancellation(t *testing.T) {
	run := runFixture(t, "cancellation")
	marker := filepath.Join(run.StepOutputDir("slow"), "started")

	cancel, done := startRun(t, run)

	waitForRun(t, done, "shell step to start", func() (bool, error) {
		_, err := os.Stat(marker)
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return err == nil, err
	})

	cancel()
	err := waitResult(t, done)

	requireErrorIs(t, err, context.Canceled)
	requireRunStatus(t, run, act.StatusCancelled)
	requireStepStatus(t, run, "slow", act.StatusCancelled)
	requireStepStatus(t, run, "blocked", act.StatusCancelled)
}
