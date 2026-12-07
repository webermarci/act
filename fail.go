package act

import (
	"fmt"
	"time"
)

// Fail marks a queued or interrupted run as failed without executing it.
// An actively executing run cannot be failed while its lock is held.
// Terminal steps are preserved. The cause must not be nil.
func (r Run) Fail(cause error) error {
	if cause == nil {
		return ErrNilCause
	}

	lock, err := r.lock()
	if err != nil {
		return err
	}
	defer lock.Close()

	state, err := r.State()
	if err != nil {
		return err
	}

	if state.Status != StatusQueued &&
		state.Status != StatusRunning {
		return fmt.Errorf(
			"%w: run %q cannot fail from status %q",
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

		if step.Status.IsTerminal() {
			continue
		}

		if step.Status != StatusQueued &&
			step.Status != StatusRunning {
			return fmt.Errorf(
				"%w: step %q has unexpected status %q",
				ErrInvalidState,
				id,
				step.Status,
			)
		}
	}

	now := time.Now().UTC()
	message := cause.Error()

	for _, id := range r.config.StepIDs() {
		step := steps[id]

		switch step.Status {
		case StatusRunning:
			step.Status = StatusFailed

		case StatusQueued:
			step.Status = StatusSkipped

		default:
			continue
		}

		step.FinishedAt = &now
		step.Error = message

		if err := r.persistStepState(id, step); err != nil {
			return fmt.Errorf("persist step %q: %w", id, err)
		}
	}

	state.Status = StatusFailed
	state.FinishedAt = &now
	state.Error = message

	return writeJSON(r.StatePath(), state)
}
