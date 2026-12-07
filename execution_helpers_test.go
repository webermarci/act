package act_test

import (
	"context"
	"testing"
	"time"

	"github.com/webermarci/act"
)

const (
	testRunTimeout  = 10 * time.Second
	testWaitTimeout = 5 * time.Second
)

func startRun(t *testing.T, run *act.Run) (context.CancelFunc, <-chan error) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), testRunTimeout)
	done := make(chan error, 1)
	stopped := make(chan struct{})

	go func() {
		defer close(stopped)
		done <- run.Execute(ctx)
	}()

	t.Cleanup(func() {
		cancel()

		select {
		case <-stopped:
		case <-time.After(testWaitTimeout):
			t.Error("run did not stop after cancellation")
		}
	})

	return cancel, done
}

func waitResult(t *testing.T, done <-chan error) error {
	t.Helper()

	select {
	case err := <-done:
		return err
	case <-time.After(testWaitTimeout):
		t.Fatal("timed out waiting for result")
		return nil
	}
}

func waitRunStatus(t *testing.T, r *act.Run, want act.Status, done <-chan error) {
	t.Helper()

	waitForRun(t, done, "run status "+string(want), func() (bool, error) {
		state, err := r.State()
		return state.Status == want, err
	})
}

func waitForRun(t *testing.T, done <-chan error, description string, ready func() (bool, error)) {
	t.Helper()

	deadline := time.NewTimer(testWaitTimeout)
	defer deadline.Stop()

	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()

	for {
		ok, err := ready()
		if err != nil {
			t.Fatal(err)
		}
		if ok {
			return
		}

		select {
		case err := <-done:
			t.Fatalf("run ended before %s: %v", description, err)
		case <-deadline.C:
			t.Fatalf("timeout waiting for %s", description)
		case <-tick.C:
		}
	}
}

func requireRunStatus(t *testing.T, r *act.Run, want act.Status) {
	t.Helper()

	s, err := r.State()
	if err != nil {
		t.Fatal(err)
	}
	if s.Status != want {
		t.Fatalf("run status: %s, want %s (%s)", s.Status, want, s.Error)
	}
}

func requireStepStatus(t *testing.T, r *act.Run, id string, want act.Status) {
	t.Helper()

	s, err := r.StepState(id)
	if err != nil {
		t.Fatal(err)
	}
	if s.Status != want {
		t.Fatalf("step %s: %s, want %s (%s)", id, s.Status, want, s.Error)
	}
}

func executeTestRun(t *testing.T, run *act.Run) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), testRunTimeout)
	defer cancel()

	if err := run.Execute(ctx); err != nil {
		t.Fatal(err)
	}
}
