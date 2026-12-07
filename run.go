package act

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"time"
	"uuid"
)

type Run struct {
	ID  string
	Dir string

	config Config
}

// Config returns an independent copy of the run's saved configuration.
func (r Run) Config() Config {
	return r.config.clone()
}

// CreateRun copies the definition and inputs into a new queued run.
// If supplied, input.json must contain one JSON value. A declared input schema
// requires input.json. Input errors match ErrInvalidInput or ErrSchemaValidation.
func (t Task) CreateRun(inputDir string) (*Run, error) {
	if err := os.MkdirAll(t.RunsDir(), 0700); err != nil {
		return nil, err
	}

	id := uuid.NewV4().String()
	dir := filepath.Join(t.RunsDir(), id)

	if err := os.Mkdir(dir, 0700); err != nil {
		return nil, err
	}

	created := false

	defer func() {
		if !created {
			os.RemoveAll(dir)
		}
	}()

	run := &Run{
		ID:  id,
		Dir: dir,
	}

	if err := os.CopyFS(run.DefinitionDir(), os.DirFS(t.DefinitionDir())); err != nil {
		return nil, fmt.Errorf("copy definition: %w", err)
	}

	config, err := LoadConfig(definitionConfigPath(run.DefinitionDir()))
	if err != nil {
		return nil, err
	}

	run.config = *config

	for _, path := range []string{
		run.InputDir(),
		run.StepsDir(),
		run.OutputDir(),
	} {
		if err := os.MkdirAll(path, 0700); err != nil {
			return nil, err
		}
	}

	if inputDir != "" {
		if err := os.CopyFS(run.InputDir(), os.DirFS(inputDir)); err != nil {
			return nil, fmt.Errorf("copy input: %w", err)
		}
	}

	if err := run.validateInput(); err != nil {
		return nil, fmt.Errorf("validate input: %w", err)
	}

	for _, id := range config.StepIDs() {
		if err := run.prepareStep(id); err != nil {
			return nil, fmt.Errorf("prepare step %q: %w", id, err)
		}
	}

	state := RunState{
		ID:        id,
		Status:    StatusQueued,
		CreatedAt: time.Now().UTC(),
	}

	if err := writeJSON(run.StatePath(), state); err != nil {
		return nil, err
	}

	created = true

	return run, nil
}

func (t Task) LoadRun(id string) (*Run, error) {
	if !validRunID(id) {
		return nil, os.ErrNotExist
	}

	run := &Run{
		ID:  id,
		Dir: filepath.Join(t.RunsDir(), id),
	}

	if _, err := run.State(); err != nil {
		return nil, err
	}

	if err := run.loadConfig(); err != nil {
		return nil, err
	}

	return run, nil
}

func (r *Run) loadConfig() error {
	config, err := LoadConfig(definitionConfigPath(r.DefinitionDir()))
	if err != nil {
		return err
	}

	r.config = *config
	return nil
}

// ListRuns loads the saved state and definition of each run.
func (t Task) ListRuns() ([]*Run, error) {
	states, err := t.ListRunStates()
	if err != nil {
		return nil, err
	}

	runs := make([]*Run, 0, len(states))
	for _, state := range states {
		run := &Run{
			ID:  state.ID,
			Dir: filepath.Join(t.RunsDir(), state.ID),
		}
		if err := run.loadConfig(); err != nil {
			return nil, err
		}
		runs = append(runs, run)
	}
	return runs, nil
}

// ListRunStates reads saved run states in run ID order without loading definitions.
// It skips directories that have yet to publish a state file.
func (t Task) ListRunStates() ([]RunState, error) {
	entries, err := os.ReadDir(t.RunsDir())
	if errors.Is(err, os.ErrNotExist) {
		return []RunState{}, nil
	}
	if err != nil {
		return nil, err
	}

	states := make([]RunState, 0, len(entries))

	for _, entry := range entries {
		if !entry.IsDir() || !validRunID(entry.Name()) {
			continue
		}

		run := Run{
			ID:  entry.Name(),
			Dir: filepath.Join(t.RunsDir(), entry.Name()),
		}
		state, err := run.State()
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}

		states = append(states, state)
	}

	return states, nil
}

func (r Run) State() (RunState, error) {
	state, err := readJSON[RunState](r.StatePath())
	if err != nil {
		return RunState{}, err
	}
	if r.ID != "" && state.ID != r.ID {
		return RunState{}, fmt.Errorf("run ID mismatch: %q", r.ID)
	}
	return state, nil
}

func (r Run) StepState(id string) (StepState, error) {
	if _, exists := r.config.Steps[id]; !exists {
		return StepState{}, fmt.Errorf("%w: %q", ErrStepNotFound, id)
	}

	return readJSON[StepState](r.StepStatePath(id))
}

