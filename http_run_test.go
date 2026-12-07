package act_test

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/webermarci/act"
)

func TestHTTPListRunsWithoutSavedDefinition(t *testing.T) {
	task, handler := httpFixture(t, "sequential")
	run := createTestRun(t, task, "")
	state, err := run.State()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(run.DefinitionDir(), act.ConfigFilename)); err != nil {
		t.Fatal(err)
	}

	response := requireHTTPStatus(t, handler, http.MethodGet, "/tasks/workflow/runs", "", http.StatusOK)
	var listed []act.RunState
	if err := json.Unmarshal(response.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if want := []act.RunState{state}; !reflect.DeepEqual(listed, want) {
		t.Fatalf("HTTP run listing: got %+v, want %+v", listed, want)
	}
}

func TestHTTPCreateRunInput(t *testing.T) {
	tests := []struct {
		name       string
		withSchema bool
		body       string
		want       int
	}{
		{name: "malformed JSON without schema", body: "{", want: http.StatusBadRequest},
		{name: "missing input", withSchema: true, want: http.StatusBadRequest},
		{name: "malformed JSON", withSchema: true, body: "{", want: http.StatusBadRequest},
		{name: "multiple values", withSchema: true, body: "{} {}", want: http.StatusBadRequest},
		{name: "schema mismatch", withSchema: true, body: "42", want: http.StatusUnprocessableEntity},
		{name: "valid input", withSchema: true, body: "{}", want: http.StatusCreated},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			task, handler := httpFixture(t, "sequential")
			if test.withSchema {
				writeInputSchema(t, task, true)
			}

			requireHTTPStatus(t, handler, http.MethodPost, "/tasks/workflow/runs", test.body, test.want)

			if test.want != http.StatusCreated {
				requireNoRunFiles(t, task)
			}
		})
	}
}

func TestHTTPCreateRunReturnsSchemaDetails(t *testing.T) {
	task, handler := httpFixture(t, "sequential")
	writeInputSchema(t, task, false)

	const schema = `{
		"type": "object",
		"required": ["a/b~c"],
		"properties": {
			"title": {"$ref": "#/$defs/title"},
			"low_stock_threshold": {"minimum": 0},
			"categories": {
				"type": "array",
				"items": {"enum": ["accessories", "hardware", "office"]}
			}
		},
		"$defs": {"title": {"type": "string", "minLength": 1}}
	}`
	schemaPath := filepath.Join(task.DefinitionDir(), "schema.json")
	if err := os.WriteFile(schemaPath, []byte(schema), 0600); err != nil {
		t.Fatal(err)
	}

	const input = `{"title":"","low_stock_threshold":-1,"categories":["unknown"]}`
	response := requireHTTPStatus(t, handler, http.MethodPost, "/tasks/workflow/runs", input, http.StatusUnprocessableEntity)

	requireSchemaErrorDetails(t, response.Body.Bytes(),
		schemaDetail{Path: "/a~1b~0c", Keyword: "required", Message: "This field is required."},
		schemaDetail{Path: "/categories/0", Keyword: "enum", Message: "value must be one of 'accessories', 'hardware', 'office'"},
		schemaDetail{Path: "/low_stock_threshold", Keyword: "minimum", Message: "Must be greater than or equal to 0."},
		schemaDetail{Path: "/title", Keyword: "minLength", Message: "Must not be empty."},
	)
	requireNoRunFiles(t, task)
}

func TestHTTPCreateRunHidesSchemaLocationInValidationError(t *testing.T) {
	task, handler := httpFixture(t, "sequential")
	writeInputSchema(t, task, false)

	schemaPath := filepath.Join(task.DefinitionDir(), "schema.json")
	if err := os.WriteFile(schemaPath, []byte(`{"$ref":"#"}`), 0600); err != nil {
		t.Fatal(err)
	}

	response := requireHTTPStatus(t, handler, http.MethodPost, "/tasks/workflow/runs", "{}", http.StatusUnprocessableEntity)

	requireSchemaErrorDetails(t, response.Body.Bytes(), schemaDetail{
		Path:    "",
		Keyword: "schema",
		Message: "Value does not match the schema.",
	})
	requireNoRunFiles(t, task)
}

func TestHTTPCreateRunWithMissingSchemaFile(t *testing.T) {
	task, handler := httpFixture(t, "sequential")
	writeInputSchema(t, task, false)

	requireHTTPStatus(t, handler, http.MethodPost, "/tasks/workflow/runs", "{}", http.StatusInternalServerError)

	requireNoRunFiles(t, task)
}

func TestHTTPCreateRunWithStorageFailure(t *testing.T) {
	task, handler := httpFixture(t, "sequential")
	if err := os.WriteFile(task.RunsDir(), nil, 0600); err != nil {
		t.Fatal(err)
	}

	requireHTTPStatus(t, handler, http.MethodPost, "/tasks/workflow/runs", "{}", http.StatusInternalServerError)
}

func TestHTTPCreateRunMultipart(t *testing.T) {
	for _, test := range []struct {
		name        string
		parts       int
		limitAdjust int64
		want        int
	}{
		{name: "at size limit", parts: 1, want: http.StatusCreated},
		{name: "over size limit", parts: 1, limitAdjust: -16, want: http.StatusRequestEntityTooLarge},
		{name: "duplicate input", parts: 2, want: http.StatusBadRequest},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			task := taskFixture(t, filepath.Join(root, "workflow"), "sequential")
			writeInputSchema(t, task, true)
			var body bytes.Buffer
			writer := multipart.NewWriter(&body)
			for range test.parts {
				if err := writer.WriteField("input", "{}"); err != nil {
					t.Fatal(err)
				}
			}
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			handler := act.NewHTTPHandlerWithInputLimit(root, int64(body.Len())+test.limitAdjust)
			req := httptest.NewRequest(http.MethodPost, "/tasks/workflow/runs", &body)
			req.Header.Set("Content-Type", writer.FormDataContentType())

			response := httptest.NewRecorder()
			handler.ServeHTTP(response, req)
			if response.Code != test.want {
				t.Fatalf("create run: HTTP %d %s, want %d", response.Code, response.Body, test.want)
			}
			if test.want != http.StatusCreated {
				requireNoRunFiles(t, task)
			}
		})
	}
}
