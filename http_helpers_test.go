package act_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/webermarci/act"
)

func httpFixture(t *testing.T, name string) (*act.Task, http.Handler) {
	t.Helper()
	root := t.TempDir()
	task := taskFixture(t, filepath.Join(root, "workflow"), name)
	return task, act.NewHTTPHandler(root)
}

func requireHTTPStatus(t *testing.T, handler http.Handler, method, path, body string, status int) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, req)
	if response.Code != status {
		t.Fatalf("%s %s: got HTTP %d, want %d (%s)", method, path, response.Code, status, response.Body)
	}
	return response
}
