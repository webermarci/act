package act

import (
	"context"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

type OutputFile struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

func (r Run) collectOutputs(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	ids := r.config.Output
	if ids == nil {
		ids = r.config.StepIDs()
	}

	if err := os.RemoveAll(r.OutputDir()); err != nil {
		return err
	}
	if err := os.MkdirAll(r.OutputDir(), 0700); err != nil {
		return err
	}

	for _, id := range ids {
		root, err := os.OpenRoot(r.StepOutputDir(id))
		if err != nil {
			return err
		}

		err = fs.WalkDir(root.FS(), ".", func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if !entry.Type().IsRegular() {
				return nil
			}
			source, err := openRegular(root, path)
			if err != nil {
				return err
			}
			defer source.Close()

			target := filepath.Join(r.OutputDir(), id, filepath.FromSlash(path))
			if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
				return err
			}
			dest, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err != nil {
				return err
			}

			_, err = io.Copy(dest, source)
			closeErr := dest.Close()
			if err != nil {
				return err
			}
			return closeErr
		})
		root.Close()
		if err != nil {
			return err
		}
	}

	return ctx.Err()
}

func (r Run) ListOutputFiles() ([]OutputFile, error) {
	if err := r.checkOutputReady(); err != nil {
		return nil, err
	}

	root, err := os.OpenRoot(r.OutputDir())
	if err != nil {
		return nil, err
	}
	defer root.Close()

	result := []OutputFile{}
	err = fs.WalkDir(root.FS(), ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		result = append(result, OutputFile{path, info.Size()})
		return nil
	})
	return result, err
}

func (r Run) OpenOutputFile(path string) (*os.File, error) {
	if err := r.checkOutputReady(); err != nil {
		return nil, err
	}

	root, err := os.OpenRoot(r.OutputDir())
	if err != nil {
		return nil, err
	}
	defer root.Close()

	return openRegular(root, path)
}

func openRegular(root *os.Root, path string) (*os.File, error) {
	if !fs.ValidPath(path) || path == "." {
		return nil, os.ErrNotExist
	}

	parts := strings.Split(path, "/")
	for i := range parts {
		name := filepath.Join(parts[:i+1]...)
		info, err := root.Lstat(name)
		if err != nil {
			return nil, err
		}
		if i < len(parts)-1 && !info.IsDir() || i == len(parts)-1 && !info.Mode().IsRegular() {
			return nil, os.ErrNotExist
		}
	}

	file, err := root.OpenFile(filepath.FromSlash(path), os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}

	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, err
	}
	if !info.Mode().IsRegular() {
		file.Close()
		return nil, os.ErrNotExist
	}

	return file, nil
}

func (r Run) checkOutputReady() error {
	state, err := r.State()
	if err != nil {
		return err
	}
	if state.Status != StatusSucceeded {
		return ErrOutputUnavailable
	}

	return nil
}
