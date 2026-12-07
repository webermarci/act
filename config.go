package act

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"
)

const ConfigFilename = "act.yml"

func definitionConfigPath(dir string) string {
	path := filepath.Join(dir, ConfigFilename)
	if _, err := os.Stat(path); os.IsNotExist(err) {
		legacyPath := filepath.Join(dir, "execat.yml")
		if _, err := os.Stat(legacyPath); !os.IsNotExist(err) {
			return legacyPath
		}
	}
	return path
}

var stepIDPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

type Config struct {
	Name        string          `yaml:"name,omitempty" json:"name"`
	Description string          `yaml:"description,omitempty" json:"description"`
	Input       string          `yaml:"input,omitempty" json:"input"`
	Steps       map[string]Step `yaml:"steps" json:"steps"`
	Output      []string        `yaml:"output,omitempty" json:"output"`
}

type Step struct {
	Exec      string   `yaml:"exec" json:"exec"`
	DependsOn []string `yaml:"depends_on,omitempty" json:"depends_on"`
}

func (c Config) MarshalJSON() ([]byte, error) {
	type configJSON Config

	if c.Output == nil {
		c.Output = []string{}
	}

	return json.Marshal(configJSON(c))
}

func (s Step) MarshalJSON() ([]byte, error) {
	type stepJSON Step

	if s.DependsOn == nil {
		s.DependsOn = []string{}
	}

	return json.Marshal(stepJSON(s))
}

func (c Config) clone() Config {
	c.Output = slices.Clone(c.Output)
	c.Steps = maps.Clone(c.Steps)

	for id, step := range c.Steps {
		step.DependsOn = slices.Clone(step.DependsOn)
		c.Steps[id] = step
	}

	return c
}

func LoadConfig(path string) (*Config, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	config, err := ParseConfig(file)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	return config, nil
}

func ParseConfig(reader io.Reader) (*Config, error) {
	decoder := yaml.NewDecoder(reader)
	decoder.KnownFields(true)

	var config Config

	if err := decoder.Decode(&config); err != nil {
		return nil, fmt.Errorf("decode config: %w", err)
	}

	var extra any

	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err != nil {
			return nil, fmt.Errorf("decode config: %w", err)
		}

		return nil, errors.New("multiple YAML documents are not supported")
	}

	if err := config.Validate(); err != nil {
		return nil, err
	}

	return &config, nil
}

func (c Config) Validate() error {
	stepNames := make(map[string]string, len(c.Steps))

	for _, id := range c.StepIDs() {
		name := strings.ToLower(id)

		if name == "task" {
			return fmt.Errorf("invalid step ID %q: task is reserved", id)
		}

		if other, exists := stepNames[name]; exists {
			return fmt.Errorf("step IDs %q and %q differ only in case", other, id)
		}

		stepNames[name] = id
	}

	if len(c.Steps) == 0 {
		return errors.New("at least one step is required")
	}

	for _, id := range c.StepIDs() {
		step := c.Steps[id]

		if !stepIDPattern.MatchString(id) {
			return fmt.Errorf("invalid step ID %q", id)
		}

		if err := step.Validate(); err != nil {
			return fmt.Errorf("step %q: %w", id, err)
		}

		seen := make(map[string]bool)

		for _, dependency := range step.DependsOn {
			if _, exists := c.Steps[dependency]; !exists {
				return fmt.Errorf("step %q: unknown dependency %q", id, dependency)
			}

			if seen[dependency] {
				return fmt.Errorf("step %q: duplicate dependency %q", id, dependency)
			}

			seen[dependency] = true
		}
	}

	if err := c.validateDAG(); err != nil {
		return err
	}

	seen := make(map[string]bool)

	for _, id := range c.Output {
		if _, exists := c.Steps[id]; !exists {
			return fmt.Errorf("unknown output step %q", id)
		}

		if seen[id] {
			return fmt.Errorf("duplicate output step %q", id)
		}

		seen[id] = true
	}

	return nil
}

func (c Config) StepIDs() []string {
	ids := make([]string, 0, len(c.Steps))

	for id := range c.Steps {
		ids = append(ids, id)
	}

	slices.Sort(ids)

	return ids
}

func (c Config) validateDAG() error {
	visiting := make(map[string]bool)
	visited := make(map[string]bool)

	var visit func(string) error

	visit = func(id string) error {
		if visiting[id] {
			return fmt.Errorf("dependency cycle detected at step %q", id)
		}

		if visited[id] {
			return nil
		}

		visiting[id] = true

		for _, dependency := range c.Steps[id].DependsOn {
			if err := visit(dependency); err != nil {
				return err
			}
		}

		delete(visiting, id)
		visited[id] = true

		return nil
	}

	for _, id := range c.StepIDs() {
		if err := visit(id); err != nil {
			return err
		}
	}

	return nil
}

func (s Step) Validate() error {
	if strings.TrimSpace(s.Exec) == "" {
		return errors.New("exec is required")
	}
	return nil
}
