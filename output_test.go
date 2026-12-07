package act_test

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/webermarci/act"
)

func TestListOutputFilesWhileQueued(t *testing.T) {
	run := runFixture(t, "sequential")

	_, err := run.ListOutputFiles()

	requireErrorIs(t, err, act.ErrOutputUnavailable)
}

func TestPublishedOutputSurvivesCleanup(t *testing.T) {
	run := runFixture(t, "sequential")
	publishTestOutput(t, run)

	if err := run.Cleanup(); err != nil {
		t.Fatal(err)
	}

	want := []act.OutputFile{
		{Path: "final/nested/artifact.txt", Size: 6},
		{Path: "final/result.txt", Size: 6},
	}

	files, err := run.ListOutputFiles()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(files, want) {
		t.Fatalf("ListOutputFiles: got %v, want %v", files, want)
	}

	file, err := run.OpenOutputFile(want[0].Path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	data, err := io.ReadAll(file)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "nested" {
		t.Fatalf("published file: got %q, want %q", data, "nested")
	}
}

func TestOpenOutputFileRejectsUnpublishedPaths(t *testing.T) {
	run := runFixture(t, "sequential")
	publishTestOutput(t, run)

	if err := os.Mkdir(filepath.Join(run.OutputDir(), "empty"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("final", filepath.Join(run.OutputDir(), "alias")); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		path string
	}{
		{name: "missing file", path: "empty/value.txt"},
		{name: "directory", path: "final/nested"},
		{name: "unpublished symlink", path: "final/alias/artifact.txt"},
		{name: "symlink in published directory", path: "alias/result.txt"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			file, err := run.OpenOutputFile(test.path)
			if file != nil {
				file.Close()
			}

			requireErrorIs(t, err, os.ErrNotExist)
		})
	}
}

func publishTestOutput(t *testing.T, run *act.Run) {
	t.Helper()

	output := run.StepOutputDir("final")
	nested := filepath.Join(output, "nested")

	if err := os.Mkdir(nested, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, "artifact.txt"), []byte("nested"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("nested", filepath.Join(output, "alias")); err != nil {
		t.Fatal(err)
	}

	executeTestRun(t, run)
}
