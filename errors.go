package act

import "errors"

var (
	ErrRunLocked           = errors.New("run is locked")
	ErrInvalidState        = errors.New("invalid state")
	ErrAlreadyAnswered     = errors.New("already answered")
	ErrStepNotFound        = errors.New("step not found")
	ErrInteractionNotFound = errors.New("interaction not found")
	errFileLocked          = errors.New("file is locked")
	ErrInvalidInput        = errors.New("invalid input")
	ErrSchemaValidation    = errors.New("schema validation failed")
	ErrOutputUnavailable   = errors.New("run output is not available")
	ErrNilCause            = errors.New("failure cause is nil")
)
