package act_test

import (
	"errors"
	"testing"

	"github.com/webermarci/act"
)

func TestCancelQueuedRun(t *testing.T) {
	run := runFixture(t, "interactive")

	if err := run.Cancel(); err != nil {
		t.Fatal(err)
	}

	state, err := run.State()
	if err != nil {
		t.Fatal(err)
	}

	if state.Status != act.StatusCancelled {
		t.Fatalf("unexpected run status: %s", state.Status)
	}

	if state.StartedAt != nil {
		t.Fatal("cancelled queued run must not have a start time")
	}

	if state.FinishedAt == nil {
		t.Fatal("cancelled run must have a finish time")
	}

	steps, err := run.ListStepStates()
	if err != nil {
		t.Fatal(err)
	}

	for id, step := range steps {
		if step.Status != act.StatusCancelled {
			t.Fatalf("unexpected step %q status: %s", id, step.Status)
		}

		if step.StartedAt != nil {
			t.Fatalf("step %q must not have a start time", id)
		}

		if step.FinishedAt == nil {
			t.Fatalf("step %q must have a finish time", id)
		}

		if step.ExitCode != nil {
			t.Fatalf("step %q must not have an exit code", id)
		}
	}
}

func TestCancelAlreadyCancelledRun(t *testing.T) {
	run := runFixture(t, "interactive")

	if err := run.Cancel(); err != nil {
		t.Fatal(err)
	}

	if err := run.Cancel(); !errors.Is(err, act.ErrInvalidState) {
		t.Fatalf("expected ErrInvalidState, got %v", err)
	}
}

func TestExecuteCancelledRun(t *testing.T) {
	run := runFixture(t, "interactive")

	if err := run.Cancel(); err != nil {
		t.Fatal(err)
	}

	err := run.Execute(t.Context())
	if !errors.Is(err, act.ErrInvalidState) {
		t.Fatalf("expected ErrInvalidState, got %v", err)
	}

	requireRunStatus(t, run, act.StatusCancelled)
}

func TestCancelRunningRun(t *testing.T) {
	run := runFixture(t, "interactive")

	cancel, done := startRun(t, run)

	waitRunStatus(t, run, act.StatusRunning, done)

	if err := run.Cancel(); !errors.Is(err, act.ErrRunLocked) {
		t.Fatalf("expected ErrRunLocked, got %v", err)
	}

	cancel()

	_ = waitResult(t, done)

	requireRunStatus(t, run, act.StatusCancelled)
}

func TestCleanupCancelledQueuedRun(t *testing.T) {
	run := runFixture(t, "interactive")

	if err := run.Cancel(); err != nil {
		t.Fatal(err)
	}

	if err := run.Cleanup(); err != nil {
		t.Fatal(err)
	}

	requireRunStatus(t, run, act.StatusCancelled)
}

func TestDeleteCancelledQueuedRun(t *testing.T) {
	run := runFixture(t, "interactive")

	if err := run.Cancel(); err != nil {
		t.Fatal(err)
	}

	if err := run.Delete(); err != nil {
		t.Fatal(err)
	}
}
