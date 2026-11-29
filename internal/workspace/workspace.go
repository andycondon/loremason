// Package workspace finds or creates a loremason workspace and reads its configuration.
package workspace

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// Env names the environment variable that points at a workspace explicitly.
const Env = "LOREMASON_WORKSPACE"

const marker = ".loremason"

// ErrExists and ErrNested are the reasons Create refuses a folder.
var ErrExists = errors.New("already a workspace")
var ErrNested = errors.New("inside another workspace")

// Workspace is a folder with a .loremason marker.
type Workspace struct {
	Root   string
	Config Config
}

// Config is .loremason/config.yaml.
type Config struct {
	Version string `yaml:"version"` // the loremason version this workspace uses
}

// Find opens the workspace that override names, or, when override is empty,
// the nearest one at or above dir.
func Find(dir, override string) (*Workspace, error) {
	if override != "" {
		if !isMarked(override) {
			return nil, fmt.Errorf("%s is %s, which has no %s folder", Env, override, marker)
		}
		return open(override)
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	root, err := Nearest(abs)
	if err != nil {
		return nil, err
	}
	if root == "" {
		return nil, fmt.Errorf("no workspace here: no %s folder in %s or any folder above it", marker, abs)
	}
	return open(root)
}

// Nearest returns the root of the nearest workspace at or above dir, or "" when
// there is none. Unlike Find, it doesn't read the config, so a broken
// workspace still counts.
func Nearest(dir string) (string, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for d := dir; ; {
		if isMarked(d) {
			return d, nil
		}
		parent := filepath.Dir(d)
		if parent == d {
			return "", nil
		}
		d = parent
	}
}

// Create makes dir a workspace whose config names version, creating dir and its
// parents as needed. It refuses a dir that is already a workspace (ErrExists),
// or one inside another (ErrNested, naming the outer root) unless nested is
// set. A refused dir is left unchanged.
func Create(dir, version string, nested bool) (*Workspace, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if isMarked(dir) {
		return nil, fmt.Errorf("%s is %w", dir, ErrExists)
	}
	outer, err := Nearest(dir)
	if err != nil {
		return nil, err
	}
	if outer != "" && !nested {
		return nil, fmt.Errorf("%s is inside the workspace %s: %w", dir, outer, ErrNested)
	}
	if err := os.MkdirAll(filepath.Join(dir, marker), 0o755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, marker, "config.yaml"), []byte("version: "+version+"\n"), 0o644); err != nil {
		return nil, err
	}
	return open(dir)
}

// CheckVersion returns an error when the workspace's config names a
// loremason version other than running.
func (w *Workspace) CheckVersion(running string) error {
	if w.Config.Version != running {
		return fmt.Errorf("this is mason %s, but the workspace uses %s", running, w.Config.Version)
	}
	return nil
}

func isMarked(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, marker))
	return err == nil && info.IsDir()
}

func open(root string) (*Workspace, error) {
	path := filepath.Join(root, marker, "config.yaml")
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%s is missing; it needs a line such as `version: 0.0.1`", path)
	}
	if err != nil {
		return nil, err
	}
	w := &Workspace{Root: root}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&w.Config); err != nil && err != io.EOF {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if w.Config.Version == "" {
		return nil, fmt.Errorf("%s: `version` is missing", path)
	}
	return w, nil
}
