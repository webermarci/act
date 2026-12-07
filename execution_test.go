package act_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/webermarci/act"
)

func TestExecuteRejectsNonQueuedRun(t *testing.T) {
	statuses := []act.Status{
		act.StatusRunning,
		act.StatusSucceeded,
		act.StatusFailed,
		act.StatusCancelled,
		act.StatusSkipped,
	}

	for _, want := range statuses {
		t.Run(string(want), func(t *testing.T) {
			r := runFixture(t, "simple")

			state, err := r.State()
			if err != nil {
				t.Fatal(err)
			}

			now := time.Now().UTC()
			state.Status = want
			state.StartedAt = &now
			if want.IsTerminal() {
				state.FinishedAt = &now
			}

			writeTestState(t, r.StatePath(), state)

			output := filepath.Join(r.StepOutputDir("final"), "result.txt")
			if err := os.WriteFile(output, []byte("existing output\n"), 0600); err != nil {
				t.Fatal(err)
			}

			paths := []string{
				r.StatePath(),
				r.StepStatePath("final"),
				output,
			}

			before := make(map[string][]byte, len(paths))
			for _, path := range paths {
				before[path] = readTestFile(t, path)
			}

			ctx, cancel := context.WithTimeout(t.Context(), testWaitTimeout)
			defer cancel()

			err = r.Execute(ctx)

			requireErrorIs(t, err, act.ErrInvalidState)

			for _, path := range paths {
				after := readTestFile(t, path)
				if !bytes.Equal(before[path], after) {
					t.Fatalf("file changed: %s", path)
				}
			}

			requireRunStatus(t, r, want)
			requireStepStatus(t, r, "final", act.StatusQueued)
		})
	}
}

func TestExecuteRejectsNonQueuedStep(t *testing.T) {
	r := runFixture(t, "simple")

	step, err := r.StepState("final")
	if err != nil {
		t.Fatal(err)
	}

	step.Status = act.StatusRunning
	writeTestState(t, r.StepStatePath("final"), step)
	before := readTestFile(t, r.StatePath())

	ctx, cancel := context.WithTimeout(t.Context(), testWaitTimeout)
	defer cancel()

	err = r.Execute(ctx)

	requireErrorIs(t, err, act.ErrInvalidState)
	if after := readTestFile(t, r.StatePath()); !bytes.Equal(before, after) {
		t.Fatal("run state changed")
	}

	requireRunStatus(t, r, act.StatusQueued)
	requireStepStatus(t, r, "final", act.StatusRunning)
}

func TestExecuteRejectsConcurrentRun(t *testing.T) {
	task := taskFixture(t, t.TempDir(), "cancellation")
	r := createTestRun(t, task, "")

	cancel, done := startRun(t, r)
	waitRunStatus(t, r, act.StatusRunning, done)

	other, err := task.LoadRun(r.ID)
	if err != nil {
		t.Fatal(err)
	}

	err = other.Execute(t.Context())

	requireErrorIs(t, err, act.ErrRunLocked)

	cancel()
	requireErrorIs(t, waitResult(t, done), context.Canceled)
}

func TestStepLogRejectsSymlink(t *testing.T) {
	r := runFixture(t, "simple")
	id := r.Config().StepIDs()[0]
	target := filepath.Join(t.TempDir(), "private")

	if err := os.WriteFile(target, []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, r.StepLogPath(id)); err != nil {
		t.Fatal(err)
	}

	file, err := r.OpenStepLog(id)

	if err == nil {
		file.Close()
		t.Fatal("symlink accepted")
	}
}
