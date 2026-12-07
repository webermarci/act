package act

import (
	"fmt"
	"os"
	"path/filepath"
)

type Task struct {
	Dir    string
	Config *Config
}

func LoadTask(dir string) (*Task, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}

	task := &Task{
		Dir: dir,
	}

	config, err := LoadConfig(task.ConfigPath())
	if err != nil {
		return nil, fmt.Errorf("load task %q: %w", dir, err)
	}

	task.Config = config

	return task, nil
}

func DiscoverTasks(root string) ([]*Task, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	tasks := []*Task{}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		candidate := Task{Dir: filepath.Join(root, entry.Name())}
		_, err := os.Stat(candidate.ConfigPath())
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		task, err := LoadTask(candidate.Dir)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, task)
	}
	return tasks, nil
}

// LoadTaskByID loads a direct child of root without discovering other tasks.
func LoadTaskByID(root, id string) (*Task, error) {
	if !filepath.IsLocal(id) || filepath.Base(id) != id || id == "." {
		return nil, os.ErrNotExist
	}
	dir := filepath.Join(root, id)
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, os.ErrNotExist
	}
	return LoadTask(dir)
}

func (t Task) DefinitionDir() string {
	return filepath.Join(t.Dir, "definition")
}

func (t Task) ConfigPath() string {
	return definitionConfigPath(t.DefinitionDir())
}

func (t Task) RunsDir() string {
	return filepath.Join(t.Dir, "runs")
}
