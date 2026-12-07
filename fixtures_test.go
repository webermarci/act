package act_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/webermarci/act"
)

func taskFixture(t testing.TB, dir, name string) *act.Task {
	t.Helper()

	source := os.DirFS(filepath.Join("testdata", name))
	if err := os.CopyFS(dir, source); err != nil {
		t.Fatal(err)
	}

	task, err := act.LoadTask(dir)
	if err != nil {
		t.Fatal(err)
	}

	return task
}

func runFixture(t *testing.T, name string) *act.Run {
	t.Helper()

	task := taskFixture(t, t.TempDir(), name)

	return createTestRun(t, task, "")
}

func createTestRun(t testing.TB, task *act.Task, inputDir string) *act.Run {
	t.Helper()

	run, err := task.CreateRun(inputDir)
	if err != nil {
		t.Fatal(err)
	}

	return run
}

func writeInputSchema(t *testing.T, task *act.Task, withFile bool) {
	t.Helper()

	config := readTestFile(t, task.ConfigPath())
	config = append([]byte("input: schema.json\n"), config...)

	if err := os.WriteFile(task.ConfigPath(), config, 0600); err != nil {
		t.Fatal(err)
	}

	if !withFile {
		return
	}

	path := filepath.Join(task.DefinitionDir(), "schema.json")
	if err := os.WriteFile(path, []byte(`{"type":"object"}`), 0600); err != nil {
		t.Fatal(err)
	}
}
