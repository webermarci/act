package act

import (
	"net/http"
)

func (h *HTTPHandler) listSteps(w http.ResponseWriter, r *http.Request) {
	run, err := h.loadRun(r)
	if err != nil {
		httpError(w, err)
		return
	}

	result, err := run.ListStepStates()
	if err != nil {
		httpError(w, err)
		return
	}

	httpJSON(w, http.StatusOK, result)
}

func (h *HTTPHandler) getStep(w http.ResponseWriter, r *http.Request) {
	run, id, err := h.loadStep(r)
	if err != nil {
		httpError(w, err)
		return
	}

	state, err := run.StepState(id)
	if err != nil {
		httpInternalError(w)
		return
	}

	httpJSON(w, http.StatusOK, state)
}

func (h *HTTPHandler) getStepLogs(w http.ResponseWriter, r *http.Request) {
	run, id, err := h.loadStep(r)
	if err != nil {
		httpError(w, err)
		return
	}

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")

	file, err := run.OpenStepLog(id)
	if err != nil {
		httpError(w, err)
		return
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		httpError(w, err)
		return
	}

	http.ServeContent(w, r, "run.log", info.ModTime(), file)
}

func (h *HTTPHandler) getMetadata(w http.ResponseWriter, r *http.Request) {
	run, step, err := h.loadStep(r)
	if err != nil {
		httpError(w, err)
		return
	}

	value, err := run.StepMetadata(step)
	if err != nil {
		httpError(w, err)
		return
	}

	httpJSON(w, http.StatusOK, value)
}
