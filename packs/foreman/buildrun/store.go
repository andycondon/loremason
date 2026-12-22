package buildrun

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// The files of a run folder.
const (
	runFile   = "run.json"
	tasksDir  = "tasks"
	stateFile = "state.json"
	planFile  = "plan.json"
)

// Store reads and writes a run folder's files: run.json, and each task's
// tasks/<task>/state.json and plan.json. Each file is written whole or not at
// all, so a run cut off midway leaves the last whole state.
type Store struct {
	Folder string
}

// Load reads the run, with its tasks by ID and their plans.
func (s Store) Load() (*Run, error) {
	r := &Run{}
	if err := read(filepath.Join(s.Folder, runFile), r); err != nil {
		return nil, fmt.Errorf("%s holds no run: %w", s.Folder, err)
	}
	r.Folder = Path(s.Folder)
	entries, err := os.ReadDir(filepath.Join(s.Folder, tasksDir))
	if errors.Is(err, fs.ErrNotExist) {
		return r, nil
	}
	if err != nil {
		return nil, err
	}
	for _, e := range entries { // sorted by name
		dir := filepath.Join(s.Folder, tasksDir, e.Name())
		t := &TaskState{}
		err := read(filepath.Join(dir, stateFile), t)
		if errors.Is(err, fs.ErrNotExist) {
			continue // cut off before the task's first state was written
		}
		if err != nil {
			return nil, err
		}
		plan := &Plan{}
		switch err := read(filepath.Join(dir, planFile), plan); {
		case err == nil:
			t.Plan = plan
		case !errors.Is(err, fs.ErrNotExist):
			return nil, err
		}
		r.Tasks = append(r.Tasks, t)
	}
	return r, nil
}

// SaveRun writes run.json.
func (s Store) SaveRun(r *Run) error {
	return write(filepath.Join(s.Folder, runFile), r)
}

// SaveTask writes a task's plan, when it has one, and then its state.
func (s Store) SaveTask(t *TaskState) error {
	return saveTask(filepath.Join(s.Folder, tasksDir, string(t.Task)), t)
}

// SaveNewTasks writes tasks the run didn't have. The run's first tasks
// appear all at once or not at all, so a run cut off while saving them saves
// them again rather than building a part of them.
func (s Store) SaveNewTasks(tasks []*TaskState) error {
	final := filepath.Join(s.Folder, tasksDir)
	if _, err := os.Stat(final); !errors.Is(err, fs.ErrNotExist) {
		if err != nil {
			return err
		}
		for _, t := range tasks {
			if err := s.SaveTask(t); err != nil {
				return err
			}
		}
		return nil
	}
	tmp, err := os.MkdirTemp(s.Folder, "."+tasksDir+".*.tmp")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp) // nothing left to remove once it is renamed
	for _, t := range tasks {
		if err := saveTask(filepath.Join(tmp, string(t.Task)), t); err != nil {
			return err
		}
	}
	if err := os.Chmod(tmp, 0o755); err != nil {
		return err
	}
	return os.Rename(tmp, final)
}

func saveTask(dir string, t *TaskState) error {
	if t.Plan != nil {
		if err := write(filepath.Join(dir, planFile), t.Plan); err != nil {
			return err
		}
	}
	return write(filepath.Join(dir, stateFile), t)
}

func read(path string, into any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, into); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// write writes v as JSON to path, whole or not at all.
func write(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return writeFile(path, append(data, '\n'))
}

// writeFile writes data to path by writing a temporary file beside it and
// renaming that over it.
func writeFile(path string, data []byte) (err error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			os.Remove(f.Name())
		}
	}()
	_, err = f.Write(data)
	if err == nil {
		err = f.Chmod(0o644)
	}
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
