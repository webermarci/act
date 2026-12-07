package act_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/webermarci/act"
)

func TestSSECompletedRun(t *testing.T) {
	task, handler := httpFixture(t, "sequential")
	run := createTestRun(t, task, "")
	executeTestRun(t, run)

	ctx, cancel := context.WithTimeout(t.Context(), testWaitTimeout)
	defer cancel()

	path := "/tasks/workflow/runs/" + run.ID + "/events"
	request := httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("SSE status: got %d, want %d", response.Code, http.StatusOK)
	}
	if got := response.Header().Get("Content-Type"); got != "text/event-stream" {
		t.Fatalf("SSE content type: got %q, want text/event-stream", got)
	}
	if body := response.Body.String(); !strings.Contains(body, "event: run.updated") {
		t.Fatalf("SSE: missing run.updated in %q", body)
	}
}

func TestSSELogPreservesUTF8AndByteOffsets(t *testing.T) {
	task, handler := httpFixture(t, "simple")
	run := createTestRun(t, task, "")
	executeTestRun(t, run)

	prefix := strings.Repeat("a", (32<<10)-1)
	const suffix = "€\n"
	if err := os.WriteFile(run.StepLogPath("final"), []byte(prefix+suffix), 0600); err != nil {
		t.Fatal(err)
	}

	t.Run("from start", func(t *testing.T) {
		body := readSSELogResponse(t, handler, run, "")
		requireSSELogChunks(t, body, 0, prefix, suffix)
	})

	t.Run("resume at multibyte character", func(t *testing.T) {
		offset := len(prefix)
		body := readSSELogResponse(t, handler, run, "?log_offset=final:"+strconv.Itoa(offset))
		requireSSELogChunks(t, body, offset, suffix)
	})
}

func TestSSELogFlushesInvalidBytesBeforeTerminalState(t *testing.T) {
	task, handler := httpFixture(t, "simple")
	run := createTestRun(t, task, "")
	executeTestRun(t, run)

	// The invalid byte and the incomplete rune occupy three bytes in the file.
	if err := os.WriteFile(run.StepLogPath("final"), []byte("ok\n\xff\xe2\x82"), 0600); err != nil {
		t.Fatal(err)
	}

	body := readSSELogResponse(t, handler, run, "")
	beforeTerminal, _, found := strings.Cut(body, "event: run.updated\n")
	if !found {
		t.Fatal("SSE stream did not contain a run snapshot")
	}

	requireSSELogChunks(t, beforeTerminal, 0, "ok\n?", "??")
}

func readSSELogResponse(t *testing.T, handler http.Handler, run *act.Run, query string) string {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), testWaitTimeout)
	defer cancel()

	path := "/tasks/workflow/runs/" + run.ID + "/events" + query
	request := httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("GET %s: got HTTP %d, want %d", path, response.Code, http.StatusOK)
	}
	return response.Body.String()
}

func requireSSELogChunks(t *testing.T, body string, offset int, want ...string) {
	t.Helper()

	type logChunk struct {
		Step   string `json:"step"`
		Data   string `json:"data"`
		Offset *int   `json:"offset"`
	}
	var chunks []logChunk

	for _, block := range strings.Split(body, "\n\n") {
		data, found := strings.CutPrefix(block, "event: step.log\ndata: ")
		if !found {
			continue
		}

		var chunk logChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			t.Fatal(err)
		}
		chunks = append(chunks, chunk)
	}

	if len(chunks) != len(want) {
		t.Fatalf("log stream: got %d chunks, want %d", len(chunks), len(want))
	}
	for i, chunk := range chunks {
		if chunk.Offset == nil {
			t.Fatalf("chunk %d: missing offset", i)
		}
		if *chunk.Offset != offset || chunk.Step != "final" {
			t.Fatalf("chunk %d: got step %q with offset %d, want final at %d", i, chunk.Step, *chunk.Offset, offset)
		}
		if chunk.Data != want[i] {
			t.Fatalf("chunk %d: got %d bytes, want %d bytes of expected text", i, len(chunk.Data), len(want[i]))
		}
		offset += len(want[i])
	}
}
