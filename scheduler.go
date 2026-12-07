package act

import (
	"context"
	"errors"
	"fmt"
	"time"
)

type stepResult struct {
	id    string
	state StepState
}

// Execute starts a queued run and blocks until execution finishes.
// Cancelling ctx stops the run, including any running steps.
func (r Run) Execute(ctx context.Context) error {
	lock, err := r.lock()
	if err != nil {
		return err
	}
	defer lock.Close()

	state, steps, err := r.beginExecution()
	if err != nil {
		return err
	}

	return r.executeStarted(ctx, state, steps)
}

// beginExecution validates and starts a run while the caller holds its lock.
func (r Run) beginExecution() (RunState, map[string]StepState, error) {
	state, err := r.State()
	if err != nil {
		return RunState{}, nil, err
	}

	if state.Status != StatusQueued {
		return RunState{}, nil, fmt.Errorf(
			"%w: run %q cannot execute from status %q",
			ErrInvalidState,
			r.ID,
			state.Status,
		)
	}

	states := make(map[string]StepState, len(r.config.Steps))

	for _, id := range r.config.StepIDs() {
		stepState, err := r.StepState(id)
		if err != nil {
			return RunState{}, nil, err
		}

		if stepState.Status != StatusQueued {
			return RunState{}, nil, fmt.Errorf(
				"%w: step %q has unexpected status %q",
				ErrInvalidState,
				id,
				stepState.Status,
			)
		}

		states[id] = stepState
	}

	now := time.Now().UTC()

	state.Status = StatusRunning
	state.StartedAt = &now
	state.FinishedAt = nil
	state.Error = ""

	if err := writeJSON(r.StatePath(), state); err != nil {
		return RunState{}, nil, err
	}

	return state, states, nil
}

// executeStarted runs a started workflow while the caller holds its lock.
func (r Run) executeStarted(ctx context.Context, state RunState, states map[string]StepState) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	err := r.schedule(ctx, cancel, states)

	if err == nil {
		err = r.collectOutputs(ctx)
	}

	finished := time.Now().UTC()
	state.FinishedAt = &finished

	switch {
	case errors.Is(err, context.Canceled),
		errors.Is(err, context.DeadlineExceeded):
		state.Status = StatusCancelled
		state.Error = err.Error()

	case err != nil:
		state.Status = StatusFailed
		state.Error = err.Error()

	default:
		state.Status = StatusSucceeded
		state.Error = ""
	}

	return errors.Join(err, writeJSON(r.StatePath(), state))
}

func (r Run) schedule(
	ctx context.Context,
	cancel context.CancelFunc,
	states map[string]StepState,
) error {
	ids := r.config.StepIDs()

	results := make(chan stepResult, len(ids))

	active := 0
	var executionErr error
	var storageErr error

	recordFailure := func(id string, state StepState) {
		switch state.Status {
		case StatusFailed,
			StatusCancelled,
			StatusSkipped:

			message := state.Error

			if message == "" {
				message = string(state.Status)
			}

			executionErr = errors.Join(
				executionErr,
				fmt.Errorf("step %q: %s", id, message),
			)
		}
	}

	persist := func(id string, state StepState) bool {
		states[id] = state
		err := r.persistStepState(id, state)
		if err != nil {
			storageErr = errors.Join(
				storageErr,
				fmt.Errorf("persist step %q: %w", id, err),
			)

			cancel()

			return false
		}

		return true
	}

	receive := func(result stepResult) {
		active--

		persist(result.id, result.state)
		recordFailure(result.id, result.state)
	}

	for {
		if ctx.Err() != nil {
			for _, id := range ids {
				state := states[id]

				if state.Status != StatusQueued {
					continue
				}

				now := time.Now().UTC()

				state.Status = StatusCancelled
				state.FinishedAt = &now
				state.Error = ctx.Err().Error()

				persist(id, state)
			}

			for active > 0 {
				receive(<-results)
			}

			if storageErr != nil {
				return errors.Join(storageErr, executionErr)
			}

			return ctx.Err()
		}

		progress := false

		for _, id := range ids {
			if ctx.Err() != nil {
				break
			}

			state := states[id]

			if state.Status != StatusQueued {
				continue
			}

			step := r.config.Steps[id]

			ready, blocked := dependencyStatus(step.DependsOn, states)

			if blocked {
				now := time.Now().UTC()

				state.Status = StatusSkipped
				state.FinishedAt = &now
				state.Error = "dependency did not succeed"

				persist(id, state)
				recordFailure(id, state)

				progress = true

				continue
			}

			if !ready {
				continue
			}

			now := time.Now().UTC()
			state.StartedAt = &now

			state.Status = StatusRunning

			if !persist(id, state) {
				break
			}

			active++
			progress = true

			go func(id string, step Step, state StepState) {
				results <- stepResult{
					id:    id,
					state: r.executeStep(ctx, id, step, state),
				}
			}(id, step, state)
		}

		if ctx.Err() != nil {
			continue
		}

		if progress {
			continue
		}

		if active > 0 {
			select {
			case result := <-results:
				receive(result)

			case <-ctx.Done():
			}

			continue
		}

		for _, state := range states {
			if !state.Status.IsTerminal() {
				return errors.New("scheduler stalled with unfinished steps")
			}
		}

		return executionErr
	}
}

func dependencyStatus(dependencies []string, states map[string]StepState) (ready bool, blocked bool) {
	ready = true

	for _, id := range dependencies {
		status := states[id].Status

		if status == StatusSucceeded {
			continue
		}

		if status.IsTerminal() {
			return false, true
		}

		ready = false
	}

	return ready, false
}

func (r Run) executeStep(ctx context.Context, id string, step Step, state StepState) StepState {
	exitCode, err := r.executeShell(ctx, id, step.Exec)
	if exitCode >= 0 {
		state.ExitCode = &exitCode
	}
	now := time.Now().UTC()
	state.FinishedAt = &now

	switch {
	case ctx.Err() != nil:
		state.Status = StatusCancelled
		state.Error = ctx.Err().Error()

	case err != nil:
		state.Status = StatusFailed
		state.Error = err.Error()

	default:
		state.Status = StatusSucceeded
	}

	return state
}
