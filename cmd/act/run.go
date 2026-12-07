package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/webermarci/act"
)

func runCommand(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("run", flag.ContinueOnError)
	input := flags.String("input", "", "input directory for a new run")

	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 1 {
		return errors.New("run requires a task or prepared run directory")
	}

	path := flags.Arg(0)

	// A state file distinguishes a prepared run from a task.
	_, err := os.Stat(filepath.Join(path, act.StateFilename))
	switch {
	case err == nil:
		return executePreparedRun(ctx, path, *input)
	case errors.Is(err, os.ErrNotExist):
		return executeNewRun(ctx, path, *input)
	default:
		return err
	}
}

func executePreparedRun(ctx context.Context, path, input string) error {
	if input != "" {
		return errors.New("cannot replace inputs of a prepared run")
	}

	run, err := act.LoadRun(path)
	if err != nil {
		return err
	}

	return run.Execute(ctx)
}

func executeNewRun(ctx context.Context, path, input string) error {
	task, err := act.LoadTask(path)
	if err != nil {
		return err
	}

	run, err := task.CreateRun(input)
	if err != nil {
		return err
	}

	fmt.Println(run.ID)

	return run.Execute(ctx)
}
