package act

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

type InteractionRequest struct {
	Title       string         `json:"title"`
	Description string         `json:"description,omitempty"`
	Schema      map[string]any `json:"schema"`
}

type Interaction struct {
	Step     string             `json:"step"`
	ID       string             `json:"id"`
	Request  InteractionRequest `json:"request"`
	Answered bool               `json:"answered"`
}

func (r Run) StepInteractionsDir(step string) string {
	return filepath.Join(r.StepDir(step), "interactions")
}

func (r Run) interactionPath(step, id string) (string, error) {
	if _, ok := r.config.Steps[step]; !ok {
		return "", ErrStepNotFound
	}
	if !stepIDPattern.MatchString(id) {
		return "", ErrInteractionNotFound
	}

	path := filepath.Join(r.StepInteractionsDir(step), id)
	for _, p := range []string{r.StepDir(step), r.StepInteractionsDir(step), path} {
		info, err := os.Lstat(p)
		if err != nil {
			return "", err
		}
		if !info.IsDir() {
			return "", ErrInteractionNotFound
		}
	}

	return path, nil
}

func (r Run) readInteraction(step, id string) (Interaction, error) {
	path, err := r.interactionPath(step, id)
	if err != nil {
		return Interaction{}, err
	}

	requestPath := filepath.Join(path, "request.json")
	info, err := os.Lstat(requestPath)
	if err != nil {
		return Interaction{}, err
	}
	if !info.Mode().IsRegular() {
		return Interaction{}, ErrInteractionNotFound
	}

	request, err := readJSON[InteractionRequest](requestPath)
	if err != nil {
		return Interaction{}, err
	}
	if request.Schema == nil {
		return Interaction{}, fmt.Errorf("%w: interaction schema required", ErrInvalidInput)
	}

	info, err = os.Lstat(filepath.Join(path, "response.json"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return Interaction{}, err
	}
	if err == nil && !info.Mode().IsRegular() {
		return Interaction{}, ErrInvalidInput
	}

	return Interaction{Step: step, ID: id, Request: request, Answered: err == nil}, nil
}

// ListInteractions returns published requests, including answered requests.
func (r Run) ListInteractions() ([]Interaction, error) {
	return r.listInteractions(r.config.StepIDs())
}

func (r Run) listInteractions(steps []string) ([]Interaction, error) {
	result := []Interaction{}

	for _, step := range steps {
		entries, err := os.ReadDir(r.StepInteractionsDir(step))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}

		for _, entry := range entries {
			if !entry.IsDir() || !stepIDPattern.MatchString(entry.Name()) {
				continue
			}

			item, err := r.readInteraction(step, entry.Name())
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, err
			}

			result = append(result, item)
		}
	}

	return result, nil
}

// Respond validates and atomically publishes a single response to a running step.
func (r Run) Respond(step, id string, answer any) error {
	path, err := r.interactionPath(step, id)
	if err != nil {
		return err
	}

	// Lock outside the request directory; cooperating API writers serialize responses.
	lock, err := lockFileBlocking(filepath.Join(r.StepDir(step), ".interactions.lock"))
	if err != nil {
		return err
	}
	defer lock.Close()

	item, err := r.readInteraction(step, id)
	if err != nil {
		return err
	}
	if item.Answered {
		return ErrAlreadyAnswered
	}

	state, err := r.StepState(step)
	if err != nil {
		return err
	}
	if state.Status != StatusRunning {
		return ErrInvalidState
	}

	if err := validateInteractionValue(item.Request.Schema, answer); err != nil {
		return err
	}

	return writeJSON(filepath.Join(path, "response.json"), answer)
}

func (r Run) persistStepState(step string, state StepState) error {
	lock, err := lockFileBlocking(filepath.Join(r.StepDir(step), ".interactions.lock"))
	if err != nil {
		return err
	}
	defer lock.Close()

	return writeJSON(r.StepStatePath(step), state)
}

// ReadResponse returns the published JSON response.
func (r Run) ReadResponse(step, id string) (json.RawMessage, error) {
	if _, err := r.interactionPath(step, id); err != nil {
		return nil, err
	}
	return r.readStepJSON(step, "interactions/"+id+"/response.json")
}

// StepMetadata reads optional application-defined JSON metadata.
func (r Run) StepMetadata(step string) (json.RawMessage, error) {
	return r.readStepJSON(step, "metadata.json")
}

func (r Run) readStepJSON(step, path string) (json.RawMessage, error) {
	if _, ok := r.config.Steps[step]; !ok {
		return nil, ErrStepNotFound
	}

	root, err := os.OpenRoot(r.Dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()

	file, err := openRegular(root, "steps/"+step+"/"+path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var value json.RawMessage
	decoder := json.NewDecoder(file)
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, ErrInvalidInput
	}

	return value, nil
}
