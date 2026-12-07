package act

import (
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
)

func (h *HTTPHandler) listOutputFiles(w http.ResponseWriter, r *http.Request) {
	run, err := h.loadRun(r)
	if err != nil {
		httpError(w, err)
		return
	}

	files, err := run.ListOutputFiles()
	if err != nil {
		httpError(w, err)
		return
	}

	httpJSON(w, http.StatusOK, files)
}

func (h *HTTPHandler) getOutputFile(w http.ResponseWriter, r *http.Request) {
	run, err := h.loadRun(r)
	if err != nil {
		httpError(w, err)
		return
	}

	file, err := run.OpenOutputFile(r.PathValue("path"))
	if err != nil {
		httpError(w, err)
		return
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		httpError(w, err)
		return
	}

	disposition := mime.FormatMediaType(
		"attachment",
		map[string]string{
			"filename": info.Name(),
		},
	)

	w.Header().Set("Content-Disposition", disposition)
	w.Header().Set("X-Content-Type-Options", "nosniff")

	http.ServeContent(w, r, info.Name(), info.ModTime(), file)
}

func (h *HTTPHandler) httpReadInput(w http.ResponseWriter, r *http.Request, dir string) error {
	if r.Body == nil || r.Body == http.NoBody {
		return nil
	}

	r.Body = http.MaxBytesReader(w, r.Body, h.maxInputBytes)

	contentType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil {
		return err
	}

	switch contentType {
	case "application/json":
		return httpWriteInputFile(dir, "input.json", r.Body)

	case "multipart/form-data":
		return httpReadMultipart(r, dir)

	default:
		return fmt.Errorf("unsupported content type %q", contentType)
	}
}

func httpReadMultipart(r *http.Request, dir string) error {
	reader, err := r.MultipartReader()
	if err != nil {
		return err
	}

	for {
		part, err := reader.NextPart()

		if errors.Is(err, io.EOF) {
			// The multipart reader can stop before the end of the limited body.
			_, err := io.Copy(io.Discard, r.Body)
			return err
		}

		if err != nil {
			return err
		}

		name := part.FileName()

		if name == "" {
			if part.FormName() != "input" {
				part.Close()

				return fmt.Errorf("unknown input field %q", part.FormName())
			}

			name = "input.json"
		}

		writeErr := httpWriteInputFile(dir, name, part)

		closeErr := part.Close()

		if err := errors.Join(writeErr, closeErr); err != nil {
			return err
		}
	}
}

func httpWriteInputFile(dir string, name string, reader io.Reader) error {
	if !filepath.IsLocal(name) ||
		filepath.Base(name) != name ||
		name == "." {
		return fmt.Errorf("invalid input filename %q", name)
	}

	path := filepath.Join(dir, name)

	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if errors.Is(err, os.ErrExist) {
		return fmt.Errorf("duplicate input file %q", name)
	}
	if err != nil {
		return err
	}

	_, copyErr := io.Copy(file, reader)
	closeErr := file.Close()

	return errors.Join(copyErr, closeErr)
}
