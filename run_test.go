package act_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/webermarci/act"
)

func TestLegacyDefinitionFilename(t *testing.T) {
	root := t.TempDir()
	task := taskFixture(t, filepath.Join(root, "legacy"), "simple")
	configPath := task.ConfigPath()
	legacyPath := filepath.Join(task.DefinitionDir(), "execat.yml")
	if err := os.Rename(configPath, legacyPath); err != nil {
		t.Fatal(err)
	}

	tasks, err := act.DiscoverTasks(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 1 || tasks[0].ConfigPath() != legacyPath {
		t.Fatalf("DiscoverTasks: got %v, want the task using %s", tasks, legacyPath)
	}
	run := createTestRun(t, tasks[0], "")

	const definition = "name: Updated\nsteps:\n  final:\n    exec: echo updated\n"
	if err := os.WriteFile(configPath, []byte(definition), 0600); err != nil {
		t.Fatal(err)
	}

	task, err = act.LoadTask(task.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if task.Config.Name != "Updated" {
		t.Fatalf("task name: got %q, want Updated", task.Config.Name)
	}

	saved, err := task.LoadRun(run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := saved.Config().Steps["final"].Exec; got != "echo hello > output/result.txt" {
		t.Fatalf("saved step: got %q, want the original command", got)
	}
}

func TestRunUsesSavedDefinitionAndInputs(t *testing.T) {
	task := taskFixture(t, t.TempDir(), "simple")
	inputDir := t.TempDir()
	input := filepath.Join(inputDir, "message.txt")

	const definition = `steps:
  final:
    exec: cat input/task/message.txt > output/result.txt
`

	if err := os.WriteFile(task.ConfigPath(), []byte(definition), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(input, []byte("original\n"), 0600); err != nil {
		t.Fatal(err)
	}

	run := createTestRun(t, task, inputDir)

	if err := os.WriteFile(task.ConfigPath(), []byte("steps:\n  final:\n    exec: exit 9\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(input, []byte("updated\n"), 0600); err != nil {
		t.Fatal(err)
	}

	saved, err := task.LoadRun(run.ID)
	if err != nil {
		t.Fatal(err)
	}

	executeTestRun(t, saved)

	requireFileContent(t, filepath.Join(saved.OutputDir(), "final", "result.txt"), "original\n")
}

func TestRunConfigReturnsIndependentCopy(t *testing.T) {
	const definition = `name: Example
steps:
  ask:
    exec: echo ask
  build:
    depends_on: [ask]
    exec: echo build
output: [build]
`

	task := taskFixture(t, t.TempDir(), "simple")
	if err := os.WriteFile(task.ConfigPath(), []byte(definition), 0600); err != nil {
		t.Fatal(err)
	}
	run := createTestRun(t, task, "")

	want, err := act.ParseConfig(strings.NewReader(definition))
	if err != nil {
		t.Fatal(err)
	}

	config := run.Config()
	config.Name = "changed"
	config.Output[0] = "ask"
	config.Steps["ask"] = act.Step{Exec: "other"}
	build := config.Steps["build"]
	build.DependsOn[0] = "other"
	delete(config.Steps, "build")

	if got := run.Config(); !reflect.DeepEqual(got, *want) {
		t.Fatalf("run configuration changed: got %+v, want %+v", got, *want)
	}
}

func TestListRunStatesWhenEmpty(t *testing.T) {
	task := taskFixture(t, t.TempDir(), "sequential")

	states, err := task.ListRunStates()

	if err != nil {
		t.Fatal(err)
	}
	if states == nil || len(states) != 0 {
		t.Fatalf("ListRunStates: got %#v, want an empty slice", states)
	}
}

func TestListRunsSkipsUnpublishedRuns(t *testing.T) {
	task := taskFixture(t, t.TempDir(), "sequential")
	run := createTestRun(t, task, "")
	const incompleteID = "00000000-0000-4000-8000-000000000000"

	if err := os.Mkdir(filepath.Join(task.RunsDir(), incompleteID), 0700); err != nil {
		t.Fatal(err)
	}

	runs, err := task.ListRuns()

	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || len(runs[0].Config().Steps) != 2 || runs[0].ID != run.ID {
		t.Fatalf("ListRuns: got %+v, want the run %s with its saved definition", runs, run.ID)
	}

	states, err := task.ListRunStates()
	if err != nil {
		t.Fatal(err)
	}
	if len(states) != 1 || states[0].ID != run.ID {
		t.Fatalf("ListRunStates: got %+v, want the run %s", states, run.ID)
	}
}

func TestListRunStatesDoesNotLoadDefinitions(t *testing.T) {
	task := taskFixture(t, t.TempDir(), "sequential")
	run := createTestRun(t, task, "")

	if err := os.WriteFile(filepath.Join(run.DefinitionDir(), act.ConfigFilename), []byte("["), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := task.ListRuns(); err == nil {
		t.Fatal("ListRuns loaded an invalid definition")
	}

	states, err := task.ListRunStates()

	if err != nil {
		t.Fatal(err)
	}
	if len(states) != 1 || states[0].ID != run.ID || states[0].Status != act.StatusQueued {
		t.Fatalf("ListRunStates: got %+v, want queued run %s", states, run.ID)
	}
}

func TestLoadRunRejectsReservedStepName(t *testing.T) {
	task := taskFixture(t, t.TempDir(), "simple")
	run := createTestRun(t, task, "")

	configPath := filepath.Join(run.DefinitionDir(), act.ConfigFilename)
	config := []byte("steps:\n  Task:\n    exec: echo hello\n")

	if err := os.WriteFile(configPath, config, 0600); err != nil {
		t.Fatal(err)
	}

	if _, err := task.LoadRun(run.ID); err == nil {
		t.Fatal("run accepted a reserved step name")
	}
}

func TestRunStateWithoutDefinition(t *testing.T) {
	task := taskFixture(t, t.TempDir(), "simple")
	run := createTestRun(t, task, "")

	if err := os.Remove(filepath.Join(run.DefinitionDir(), act.ConfigFilename)); err != nil {
		t.Fatal(err)
	}

	state, err := task.LoadRunState(run.ID)

	if err != nil {
		t.Fatal(err)
	}
	if state.ID != run.ID {
		t.Fatalf("LoadRunState: got run %q, want %q", state.ID, run.ID)
	}
}

func TestCreateRunInvalidInput(t *testing.T) {
	tests := []struct {
		name string
		body string
		want error
	}{
		{name: "missing input", want: act.ErrInvalidInput},
		{name: "malformed JSON", body: "{", want: act.ErrInvalidInput},
		{name: "multiple values", body: "{} {}", want: act.ErrInvalidInput},
		{name: "schema mismatch", body: "42", want: act.ErrSchemaValidation},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			task := taskFixture(t, t.TempDir(), "sequential")
			writeInputSchema(t, task, true)

			inputDir := t.TempDir()
			if test.body != "" {
				if err := os.WriteFile(filepath.Join(inputDir, "input.json"), []byte(test.body), 0600); err != nil {
					t.Fatal(err)
				}
			}

			_, err := task.CreateRun(inputDir)

			requireErrorIs(t, err, test.want)
			requireNoRunFiles(t, task)
		})
	}
}

func requireNoRunFiles(t *testing.T, task *act.Task) {
	t.Helper()

	entries, err := os.ReadDir(task.RunsDir())
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("unexpected run files: %v", entries)
	}
}
