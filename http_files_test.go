package act_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"

	"github.com/webermarci/act"
)

func TestHTTPListOutputWhileQueued(t *testing.T) {
	task, handler := httpFixture(t, "sequential")
	run := createTestRun(t, task, "")
	path := "/tasks/workflow/runs/" + run.ID + "/output"

	requireHTTPStatus(t, handler, http.MethodGet, path, "", http.StatusConflict)
}

func TestHTTPPublishedOutput(t *testing.T) {
	task, handler := httpFixture(t, "sequential")
	run := createTestRun(t, task, "")
	publishTestOutput(t, run)

	path := "/tasks/workflow/runs/" + run.ID + "/output"
	const artifact = "final/nested/artifact.txt"

	t.Run("list files", func(t *testing.T) {
		want := []act.OutputFile{
			{Path: artifact, Size: 6},
			{Path: "final/result.txt", Size: 6},
		}

		response := requireHTTPStatus(t, handler, http.MethodGet, path, "", http.StatusOK)

		var files []act.OutputFile
		if err := json.Unmarshal(response.Body.Bytes(), &files); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(files, want) {
			t.Fatalf("output listing: got %v, want %v", files, want)
		}
	})

	t.Run("download file", func(t *testing.T) {
		response := requireHTTPStatus(t, handler, http.MethodGet, path+"/"+artifact, "", http.StatusOK)

		if got := response.Body.String(); got != "nested" {
			t.Fatalf("downloaded file: got %q, want %q", got, "nested")
		}
	})
}
