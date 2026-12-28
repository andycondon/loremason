package circuit_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/packs/sparky/circuit"
)

// write puts the named files, with their text, in a temp folder and returns it.
func write(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600))
	}
	return dir
}

func TestReadSaysWhereItLooked(t *testing.T) {
	dir := write(t, map[string]string{"lamp.kicad_sch": ""})

	_, err := circuit.Read(filepath.Join(dir, "lamp.kicad_sch"))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "there is no intended circuit")
	assert.Contains(t, err.Error(), filepath.Join(dir, "lamp.circuit.yaml"))
}

func TestReadNeedsTheSchematic(t *testing.T) {
	dir := write(t, map[string]string{"lamp.circuit.yaml": "parts: {U1: bom_aaaaaa}\n"})

	_, err := circuit.Read(filepath.Join(dir, "lamp.kicad_sch"))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "there is no schematic at "+filepath.Join(dir, "lamp.kicad_sch"))
}

func TestPathForNeedsASchematic(t *testing.T) {
	path, err := circuit.PathFor("x/board.kicad_sch")
	require.NoError(t, err)
	assert.Equal(t, "x/board.circuit.yaml", path)

	_, err = circuit.PathFor("x/board.kicad_pcb")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "give the board's .kicad_sch file")
}

func TestReadTakesTheFileOfThatBoard(t *testing.T) {
	dir := write(t, map[string]string{
		"lamp.kicad_sch":    "",
		"lamp.circuit.yaml": "parts: {U1: bom_aaaaaa}\n",
		"fan.kicad_sch":     "",
		"fan.circuit.yaml":  "parts: {M1: bom_bbbbbb}\n",
	})

	c, err := circuit.Read(filepath.Join(dir, "fan.kicad_sch"))

	require.NoError(t, err)
	assert.Equal(t, filepath.Join(dir, "fan.circuit.yaml"), c.Path)
	assert.Equal(t, []circuit.Part{{Ref: "M1", BOMLine: "bom_bbbbbb", At: 1}}, c.Parts)
}

func TestSavePutsTheTextInTheFile(t *testing.T) {
	root := write(t, map[string]string{"circuit.yaml": "parts:\n  U1: bom_a\n"})
	real := filepath.Join(root, "circuit.yaml")
	require.NoError(t, os.Chmod(real, 0o640))
	link := filepath.Join(root, "link.yaml")
	require.NoError(t, os.Symlink("circuit.yaml", link))
	text, err := os.ReadFile(link)
	require.NoError(t, err)
	c := circuit.Parse(text)
	c.Path = link

	require.NoError(t, circuit.Save(c, []byte("parts:\n  U1: bom_b\n")))

	got, err := os.ReadFile(real)
	require.NoError(t, err)
	assert.Equal(t, "parts:\n  U1: bom_b\n", string(got))
	info, err := os.Stat(real)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o640), info.Mode().Perm())
	info, err = os.Lstat(link)
	require.NoError(t, err)
	assert.NotZero(t, info.Mode()&os.ModeSymlink)
	left, err := os.ReadDir(root)
	require.NoError(t, err)
	assert.Len(t, left, 2)
}

func TestSaveLeavesAFileThatChangedAfterItWasRead(t *testing.T) {
	root := write(t, map[string]string{"circuit.yaml": "parts:\n  U1: bom_a # edited since\n"})
	c := circuit.Parse([]byte("parts:\n  U1: bom_a\n"))
	c.Path = filepath.Join(root, "circuit.yaml")

	err := circuit.Save(c, []byte("parts:\n  U1: bom_b\n"))

	assert.ErrorContains(t, err, "changed after it was read; run the command again")
	got, err := os.ReadFile(c.Path)
	require.NoError(t, err)
	assert.Equal(t, "parts:\n  U1: bom_a # edited since\n", string(got))
	left, err := os.ReadDir(root)
	require.NoError(t, err)
	assert.Len(t, left, 1)
}
