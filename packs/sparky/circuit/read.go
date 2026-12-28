package circuit

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	schematicExt = ".kicad_sch"
	circuitExt   = ".circuit.yaml"
)

// PathFor returns where a schematic's intended circuit is: beside it, under the
// same name, so x/board.kicad_sch has x/board.circuit.yaml. A path that
// doesn't end in .kicad_sch is an error. It reads no disk.
func PathFor(schematic string) (string, error) {
	return beside(schematic, circuitExt)
}

// beside returns the path of a schematic's file with the extension ext.
func beside(schematic, ext string) (string, error) {
	base, ok := strings.CutSuffix(schematic, schematicExt)
	if !ok {
		return "", fmt.Errorf("%s isn't a KiCad schematic; give the board's %s file", schematic, schematicExt)
	}
	return base + ext, nil
}

// Read reads the intended circuit beside a schematic, which must be there. The
// schematic itself isn't read. An error means a file is missing or unreadable;
// what is wrong inside the intended circuit is in Circuit.Faults, as Parse
// says.
func Read(schematic string) (Circuit, error) {
	path, err := PathFor(schematic)
	if err != nil {
		return Circuit{}, err
	}
	info, err := os.Stat(schematic)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return Circuit{}, fmt.Errorf("there is no schematic at %s", schematic)
	case err != nil:
		return Circuit{}, err
	case info.IsDir():
		return Circuit{}, fmt.Errorf("%s is a folder, not a KiCad schematic", schematic)
	}
	text, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return Circuit{}, fmt.Errorf("there is no intended circuit for %s: looked for it at %s", schematic, path)
	case err != nil:
		return Circuit{}, err
	}
	c := Parse(text)
	c.Path = path
	return c, nil
}

// Save puts text in the file at c.Path, which Read set, in one step: the file
// keeps its permissions, and a path that is a symlink stays one. When the file
// no longer holds c.Text, nothing is written. A failed write leaves the old
// file whole.
func Save(c Circuit, text []byte) (err error) {
	changed := fmt.Errorf("%s changed after it was read; run the command again", c.Path)
	path, err := filepath.EvalSymlinks(c.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return changed
	}
	if err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	// A new file beside the old one, renamed over it once it is whole.
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer func() {
		if err != nil {
			os.Remove(tmp)
		}
	}()
	_, err = f.Write(text)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Chmod(tmp, info.Mode().Perm()); err != nil {
		return err
	}
	now, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !bytes.Equal(now, c.Text) {
		return changed
	}
	return os.Rename(tmp, path)
}
