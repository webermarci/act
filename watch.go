package act

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"
)

// Event is a snapshot update or an incremental log chunk. Log offsets are bytes.
type Event struct {
	Type   string `json:"type"`
	Step   string `json:"step,omitempty"`
	Data   any    `json:"data,omitempty"`
	Offset int64  `json:"offset,omitempty"`
	Err    error  `json:"-"`
}

type runWatch struct {
	run      Run
	ctx      context.Context
	watcher  *fsnotify.Watcher
	out      chan Event
	offsets  map[string]int64
	previous map[string]string
}

// Watch sends initial snapshots, then changes, until cancellation or terminal state.
// Periodic reconciliation also supports mounts that do not propagate notifications.
func (r Run) Watch(ctx context.Context) (<-chan Event, error) {
	return r.WatchFrom(ctx, nil)
}

// WatchFrom starts each log at the supplied byte offset.
func (r Run) WatchFrom(ctx context.Context, start map[string]int64) (<-chan Event, error) {
	offsets := make(map[string]int64, len(start))
	for id, offset := range start {
		if _, ok := r.config.Steps[id]; !ok || offset < 0 {
			return nil, ErrInvalidInput
		}
		offsets[id] = offset
	}

	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	if err := watcher.Add(r.Dir); err != nil {
		watcher.Close()
		return nil, err
	}

	for _, id := range r.config.StepIDs() {
		_ = watcher.Add(r.StepDir(id))
		_ = watcher.Add(r.StepInteractionsDir(id))
	}

	stream := runWatch{
		run:      r,
		ctx:      ctx,
		watcher:  watcher,
		out:      make(chan Event),
		offsets:  offsets,
		previous: make(map[string]string),
	}

	go stream.loop()

	return stream.out, nil
}

func (w *runWatch) loop() {
	defer close(w.out)
	defer w.watcher.Close()

	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	events, watchErrors := w.watcher.Events, w.watcher.Errors
	var step string
	var logOnly bool

	for {
		done, err := w.scan(step, logOnly)
		if err != nil {
			w.send(Event{Type: "error", Err: err})
			return
		}
		if done {
			return
		}

		step, logOnly = "", false

		select {
		case <-w.ctx.Done():
			return
		case <-ticker.C:
		case event, ok := <-events:
			if ok {
				step, logOnly = w.changedStep(event.Name)
			} else {
				events = nil
			}
		case _, ok := <-watchErrors:
			if !ok {
				watchErrors = nil
			}
		}
	}
}

func (w *runWatch) changedStep(path string) (step string, logOnly bool) {
	rel, err := filepath.Rel(w.run.StepsDir(), path)
	if err != nil {
		return "", false
	}

	step, name, ok := strings.Cut(rel, string(filepath.Separator))
	if !ok {
		return "", false
	}
	if _, exists := w.run.config.Steps[step]; !exists {
		return "", false
	}

	return step, name == "run.log"
}

func (w *runWatch) scan(only string, logOnly bool) (bool, error) {
	state, err := w.run.State()
	if err != nil {
		return false, err
	}

	ids := []string{only}
	if only == "" {
		ids = w.run.config.StepIDs()
	}

	for _, id := range ids {
		if !logOnly {
			step, err := w.run.StepState(id)
			if err != nil {
				return false, err
			}
			if !w.snapshot("step.updated", id, "step/"+id, step) {
				return true, nil
			}
		}

		done, err := w.scanLog(id)
		if done || err != nil {
			return done, err
		}
	}

	if logOnly {
		return false, nil
	}

	done, err := w.scanInteractions(ids)
	if done || err != nil {
		return done, err
	}
	if only != "" {
		return false, nil
	}

	if state.Status == StatusSucceeded {
		files, err := w.run.ListOutputFiles()
		if err != nil {
			return false, err
		}
		if !w.snapshot("output.updated", "", "output", files) {
			return true, nil
		}
	}

	if !w.snapshot("run.updated", "", "run", state) {
		return true, nil
	}

	return state.Status.IsTerminal(), nil
}

func (w *runWatch) scanInteractions(ids []string) (bool, error) {
	for _, id := range ids {
		dir := w.run.StepInteractionsDir(id)
		entries, _ := os.ReadDir(dir)
		for _, entry := range entries {
			if entry.IsDir() && stepIDPattern.MatchString(entry.Name()) {
				_ = w.watcher.Add(filepath.Join(dir, entry.Name()))
			}
		}
	}

	items, err := w.run.listInteractions(ids)
	if err != nil {
		return false, err
	}

	for _, item := range items {
		key := "interaction/" + item.Step + "/" + item.ID
		kind := "interaction.created"
		if item.Answered {
			kind = "interaction.answered"
		}

		if !w.snapshot(kind, item.Step, key, item) {
			return true, nil
		}
	}

	return false, nil
}

func (w *runWatch) scanLog(id string) (bool, error) {
	file, err := w.run.OpenStepLog(id)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return false, err
	}
	if info.Size() < w.offsets[id] {
		w.offsets[id] = 0
	}

	if _, err := file.Seek(w.offsets[id], io.SeekStart); err != nil {
		return false, err
	}

	buf := make([]byte, 32<<10)
	remaining := info.Size() - w.offsets[id]

	for remaining > 0 {
		size := min(int64(len(buf)), remaining)
		n, err := file.Read(buf[:size])

		if n > 0 {
			event := Event{
				Type:   "step.log",
				Step:   id,
				Offset: w.offsets[id],
				Data:   append([]byte(nil), buf[:n]...),
			}
			w.offsets[id] += int64(n)
			remaining -= int64(n)

			if !w.send(event) {
				return true, nil
			}
		}

		if err == io.EOF {
			break
		}
		if err != nil {
			return false, err
		}
		if n == 0 {
			break
		}
	}

	return false, nil
}

func (w *runWatch) snapshot(kind, step, key string, data any) bool {
	raw, err := json.Marshal(data)
	if err != nil {
		return w.send(Event{Type: "error", Err: err})
	}

	if w.previous[key] == string(raw) {
		return true
	}
	w.previous[key] = string(raw)

	return w.send(Event{Type: kind, Step: step, Data: data})
}

func (w *runWatch) send(event Event) bool {
	select {
	case w.out <- event:
		return true
	case <-w.ctx.Done():
		return false
	}
}
