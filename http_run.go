package act

import (
	"errors"
	"net/http"
	"os"
)

func (h *HTTPHandler) listRuns(w http.ResponseWriter, r *http.Request) {
	task, err := h.loadTask(r)
	if err != nil {
		httpError(w, err)
		return
	}

	states, err := task.ListRunStates()
	if err != nil {
		httpError(w, err)
		return
	}

	httpJSON(w, http.StatusOK, states)
}

func (h *HTTPHandler) createRun(w http.ResponseWriter, r *http.Request) {
	task, err := h.loadTask(r)
	if err != nil {
		httpError(w, err)
		return
	}

	inputDir, err := os.MkdirTemp("", "act-input-*")
	if err != nil {
		httpError(w, err)
		return
	}
	defer os.RemoveAll(inputDir)

	if err := h.httpReadInput(w, r, inputDir); err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			httpMessage(w, http.StatusRequestEntityTooLarge, "request body too large")
			return
		}

		if _, ok := errors.AsType[*os.PathError](err); ok {
			httpInternalError(w)
		} else {
			httpMessage(w, http.StatusBadRequest, err.Error())
		}

		return
	}

	run, err := task.CreateRun(inputDir)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidInput):
			httpMessage(w, http.StatusBadRequest, ErrInvalidInput.Error())
		case errors.Is(err, ErrSchemaValidation):
			httpError(w, err)
		default:
			httpInternalError(w)
		}
		return
	}

	state, err := run.State()
	if err != nil {
		httpError(w, err)
		return
	}

	httpJSON(w, http.StatusCreated, state)
}

func (h *HTTPHandler) getRun(w http.ResponseWriter, r *http.Request) {
	task, err := h.runTask(r)
	if err != nil {
		httpError(w, err)
		return
	}

	state, err := task.LoadRunState(r.PathValue("run"))
	if err != nil {
		httpError(w, err)
		return
	}

	httpJSON(w, http.StatusOK, state)
}

func (h *HTTPHandler) cleanupRun(w http.ResponseWriter, r *http.Request) {
	run, err := h.loadRun(r)
	if err == nil {
		err = run.Cleanup()
	}
	if err != nil {
		httpError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *HTTPHandler) deleteRun(w http.ResponseWriter, r *http.Request) {
	run, err := h.loadRun(r)
	if err == nil {
		err = run.Delete()
	}
	if err != nil {
		httpError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
