package act_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/webermarci/act"
)

func TestHTTPExecuteAndCancel(t *testing.T) {
	task, handler := httpFixture(t, "cancellation")

	created := requireHTTPStatus(t, handler, http.MethodPost, "/tasks/workflow/runs", "", http.StatusCreated)

	var state act.RunState

	if err := json.Unmarshal(created.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}

	if state.Status != act.StatusQueued {
		t.Fatalf("created run status: got %q, want %q", state.Status, act.StatusQueued)
	}

	run, err := task.LoadRun(state.ID)
	if err != nil {
		t.Fatal(err)
	}

	path := "/tasks/workflow/runs/" + run.ID
	cancelPath := path + "/cancel"

	requestCtx, cancelRequest := context.WithCancel(t.Context())
	defer cancelRequest()

	request := httptest.NewRequestWithContext(requestCtx, http.MethodPost, path+"/execute", nil)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	cancelRequest()

	if response.Code != http.StatusAccepted {
		t.Fatalf("execute: got HTTP %d, want %d (%s)", response.Code, http.StatusAccepted, response.Body)
	}

	t.Cleanup(func() {
		cancelHTTPRequest(handler, cancelPath)
	})

	marker := filepath.Join(run.StepOutputDir("slow"), "started")

	waitForRun(t, nil, "HTTP run to start after the request ended", func() (bool, error) {
		_, err := os.Stat(marker)

		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}

		return err == nil, err
	})

	requireHTTPStatus(t, handler, http.MethodPost, path+"/execute", "", http.StatusConflict)
	requireHTTPStatus(t, handler, http.MethodPost, cancelPath, "", http.StatusAccepted)
	requireHTTPStatus(t, handler, http.MethodPost, cancelPath, "", http.StatusConflict)

	waitRunStatus(t, run, act.StatusCancelled, nil)

	requireStepStatus(t, run, "slow", act.StatusCancelled)
	requireStepStatus(t, run, "blocked", act.StatusCancelled)

	requireHTTPStatus(t, handler, http.MethodPost, path+"/execute", "", http.StatusConflict)
	requireHTTPStatus(t, handler, http.MethodPost, cancelPath, "", http.StatusConflict)
}

func TestHTTPCancelQueuedRun(t *testing.T) {
	task, handler := httpFixture(t, "simple")

	run := createTestRun(t, task, "")
	path := "/tasks/workflow/runs/" + run.ID

	requireHTTPStatus(t, handler, http.MethodPost, path+"/cancel", "", http.StatusAccepted)

	state, err := run.State()
	if err != nil {
		t.Fatal(err)
	}

	if state.Status != act.StatusCancelled {
		t.Fatalf("unexpected run status: %s", state.Status)
	}

	if state.StartedAt != nil {
		t.Fatal("queued run must not have a start time")
	}

	if state.FinishedAt == nil {
		t.Fatal("missing finish time")
	}

	for _, id := range run.Config().StepIDs() {
		requireStepStatus(t, run, id, act.StatusCancelled)
	}

	requireHTTPStatus(t, handler, http.MethodPost, path+"/cancel", "", http.StatusConflict)
	requireHTTPStatus(t, handler, http.MethodPost, path+"/execute", "", http.StatusConflict)
}

func TestHTTPExecuteRejectsConcurrentRequests(t *testing.T) {
	task, handler := httpFixture(t, "cancellation")

	run := createTestRun(t, task, "")
	path := "/tasks/workflow/runs/" + run.ID
	cancelPath := path + "/cancel"

	t.Cleanup(func() {
		cancelHTTPRequest(handler, cancelPath)
	})

	start := make(chan struct{})
	results := make(chan int, 2)

	for range cap(results) {
		go func() {
			<-start

			response := httptest.NewRecorder()

			handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, path+"/execute", nil))

			results <- response.Code
		}()
	}

	close(start)

	codes := make(map[int]int)

	for range cap(results) {
		codes[<-results]++
	}

	if codes[http.StatusAccepted] != 1 || codes[http.StatusConflict] != 1 {
		t.Fatalf("concurrent execute: got %v, want one 202 and one 409", codes)
	}

	requireHTTPStatus(t, handler, http.MethodPost, cancelPath, "", http.StatusAccepted)

	waitRunStatus(t, run, act.StatusCancelled, nil)
}

