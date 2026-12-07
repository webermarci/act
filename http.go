package act

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sync"
)

// HTTPHandler serves the workflow API and owns the executions it starts.
type HTTPHandler struct {
	root          string
	maxInputBytes int64
	mux           *http.ServeMux

	executionMu sync.Mutex
	executions  map[string]context.CancelFunc
	stopping    bool
	stopped     chan struct{}
}

// NewHTTPHandler creates an embeddable workflow handler.
func NewHTTPHandler(root string) *HTTPHandler {
	return NewHTTPHandlerWithInputLimit(root, 0)
}

// NewHTTPHandlerWithInputLimit sets the maximum run input request size.
// A non-positive limit uses the default of 128 MiB.
func NewHTTPHandlerWithInputLimit(root string, maxInputBytes int64) *HTTPHandler {
	if maxInputBytes <= 0 {
		maxInputBytes = 128 << 20
	}

	mux := http.NewServeMux()

	h := &HTTPHandler{
		root:          root,
		maxInputBytes: maxInputBytes,
		mux:           mux,
		executions:    make(map[string]context.CancelFunc),
		stopped:       make(chan struct{}),
	}

	mux.HandleFunc("GET /tasks", h.listTasks)
	mux.HandleFunc("GET /tasks/{task}", h.getTask)
	mux.HandleFunc("GET /tasks/{task}/schema", h.getTaskSchema)

	mux.HandleFunc("GET /tasks/{task}/runs", h.listRuns)
	mux.HandleFunc("POST /tasks/{task}/runs", h.createRun)
	mux.HandleFunc("GET /tasks/{task}/runs/{run}", h.getRun)
	mux.HandleFunc("GET /tasks/{task}/runs/{run}/events", h.watchRun)
	mux.HandleFunc("POST /tasks/{task}/runs/{run}/execute", h.executeRun)
	mux.HandleFunc("POST /tasks/{task}/runs/{run}/cancel", h.cancelRun)
	mux.HandleFunc("POST /tasks/{task}/runs/{run}/fail", h.failRun)
	mux.HandleFunc("POST /tasks/{task}/runs/{run}/cleanup", h.cleanupRun)
	mux.HandleFunc("DELETE /tasks/{task}/runs/{run}", h.deleteRun)

	mux.HandleFunc("GET /tasks/{task}/runs/{run}/steps", h.listSteps)
	mux.HandleFunc("GET /tasks/{task}/runs/{run}/steps/{step}", h.getStep)
	mux.HandleFunc("GET /tasks/{task}/runs/{run}/steps/{step}/logs", h.getStepLogs)

	mux.HandleFunc("GET /tasks/{task}/runs/{run}/output", h.listOutputFiles)
	mux.HandleFunc("GET /tasks/{task}/runs/{run}/output/{path...}", h.getOutputFile)

	mux.HandleFunc("GET /tasks/{task}/runs/{run}/interactions", h.listInteractions)
	mux.HandleFunc("POST /tasks/{task}/runs/{run}/steps/{step}/interactions/{interaction}/response", h.submitResponse)
	mux.HandleFunc("GET /tasks/{task}/runs/{run}/steps/{step}/interactions/{interaction}/response", h.getResponse)
	mux.HandleFunc("GET /tasks/{task}/runs/{run}/steps/{step}/metadata", h.getMetadata)

	return h
}

func (h *HTTPHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mux.ServeHTTP(w, r)
}

func (h *HTTPHandler) loadTask(r *http.Request) (*Task, error) {
	return LoadTaskByID(h.root, r.PathValue("task"))
}

func (h *HTTPHandler) runTask(r *http.Request) (*Task, error) {
	taskID := r.PathValue("task")

	if !filepath.IsLocal(taskID) || filepath.Base(taskID) != taskID || taskID == "." {
		return nil, os.ErrNotExist
	}

	dir := filepath.Join(h.root, taskID)

	info, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}

	if !info.IsDir() {
		return nil, os.ErrNotExist
	}

	return &Task{Dir: dir}, nil
}

func (h *HTTPHandler) loadRun(r *http.Request) (*Run, error) {
	task, err := h.runTask(r)
	if err != nil {
		return nil, err
	}

	return task.LoadRun(r.PathValue("run"))
}

func (h *HTTPHandler) loadStep(r *http.Request) (*Run, string, error) {
	run, err := h.loadRun(r)
	if err != nil {
		return nil, "", err
	}

	id := r.PathValue("step")

	if _, exists := run.config.Steps[id]; !exists {
		return nil, "", fmt.Errorf("%w: %q", ErrStepNotFound, id)
	}

	return run, id, nil
}

func httpJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	_ = json.NewEncoder(w).Encode(value)
}

func httpMessage(w http.ResponseWriter, status int, message string) {
	httpJSON(w, status, map[string]string{"error": message})
}

func httpError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errHandlerStopping):
		httpMessage(w, http.StatusServiceUnavailable, err.Error())

	case errors.Is(err, ErrStepNotFound):
		httpMessage(w, http.StatusNotFound, "step not found")

	case errors.Is(err, ErrInteractionNotFound):
		httpMessage(w, http.StatusNotFound, "interaction not found")

	case errors.Is(err, ErrRunLocked):
		httpMessage(w, http.StatusConflict, "run is locked")

	case errors.Is(err, ErrInvalidState):
		httpMessage(w, http.StatusConflict, err.Error())

	case errors.Is(err, ErrNilCause):
		httpMessage(w, http.StatusBadRequest, err.Error())

	case errors.Is(err, ErrOutputUnavailable):
		httpMessage(w, http.StatusConflict, ErrOutputUnavailable.Error())

	case errors.Is(err, ErrAlreadyAnswered):
		httpMessage(w, http.StatusConflict, "answer already submitted")

	case errors.Is(err, ErrSchemaValidation):
		httpSchemaValidationError(w, err)

	case errors.Is(err, os.ErrNotExist):
		httpMessage(w, http.StatusNotFound, "not found")

	default:
		httpInternalError(w)
	}
}

func httpInternalError(w http.ResponseWriter) {
	httpMessage(w, http.StatusInternalServerError, "internal server error")
}
