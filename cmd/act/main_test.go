package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/webermarci/act"
)

func TestRunRejectsInvalidArguments(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "missing command", want: "usage: act"},
		{name: "unknown command", args: []string{"other"}, want: "unknown command"},
		{name: "missing run directory", args: []string{"run"}, want: "run requires a task or prepared run directory"},
		{name: "missing server root", args: []string{"serve"}, want: "serve requires a task root directory"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := run(t.Context(), test.args)

			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("run(%v): got %v, want error containing %q", test.args, err, test.want)
			}
		})
	}
}

func TestRunExecutesPreparedRun(t *testing.T) {
	dir := t.TempDir()
	fixture := os.DirFS(filepath.Join("..", "..", "testdata", "simple"))
	if err := os.CopyFS(dir, fixture); err != nil {
		t.Fatal(err)
	}

	task, err := act.LoadTask(dir)
	if err != nil {
		t.Fatal(err)
	}

	prepared, err := task.CreateRun("")
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	if err := run(ctx, []string{"run", prepared.Dir}); err != nil {
		t.Fatal(err)
	}

	result := filepath.Join(prepared.OutputDir(), "final", "result.txt")
	data, err := os.ReadFile(result)
	if err != nil {
		t.Fatal(err)
	}

	if got := string(data); got != "hello\n" {
		t.Fatalf("prepared run output: got %q, want %q", got, "hello\n")
	}
}
