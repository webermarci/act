package act

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

func (h *HTTPHandler) listInteractions(w http.ResponseWriter, r *http.Request) {
	run, err := h.loadRun(r)
	if err != nil {
		httpError(w, err)
		return
	}

	items, err := run.ListInteractions()
	if err != nil {
		httpError(w, err)
		return
	}

	httpJSON(w, http.StatusOK, items)
}

func (h *HTTPHandler) submitResponse(w http.ResponseWriter, r *http.Request) {
	run, step, err := h.loadStep(r)
	if err != nil {
		httpError(w, err)
		return
	}

	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20))
	decoder.UseNumber()

	var answer, extra any
	if err := decoder.Decode(&answer); err != nil {
		httpResponseDecodeError(w, err)
		return
	}
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		httpResponseDecodeError(w, err)
		return
	}

	if err := run.Respond(step, r.PathValue("interaction"), answer); err != nil {
		httpError(w, err)
		return
	}

	w.WriteHeader(http.StatusAccepted)
}

func httpResponseDecodeError(w http.ResponseWriter, err error) {
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		httpMessage(w, http.StatusRequestEntityTooLarge, "request body too large")
		return
	}
	httpMessage(w, http.StatusBadRequest, "expected a single JSON value")
}

func (h *HTTPHandler) getResponse(w http.ResponseWriter, r *http.Request) {
	run, step, err := h.loadStep(r)
	if err != nil {
		httpError(w, err)
		return
	}

	value, err := run.ReadResponse(step, r.PathValue("interaction"))
	if err != nil {
		httpError(w, err)
		return
	}

	httpJSON(w, http.StatusOK, value)
}
