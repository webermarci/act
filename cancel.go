package act

import (
	"context"
	"fmt"
	"time"
)

// Cancel marks a queued run and its steps as cancelled without executing them.
// Running executions must be cancelled through their execution context.
func (r Run) Cancel() error {
	lock, err := r.lock()
	if err != nil {
		return err
	}
	defer lock.Close()

	state, err := r.State()
	if err != nil {
		return err
	}

	if state.Status != StatusQueued {
		return fmt.Errorf(
			"%w: run %q cannot cancel from status %q",
			ErrInvalidState,
			r.ID,
			state.Status,
		)
	}

	steps, err := r.ListStepStates()
	if err != nil {
		return err
	}

	for _, id := range r.config.StepIDs() {
		step := steps[id]

		if step.Status != StatusQueued &&
			step.Status != StatusCancelled {
			return fmt.Errorf(
				"%w: step %q has unexpected status %q",
				ErrInvalidState,
				id,
				step.Status,
			)
		}
	}

	now := time.Now().UTC()
	message := context.Canceled.Error()

	for _, id := range r.config.StepIDs() {
		step := steps[id]

		if step.Status == StatusCancelled {
			continue
		}

		step.Status = StatusCancelled
		step.FinishedAt = &now
		step.Error = message

		if err := r.persistStepState(id, step); err != nil {
			return fmt.Errorf("persist step %q: %w", id, err)
		}
	}

	state.Status = StatusCancelled
	state.FinishedAt = &now
	state.Error = message

	return writeJSON(r.StatePath(), state)
}
