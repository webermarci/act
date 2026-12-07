package act_test

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/webermarci/act"
)

func TestFailQueuedRun(t *testing.T) {
	run := runFixture(t, "simple")

	cause := errors.New("execution environment unavailable")

	if err := run.Fail(cause); err != nil {
		t.Fatal(err)
	}

	state, err := run.State()
	if err != nil {
		t.Fatal(err)
	}

	if state.Status != act.StatusFailed {
		t.Fatalf("unexpected run status: %s", state.Status)
	}

	if state.Error != cause.Error() {
		t.Fatalf("unexpected run error: %q", state.Error)
	}

	if state.StartedAt != nil {
		t.Fatal("queued run must not have a start time")
	}

	if state.FinishedAt == nil {
		t.Fatal("failed run must have a finish time")
	}

	steps, err := run.ListStepStates()
	if err != nil {
		t.Fatal(err)
	}

	for id, step := range steps {
		if step.Status != act.StatusSkipped {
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

		if step.Error != cause.Error() {
			t.Fatalf("unexpected step %q error: %q", id, step.Error)
		}
	}
}

func TestFailInterruptedRun(t *testing.T) {
	run := runFixture(t, "simple")

	started := time.Now().UTC().Add(-time.Minute)

	state, err := run.State()
	if err != nil {
		t.Fatal(err)
	}

	state.Status = act.StatusRunning
	state.StartedAt = &started

	writeTestState(t, run.StatePath(), state)

	step, err := run.StepState("final")
	if err != nil {
		t.Fatal(err)
	}

	step.Status = act.StatusRunning
	step.StartedAt = &started

	writeTestState(t, run.StepStatePath("final"), step)

	cause := errors.New("execution interrupted")

	if err := run.Fail(cause); err != nil {
		t.Fatal(err)
	}

	state, err = run.State()
	if err != nil {
		t.Fatal(err)
	}

	if state.Status != act.StatusFailed {
		t.Fatalf("unexpected run status: %s", state.Status)
	}

	if state.StartedAt == nil || !state.StartedAt.Equal(started) {
		t.Fatal("run start time changed")
	}

	if state.FinishedAt == nil {
		t.Fatal("missing run finish time")
	}

	if state.Error != cause.Error() {
		t.Fatalf("unexpected run error: %q", state.Error)
	}

	step, err = run.StepState("final")
	if err != nil {
		t.Fatal(err)
	}

	if step.Status != act.StatusFailed {
		t.Fatalf("unexpected step status: %s", step.Status)
	}

	if step.StartedAt == nil || !step.StartedAt.Equal(started) {
		t.Fatal("step start time changed")
	}

	if step.FinishedAt == nil {
		t.Fatal("missing step finish time")
	}

	if step.Error != cause.Error() {
		t.Fatalf("unexpected step error: %q", step.Error)
	}
}

func TestFailPreservesTerminalSteps(t *testing.T) {
	statuses := []act.Status{
		act.StatusSucceeded,
		act.StatusFailed,
		act.StatusCancelled,
		act.StatusSkipped,
	}

	for _, status := range statuses {
		t.Run(string(status), func(t *testing.T) {
			run := runFixture(t, "simple")

			state, err := run.State()
			if err != nil {
				t.Fatal(err)
			}

			now := time.Now().UTC()

			state.Status = act.StatusRunning
			state.StartedAt = &now

			writeTestState(t, run.StatePath(), state)

			step, err := run.StepState("final")
			if err != nil {
				t.Fatal(err)
			}

			step.Status = status
			step.FinishedAt = &now

			writeTestState(t, run.StepStatePath("final"), step)

			before := readTestFile(t, run.StepStatePath("final"))

			if err := run.Fail(errors.New("execution interrupted")); err != nil {
				t.Fatal(err)
			}

			after := readTestFile(t, run.StepStatePath("final"))

			if !bytes.Equal(before, after) {
				t.Fatal("terminal step state changed")
			}

			requireRunStatus(t, run, act.StatusFailed)
		})
	}
}

func TestFailRejectsTerminalRun(t *testing.T) {
	statuses := []act.Status{
		act.StatusSucceeded,
		act.StatusFailed,
		act.StatusCancelled,
		act.StatusSkipped,
	}

	for _, status := range statuses {
		t.Run(string(status), func(t *testing.T) {
			run := runFixture(t, "simple")

			state, err := run.State()
			if err != nil {
				t.Fatal(err)
			}

			now := time.Now().UTC()

			state.Status = status
			state.FinishedAt = &now

			writeTestState(t, run.StatePath(), state)

			before := readTestFile(t, run.StatePath())

			err = run.Fail(errors.New("unexpected failure"))

			requireErrorIs(t, err, act.ErrInvalidState)

			after := readTestFile(t, run.StatePath())

			if !bytes.Equal(before, after) {
				t.Fatal("terminal run state changed")
			}
		})
	}
}

func TestFailRejectsActiveRun(t *testing.T) {
	run := runFixture(t, "cancellation")

	cancel, done := startRun(t, run)

	waitRunStatus(t, run, act.StatusRunning, done)

	err := run.Fail(errors.New("unexpected failure"))

	requireErrorIs(t, err, act.ErrRunLocked)

	cancel()

	requireErrorIs(t, waitResult(t, done), context.Canceled)

	requireRunStatus(t, run, act.StatusCancelled)
}

func TestFailRejectsNilCause(t *testing.T) {
	run := runFixture(t, "simple")

	before := readTestFile(t, run.StatePath())

	err := run.Fail(nil)

	requireErrorIs(t, err, act.ErrNilCause)

	after := readTestFile(t, run.StatePath())

	if !bytes.Equal(before, after) {
		t.Fatal("run state changed")
	}

	requireRunStatus(t, run, act.StatusQueued)

	for _, id := range run.Config().StepIDs() {
		requireStepStatus(t, run, id, act.StatusQueued)
	}
}

func TestExecuteFailedRun(t *testing.T) {
	run := runFixture(t, "simple")

	if err := run.Fail(errors.New("execution unavailable")); err != nil {
		t.Fatal(err)
	}

	err := run.Execute(t.Context())

	requireErrorIs(t, err, act.ErrInvalidState)

	requireRunStatus(t, run, act.StatusFailed)
}
