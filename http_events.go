package act

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

func (h *HTTPHandler) watchRun(w http.ResponseWriter, r *http.Request) {
	run, err := h.loadRun(r)
	if err != nil {
		httpError(w, err)
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		httpInternalError(w)
		return
	}

	offsets, err := parseLogOffsets(r.URL.Query()["log_offset"])
	if err != nil {
		httpMessage(w, http.StatusBadRequest, "invalid log offset")
		return
	}

	events, err := run.WatchFrom(r.Context(), offsets)
	if err != nil {
		if err == ErrInvalidInput {
			httpMessage(w, http.StatusBadRequest, "invalid log offset")
		} else {
			httpError(w, err)
		}
		return
	}

	streamRunEvents(r.Context(), w, flusher, events)
}

func parseLogOffsets(values []string) (map[string]int64, error) {
	offsets := make(map[string]int64, len(values))

	for _, value := range values {
		id, raw, ok := strings.Cut(value, ":")
		offset, err := strconv.ParseInt(raw, 10, 64)
		if !ok || err != nil || offset < 0 {
			return nil, ErrInvalidInput
		}
		offsets[id] = offset
	}

	return offsets, nil
}

func streamRunEvents(ctx context.Context, w http.ResponseWriter, flusher http.Flusher, events <-chan Event) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()

	logs := make(sseLogBuffer)

	for {
		select {
		case <-ctx.Done():
			return

		case <-ticker.C:
			if _, err := fmt.Fprint(w, ": heartbeat\n\n"); err != nil {
				return
			}
			flusher.Flush()

		case event, ok := <-events:
			if !ok {
				if err := logs.flush(w); err == nil {
					flusher.Flush()
				}
				return
			}

			if err := logs.writeEvent(w, event); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

// sseLogBuffer holds incomplete UTF-8 suffixes independently for each step.
type sseLogBuffer map[string]sseLogTail

type sseLogTail struct {
	offset int64
	data   []byte
}

func (logs sseLogBuffer) writeEvent(w io.Writer, event Event) error {
	if data, ok := event.Data.([]byte); event.Type == "step.log" && ok {
		return logs.writeLog(w, event.Step, event.Offset, data)
	}

	state, _ := event.Data.(RunState)
	if event.Err != nil || state.Status.IsTerminal() {
		if err := logs.flush(w); err != nil {
			return err
		}
	}

	if event.Err != nil {
		event.Data = "watch failed"
	}

	return writeSSEEvent(w, event.Type, event)
}

func (logs sseLogBuffer) writeLog(w io.Writer, step string, offset int64, data []byte) error {
	if tail, ok := logs[step]; ok {
		delete(logs, step)

		if offset == tail.offset+int64(len(tail.data)) {
			offset = tail.offset
			data = append(tail.data, data...)
		} else if err := writeSSELog(w, step, tail.offset, tail.data); err != nil {
			return err
		}
	}

	// A valid but incomplete rune can only start in the last three bytes.
	for i := len(data) - 1; i >= 0 && len(data)-i < utf8.UTFMax; i-- {
		if !utf8.RuneStart(data[i]) {
			continue
		}
		if !utf8.FullRune(data[i:]) {
			logs[step] = sseLogTail{
				offset: offset + int64(i),
				data:   slices.Clone(data[i:]),
			}
			data = data[:i]
		}
		break
	}

	if len(data) == 0 {
		return nil
	}

	return writeSSELog(w, step, offset, data)
}

func (logs sseLogBuffer) flush(w io.Writer) error {
	for _, step := range slices.Sorted(maps.Keys(logs)) {
		tail := logs[step]
		if err := writeSSELog(w, step, tail.offset, tail.data); err != nil {
			return err
		}
		delete(logs, step)
	}

	return nil
}

func writeSSELog(w io.Writer, step string, offset int64, data []byte) error {
	const kind = "step.log"
	message := struct {
		Type   string `json:"type"`
		Step   string `json:"step"`
		Data   string `json:"data"`
		Offset int64  `json:"offset"`
	}{
		Type:   kind,
		Step:   step,
		Data:   sseLogText(data),
		Offset: offset,
	}

	return writeSSEEvent(w, kind, message)
}

func sseLogText(data []byte) string {
	if utf8.Valid(data) {
		return string(data)
	}

	// Replace each invalid byte with one ASCII byte to preserve cursor arithmetic.
	var text strings.Builder
	text.Grow(len(data))

	for len(data) > 0 {
		r, n := utf8.DecodeRune(data)
		if r == utf8.RuneError && n == 1 {
			text.WriteByte('?')
		} else {
			text.Write(data[:n])
		}
		data = data[n:]
	}

	return text.String()
}

func writeSSEEvent(w io.Writer, kind string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}

	_, err = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", kind, data)
	return err
}
