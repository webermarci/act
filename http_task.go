package act

import (
	"errors"
	"net/http"
	"path/filepath"
)

type taskResponse struct {
	ID     string  `json:"id"`
	Config *Config `json:"config"`
}

func (h *HTTPHandler) listTasks(w http.ResponseWriter, r *http.Request) {
	tasks, err := DiscoverTasks(h.root)
	if err != nil {
		httpError(w, err)
		return
	}

	result := make([]taskResponse, 0, len(tasks))

	for _, task := range tasks {
		id := filepath.Base(task.Dir)

		result = append(result, taskResponse{
			ID:     id,
			Config: task.Config,
		})
	}

	httpJSON(w, http.StatusOK, result)
}

func (h *HTTPHandler) getTask(w http.ResponseWriter, r *http.Request) {
	task, err := h.loadTask(r)
	if err != nil {
		httpError(w, err)
		return
	}

	id := filepath.Base(task.Dir)

	httpJSON(w, http.StatusOK, taskResponse{
		ID:     id,
		Config: task.Config,
	})
}

func (h *HTTPHandler) getTaskSchema(w http.ResponseWriter, r *http.Request) {
	task, err := h.loadTask(r)
	if err != nil {
		httpError(w, err)
		return
	}

	if task.Config.Input == "" {
		httpJSON(w, http.StatusOK, nil)
		return
	}

	if !filepath.IsLocal(task.Config.Input) {
		httpError(w, errors.New("invalid input schema path"))
		return
	}

	path := filepath.Join(
		task.DefinitionDir(),
		task.Config.Input,
	)

	schema, err := LoadSchema(path)
	if err != nil {
		httpError(w, err)
		return
	}

	httpJSON(w, http.StatusOK, schema)
}
