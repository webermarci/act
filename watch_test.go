package act_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/webermarci/act"
)

func TestWatchCompletedRun(t *testing.T) {
	run := runFixture(t, "sequential")
	executeTestRun(t, run)

	ctx, cancel := context.WithTimeout(t.Context(), testWaitTimeout)
	defer cancel()

	events, err := run.Watch(ctx)
	if err != nil {
		t.Fatal(err)
	}

	seen := make(map[string]bool)
	for event := range events {
		if event.Err != nil {
			t.Fatal(event.Err)
		}
		seen[event.Type] = true
	}

	for _, kind := range []string{"run.updated", "step.updated", "output.updated"} {
		if !seen[kind] {
			t.Errorf("missing %s", kind)
		}
	}
}

func TestWatchLiveRun(t *testing.T) {
	run := runFixture(t, "sequential")
	ctx, cancel := context.WithTimeout(t.Context(), testRunTimeout)
	defer cancel()

	events, err := run.Watch(ctx)
	if err != nil {
		t.Fatal(err)
	}

	_, done := startRun(t, run)

	var lastStatus act.Status
	for event := range events {
		if event.Err != nil {
			t.Fatal(event.Err)
		}
		if state, ok := event.Data.(act.RunState); ok {
			lastStatus = state.Status
		}
	}

	if err := waitResult(t, done); err != nil {
		t.Fatal(err)
	}
	if lastStatus != act.StatusSucceeded {
		t.Fatalf("last run state: got %q, want %q", lastStatus, act.StatusSucceeded)
	}
}

func TestWatchFromResumesStepLog(t *testing.T) {
	run := runFixture(t, "simple")
	executeTestRun(t, run)

	const (
		step   = "final"
		prefix = "already read\n"
		suffix = "remaining log\n"
	)

	if err := os.WriteFile(run.StepLogPath(step), []byte(prefix+suffix), 0600); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), testWaitTimeout)
	defer cancel()

	offset := int64(len(prefix))
	events, err := run.WatchFrom(ctx, map[string]int64{step: offset})
	if err != nil {
		t.Fatal(err)
	}

	var log strings.Builder
	for event := range events {
		if event.Err != nil {
			t.Fatal(event.Err)
		}
		if event.Type != "step.log" {
			continue
		}
		if event.Step != step || event.Offset != offset {
			t.Fatalf("log chunk: got %s at offset %d, want %s at offset %d", event.Step, event.Offset, step, offset)
		}

		chunk, ok := event.Data.([]byte)
		if !ok {
			t.Fatalf("log chunk: got %T, want []byte", event.Data)
		}
		log.Write(chunk)
		offset += int64(len(chunk))
	}

	if got := log.String(); got != suffix {
		t.Fatalf("resumed log: got %q, want %q", got, suffix)
	}
}
