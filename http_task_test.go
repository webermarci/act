package act_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/webermarci/act"
)

func TestHTTPListTasksWhenEmpty(t *testing.T) {
	handler := act.NewHTTPHandler(t.TempDir())

	response := requireHTTPStatus(t, handler, http.MethodGet, "/tasks", "", http.StatusOK)

	if got := strings.TrimSpace(response.Body.String()); got != "[]" {
		t.Fatalf("task listing: got %s, want []", got)
	}
}

func TestHTTPListTasksDirectChildren(t *testing.T) {
	root := t.TempDir()
	taskFixture(t, root, "simple")
	taskFixture(t, filepath.Join(root, "group", "nested"), "simple")
	taskFixture(t, filepath.Join(root, "direct"), "simple")
	handler := act.NewHTTPHandler(root)

	response := requireHTTPStatus(t, handler, http.MethodGet, "/tasks", "", http.StatusOK)

	var tasks []struct{ ID string }
	if err := json.Unmarshal(response.Body.Bytes(), &tasks); err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 1 || tasks[0].ID != "direct" {
		t.Fatalf("task listing: got %+v, want only direct", tasks)
	}
}

func TestHTTPGetTask(t *testing.T) {
	root := t.TempDir()
	taskFixture(t, filepath.Join(root, "direct"), "simple")
	handler := act.NewHTTPHandler(root)

	tests := []struct {
		name string
		path string
		want int
	}{
		{name: "direct task", path: "/tasks/direct", want: http.StatusOK},
		{name: "root directory", path: "/tasks/%2E", want: http.StatusNotFound},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			requireHTTPStatus(t, handler, http.MethodGet, test.path, "", test.want)
		})
	}
}

func TestHTTPTaskConfigJSON(t *testing.T) {
	tests := []struct {
		name       string
		yamlOutput string
		jsonOutput string
	}{
		{name: "omitted output", jsonOutput: "[]"},
		{name: "empty output", yamlOutput: "output: []\n", jsonOutput: "[]"},
		{name: "selected output", yamlOutput: "output: [report]\n", jsonOutput: `["report"]`},
	}

	const definition = `name: Inventory report
description: Analyze inventory quantities
input: schema.json
steps:
  check: {exec: echo check}
  report: {exec: echo report, depends_on: [check]}
`

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			task, handler := httpFixture(t, "simple")
			if err := os.WriteFile(task.ConfigPath(), []byte(definition+test.yamlOutput), 0600); err != nil {
				t.Fatal(err)
			}

			taskJSON := `{
				"id": "workflow",
				"config": {
					"name": "Inventory report",
					"description": "Analyze inventory quantities",
					"input": "schema.json",
					"steps": {
						"check": {"exec": "echo check", "depends_on": []},
						"report": {"exec": "echo report", "depends_on": ["check"]}
					},
					"output": ` + test.jsonOutput + `
				}
			}`

			for _, endpoint := range []struct {
				path string
				want string
			}{
				{path: "/tasks/workflow", want: taskJSON},
				{path: "/tasks", want: "[" + taskJSON + "]"},
			} {
				t.Run(endpoint.path, func(t *testing.T) {
					response := requireHTTPStatus(t, handler, http.MethodGet, endpoint.path, "", http.StatusOK)

					var got, want any
					if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
						t.Fatal(err)
					}
					if err := json.Unmarshal([]byte(endpoint.want), &want); err != nil {
						t.Fatal(err)
					}
					if !reflect.DeepEqual(got, want) {
						t.Fatalf("GET %s: got %s, want %s", endpoint.path, response.Body, endpoint.want)
					}
				})
			}
		})
	}
}
