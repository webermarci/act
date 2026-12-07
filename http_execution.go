package act

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
)

var errHandlerStopping = errors.New("HTTP handler is shutting down")

// Shutdown stops accepting new executions, cancels the handler's active runs,
// and waits for them to finish. The context limits the wait.
func (h *HTTPHandler) Shutdown(ctx context.Context) error {
	h.executionMu.Lock()

	if !h.stopping {
		h.stopping = true

		for dir, cancel := range h.executions {
			if cancel != nil {
				cancel()

				h.executions[dir] = nil
			}
		}

		if len(h.executions) == 0 {
			close(h.stopped)
		}
	}

	h.executionMu.Unlock()

	select {
	case <-h.stopped:
		return nil

	default:
	}

	select {
	case <-h.stopped:
		return nil

	case <-ctx.Done():
		return ctx.Err()
	}
}

func (h *HTTPHandler) executeRun(w http.ResponseWriter, r *http.Request) {
	run, err := h.loadRun(r)
	if err != nil {
		httpError(w, err)
		return
	}

	if err := h.startExecution(run); err != nil {
		httpError(w, err)
		return
	}

	w.WriteHeader(http.StatusAccepted)
}

func (h *HTTPHandler) startExecution(run *Run) error {
	h.executionMu.Lock()
	defer h.executionMu.Unlock()

	if h.stopping {
		return errHandlerStopping
	}

	lock, err := run.lock()
	if err != nil {
		return err
	}

	state, steps, err := run.beginExecution()
	if err != nil {
		lock.Close()

		return err
	}

	ctx, cancel := context.WithCancel(context.Background())

	h.executions[run.Dir] = cancel

	go func() {
		defer func() {
			cancel()

			h.executionMu.Lock()
			defer h.executionMu.Unlock()

			lock.Close()

			delete(h.executions, run.Dir)

			if h.stopping && len(h.executions) == 0 {
				close(h.stopped)
			}
		}()

		_ = run.executeStarted(ctx, state, steps)
	}()

	return nil
}

func (h *HTTPHandler) cancelRun(w http.ResponseWriter, r *http.Request) {
	task, err := h.runTask(r)
	if err != nil {
		httpError(w, err)
		return
	}

	if err := h.cancelExecution(task, r.PathValue("run")); err != nil {
		httpError(w, err)
		return
	}

	w.WriteHeader(http.StatusAccepted)
}

func (h *HTTPHandler) cancelExecution(task *Task, id string) error {
	h.executionMu.Lock()
	defer h.executionMu.Unlock()

	state, err := task.LoadRunState(id)
	if err != nil {
		return err
	}

	switch state.Status {
	case StatusQueued:
		run, err := task.LoadRun(id)
		if err != nil {
			return err
		}

		return run.Cancel()

	case StatusRunning:
		dir := filepath.Join(task.RunsDir(), id)

		cancel := h.executions[dir]
		if cancel == nil {
			return fmt.Errorf(
				"%w: run %q has no pending execution to cancel in this handler",
				ErrInvalidState,
				id,
			)
		}

		cancel()

		// Keep the entry until execution has finished so Shutdown can still wait for it.
		h.executions[dir] = nil

		return nil

	default:
		return fmt.Errorf(
			"%w: run %q cannot cancel from status %q",
			ErrInvalidState,
			id,
			state.Status,
		)
	}
}