func TestHTTPExecutePublishesOutput(t *testing.T) {
	task, handler := httpFixture(t, "simple")

	run := createTestRun(t, task, "")
	path := "/tasks/workflow/runs/" + run.ID

	requireHTTPStatus(t, handler, http.MethodPost, path+"/execute", "", http.StatusAccepted)

	waitRunStatus(t, run, act.StatusSucceeded, nil)

	requireFileContent(t, filepath.Join(run.OutputDir(), "final", "result.txt"), "hello\n")
}

func TestHTTPCancelRejectsRunStartedOutsideHandler(t *testing.T) {
	task, handler := httpFixture(t, "cancellation")

	run := createTestRun(t, task, "")
	path := "/tasks/workflow/runs/" + run.ID

	cancel, done := startRun(t, run)

	waitRunStatus(t, run, act.StatusRunning, done)

	requireHTTPStatus(t, handler, http.MethodPost, path+"/execute", "", http.StatusConflict)
	requireHTTPStatus(t, handler, http.MethodPost, path+"/cancel", "", http.StatusConflict)

	requireRunStatus(t, run, act.StatusRunning)

	cancel()

	requireErrorIs(t, waitResult(t, done), context.Canceled)
}

func TestHTTPShutdownCancelsAndWaitsForOwnedExecutions(t *testing.T) {
	root := t.TempDir()
	task := taskFixture(t, filepath.Join(root, "workflow"), "cancellation")
	handler := act.NewHTTPHandler(root)

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), testWaitTimeout)
		defer cancel()

		if err := handler.Shutdown(ctx); err != nil {
			t.Error(err)
		}
	})

	active := createTestRun(t, task, "")
	cancelled := createTestRun(t, task, "")
	queued := createTestRun(t, task, "")
	external := createTestRun(t, task, "")

	stopExternal, externalDone := startRun(t, external)

	waitRunStatus(t, external, act.StatusRunning, externalDone)

	for _, run := range []*act.Run{active, cancelled} {
		path := "/tasks/workflow/runs/" + run.ID + "/execute"

		requireHTTPStatus(t, handler, http.MethodPost, path, "", http.StatusAccepted)

		marker := filepath.Join(run.StepOutputDir("slow"), "started")

		waitForRun(t, nil, "HTTP run process to start", func() (bool, error) {
			_, err := os.Stat(marker)

			if errors.Is(err, os.ErrNotExist) {
				return false, nil
			}

			return err == nil, err
		})
	}

	cancelPath := "/tasks/workflow/runs/" + cancelled.ID + "/cancel"

	requireHTTPStatus(t, handler, http.MethodPost, cancelPath, "", http.StatusAccepted)

	ctx, cancel := context.WithTimeout(t.Context(), testWaitTimeout)
	defer cancel()

	if err := handler.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}

	for _, run := range []*act.Run{active, cancelled} {
		requireRunStatus(t, run, act.StatusCancelled)
		requireStepStatus(t, run, "slow", act.StatusCancelled)
		requireStepStatus(t, run, "blocked", act.StatusCancelled)

		if err := run.Cleanup(); err != nil {
			t.Fatalf("run lock still held after shutdown: %v", err)
		}
	}

	executePath := "/tasks/workflow/runs/" + queued.ID + "/execute"

	requireHTTPStatus(t, handler, http.MethodPost, executePath, "", http.StatusServiceUnavailable)

	requireRunStatus(t, queued, act.StatusQueued)
	requireRunStatus(t, external, act.StatusRunning)

	stopExternal()

	requireErrorIs(t, waitResult(t, externalDone), context.Canceled)
}

func TestHTTPExecutionRoutesRequireExistingRun(t *testing.T) {
	_, handler := httpFixture(t, "simple")

	const path = "/tasks/workflow/runs/00000000-0000-4000-8000-000000000000"

	for _, action := range []string{"execute", "cancel", "fail"} {
		t.Run(action, func(t *testing.T) {
			requireHTTPStatus(t, handler, http.MethodPost, path+"/"+action, "", http.StatusNotFound)
		})
	}
}

func cancelHTTPRequest(handler http.Handler, path string) {
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, path, nil))
}