func (r Run) DefinitionDir() string {
	return filepath.Join(r.Dir, "definition")
}

func (r Run) InputDir() string {
	return filepath.Join(r.Dir, "input")
}

func (r Run) OutputDir() string {
	return filepath.Join(r.Dir, "output")
}

func (r Run) StepsDir() string {
	return filepath.Join(r.Dir, "steps")
}

func (r Run) StatePath() string {
	return filepath.Join(r.Dir, StateFilename)
}

func (r Run) StepDir(id string) string {
	return filepath.Join(r.StepsDir(), id)
}

func (r Run) StepInputDir(id string) string {
	return filepath.Join(r.StepDir(id), "input")
}

func (r Run) StepOutputDir(id string) string {
	return filepath.Join(r.StepDir(id), "output")
}

func (r Run) StepStatePath(id string) string {
	return filepath.Join(r.StepDir(id), StateFilename)
}

func (r Run) StepLogPath(id string) string {
	return filepath.Join(r.StepDir(id), "run.log")
}

func (r Run) prepareStep(id string) error {
	for _, path := range []string{
		r.StepInputDir(id),
		r.StepOutputDir(id),
		r.StepInteractionsDir(id),
	} {
		if err := os.MkdirAll(path, 0700); err != nil {
			return err
		}
	}

	state := StepState{
		Status: StatusQueued,
	}

	if err := writeJSON(r.StepStatePath(id), state); err != nil {
		return err
	}

	if err := relativeSymlink(r.DefinitionDir(), filepath.Join(r.StepDir(id), "task")); err != nil {
		return err
	}

	if err := relativeSymlink(r.InputDir(), filepath.Join(r.StepInputDir(id), "task")); err != nil {
		return err
	}

	for _, dependency := range r.config.Steps[id].DependsOn {
		if err := relativeSymlink(
			r.StepOutputDir(dependency),
			filepath.Join(r.StepInputDir(id), dependency),
		); err != nil {
			return err
		}
	}

	return nil
}

func relativeSymlink(target, path string) error {
	relative, err := filepath.Rel(filepath.Dir(path), target)
	if err != nil {
		return err
	}

	return os.Symlink(relative, path)
}

// LoadRun opens a prepared run directly, including when mounted in a sandbox.
func LoadRun(dir string) (*Run, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	run := &Run{Dir: dir}
	state, err := run.State()
	if err != nil {
		return nil, err
	}
	if !validRunID(state.ID) {
		return nil, fmt.Errorf("invalid run ID %q", state.ID)
	}
	run.ID = state.ID
	if err := run.loadConfig(); err != nil {
		return nil, err
	}
	return run, nil
}

// Cleanup removes intermediate inputs and outputs from a terminal run.
// The saved definition, logs, states, interactions and published outputs remain.
func (r Run) Cleanup() error {
	lock, err := r.lock()
	if err != nil {
		return err
	}
	defer lock.Close()
	state, err := r.State()
	if err != nil {
		return err
	}
	if !state.Status.IsTerminal() {
		return ErrInvalidState
	}
	paths := []string{r.InputDir()}
	for _, id := range r.config.StepIDs() {
		paths = append(paths, r.StepInputDir(id), r.StepOutputDir(id))
	}
	for _, path := range paths {
		if err := os.RemoveAll(path); err != nil {
			return err
		}
	}
	return nil
}

var runIDPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func validRunID(id string) bool { return runIDPattern.MatchString(id) }

// LoadRunState reads the state without loading the saved definition.
func (t Task) LoadRunState(id string) (RunState, error) {
	if !validRunID(id) {
		return RunState{}, os.ErrNotExist
	}
	r := Run{ID: id, Dir: filepath.Join(t.RunsDir(), id)}
	return r.State()
}

func (r Run) ListStepStates() (map[string]StepState, error) {
	result := make(map[string]StepState, len(r.config.Steps))
	for _, id := range r.config.StepIDs() {
		state, err := r.StepState(id)
		if err != nil {
			return nil, err
		}
		result[id] = state
	}
	return result, nil
}

// OpenStepLog opens a regular log file for streaming. The caller closes it.
func (r Run) OpenStepLog(id string) (*os.File, error) {
	if _, ok := r.config.Steps[id]; !ok {
		return nil, ErrStepNotFound
	}
	root, err := os.OpenRoot(r.Dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return openRegular(root, "steps/"+id+"/run.log")
}

// Delete removes a terminal run and all its files.
func (r Run) Delete() error {
	lock, err := r.lock()
	if err != nil {
		return err
	}
	defer lock.Close()
	state, err := r.State()
	if err != nil {
		return err
	}
	if !state.Status.IsTerminal() {
		return ErrInvalidState
	}
	return os.RemoveAll(r.Dir)
}
