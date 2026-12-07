package act_test

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/webermarci/act"
)

func TestHTTPInteractiveRun(t *testing.T) {
	task, handler := httpFixture(t, "interactive")
	run := createTestRun(t, task, "")
	path := "/tasks/workflow/runs/" + run.ID
	responsePath := path + "/steps/final/interactions/question/response"

	_, done := startRun(t, run)

	waitForRun(t, done, "interaction", func() (bool, error) {
		items, err := run.ListInteractions()
		return len(items) == 1, err
	})

	response := requireHTTPStatus(t, handler, http.MethodGet, path+"/interactions", "", http.StatusOK)
	var items []act.Interaction
	if err := json.Unmarshal(response.Body.Bytes(), &items); err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].ID != "question" || items[0].Answered {
		t.Fatalf("interaction listing: got %+v, want unanswered question", items)
	}

	rejected := requireHTTPStatus(t, handler, http.MethodPost, responsePath, "42", http.StatusUnprocessableEntity)
	requireSchemaErrorDetails(t, rejected.Body.Bytes(), schemaDetail{
		Path:    "",
		Keyword: "type",
		Message: "got number, want string",
	})

	requireHTTPStatus(t, handler, http.MethodPost, responsePath, `"hello"`, http.StatusAccepted)

	if err := waitResult(t, done); err != nil {
		t.Fatal(err)
	}

	requireRunStatus(t, run, act.StatusSucceeded)
	requireFileContent(t, filepath.Join(run.OutputDir(), "final", "result.txt"), "\"hello\"\n")
	requireHTTPStatus(t, handler, http.MethodPost, responsePath, `"again"`, http.StatusConflict)
}
