package act_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/webermarci/act"
)

func TestHTTPFailQueuedRun(t *testing.T) {
	task, handler := httpFixture(t, "simple")

	run := createTestRun(t, task, "")
	path := "/tasks/workflow/runs/" + run.ID

	response := requireHTTPStatus(
		t,
		handler,
		http.MethodPost,
		path+"/fail",
		`{"error":"execution unavailable"}`,
		http.StatusOK,
	)

	var state act.RunState

	if err := json.Unmarshal(response.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}

	if state.ID != run.ID {
		t.Fatalf("unexpected run ID: %q", state.ID)
	}

	if state.Status != act.StatusFailed {
		t.Fatalf("unexpected run status: %s", state.Status)
	}

	if state.Error != "execution unavailable" {
		t.Fatalf("unexpected run error: %q", state.Error)
	}

	if state.StartedAt != nil {
		t.Fatal("queued run must not have a start time")
	}

	if state.FinishedAt == nil {
		t.Fatal("missing finish time")
	}

	requireRunStatus(t, run, act.StatusFailed)

	for _, id := range run.Config().StepIDs() {
		requireStepStatus(t, run, id, act.StatusSkipped)
	}

	requireHTTPStatus(t, handler, http.MethodPost, path+"/execute", "", http.StatusConflict)
	requireHTTPStatus(t, handler, http.MethodPost, path+"/cancel", "", http.StatusConflict)
}

func TestHTTPFailInterruptedRun(t *testing.T) {
	task, handler := httpFixture(t, "simple")

	run := createTestRun(t, task, "")
	path := "/tasks/workflow/runs/" + run.ID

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

	requireHTTPStatus(
		t,
		handler,
		http.MethodPost,
		path+"/fail",
		`{"error":"execution interrupted"}`,
		http.StatusOK,
	)

	requireRunStatus(t, run, act.StatusFailed)
	requireStepStatus(t, run, "final", act.StatusFailed)
}

func TestHTTPFailRejectsInvalidBody(t *testing.T) {
	task, handler := httpFixture(t, "simple")

	run := createTestRun(t, task, "")
	path := "/tasks/workflow/runs/" + run.ID + "/fail"

	tests := []struct {
		name string
		body string
	}{
		{name: "missing body"},
		{name: "invalid JSON", body: `{"error":`},
		{name: "missing error", body: `{}`},
		{name: "empty error", body: `{"error":""}`},
		{name: "blank error", body: `{"error":"   "}`},
		{name: "null error", body: `{"error":null}`},
		{name: "invalid type", body: `{"error":42}`},
		{name: "null body", body: `null`},
		{name: "unknown field", body: `{"error":"failure","unknown":true}`},
		{name: "trailing value", body: `{"error":"failure"} {}`},
		{name: "trailing garbage", body: `{"error":"failure"} garbage`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireHTTPStatus(t, handler, http.MethodPost, path, tt.body, http.StatusBadRequest)

			requireRunStatus(t, run, act.StatusQueued)
		})
	}
}

func TestHTTPFailRejectsTerminalRun(t *testing.T) {
	task, handler := httpFixture(t, "simple")

	run := createTestRun(t, task, "")
	path := "/tasks/workflow/runs/" + run.ID + "/fail"

	requireHTTPStatus(
		t,
		handler,
		http.MethodPost,
		path,
		`{"error":"first failure"}`,
		http.StatusOK,
	)

	requireHTTPStatus(
		t,
		handler,
		http.MethodPost,
		path,
		`{"error":"second failure"}`,
		http.StatusConflict,
	)

	state, err := run.State()
	if err != nil {
		t.Fatal(err)
	}

	if state.Error != "first failure" {
		t.Fatalf("run error changed: %q", state.Error)
	}
}

func TestHTTPFailRejectsActiveRun(t *testing.T) {
	task, handler := httpFixture(t, "cancellation")

	run := createTestRun(t, task, "")
	path := "/tasks/workflow/runs/" + run.ID + "/fail"

	cancel, done := startRun(t, run)

	waitRunStatus(t, run, act.StatusRunning, done)

	requireHTTPStatus(
		t,
		handler,
		http.MethodPost,
		path,
		`{"error":"unexpected failure"}`,
		http.StatusConflict,
	)

	requireRunStatus(t, run, act.StatusRunning)

	cancel()

	requireErrorIs(t, waitResult(t, done), context.Canceled)
}

func TestHTTPFailRejectsOversizedBody(t *testing.T) {
	task, handler := httpFixture(t, "simple")

	run := createTestRun(t, task, "")
	path := "/tasks/workflow/runs/" + run.ID + "/fail"

	limited := act.NewHTTPHandlerWithInputLimit(
		task.Dir+"/..",
		16,
	)

	requireHTTPStatus(
		t,
		limited,
		http.MethodPost,
		path,
		`{"error":"execution unavailable"}`,
		http.StatusRequestEntityTooLarge,
	)

	requireRunStatus(t, run, act.StatusQueued)

	_ = handler
}
