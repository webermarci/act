package act

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

func lockFile(path string) (*os.File, error) {
	return lock(path, syscall.LOCK_EX|syscall.LOCK_NB)
}

func lockFileBlocking(path string) (*os.File, error) {
	return lock(path, syscall.LOCK_EX)
}

func lock(path string, operation int) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}

	for {
		err = syscall.Flock(int(file.Fd()), operation)
		if !errors.Is(err, syscall.EINTR) {
			break
		}
	}
	if err != nil {
		file.Close()

		if errors.Is(err, syscall.EWOULDBLOCK) ||
			errors.Is(err, syscall.EAGAIN) {
			return nil, fmt.Errorf("%w: %s", errFileLocked, path)
		}

		return nil, fmt.Errorf("lock %q: %w", path, err)
	}

	return file, nil
}

func (r Run) lock() (*os.File, error) {
	path := filepath.Join(r.Dir, "run.lock")

	file, err := lockFile(path)
	if errors.Is(err, errFileLocked) {
		return nil, fmt.Errorf("%w: %s", ErrRunLocked, r.ID)
	}

	return file, err
}
