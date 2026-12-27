package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/packs/sparky/sparkytest"
)

// TestAcceptGolden holds what sparky accept prints, case by case. It runs in
// the board's folder, and hides that folder where it is printed.
func TestAcceptGolden(t *testing.T) {
	withR11 := netlist([]string{"U1", "R2=10k", "R11=330"}, netOf("U1.2", "R2.1", "R11.1"))
	cases := []struct {
		name, drawing string
		agent         bool // a variable that marks an agent's commands is set
		args          []string
	}{
		{name: "approved", drawing: withR11, args: []string{"--line", "R11=" + pullLineID}},
		{name: "agent", drawing: withR11, agent: true, args: []string{"--line", "R11=" + pullLineID}},
		{name: "line-missing", drawing: withR11},
		{name: "nothing", drawing: goodDrawing},
	}
	pkgDir, err := os.Getwd()
	require.NoError(t, err)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorkspace(t, boardRecords())
			board := newBoard(t, goodCircuit)
			t.Chdir(board)
			sparkytest.FakeKiCad(t, c.drawing)
			atATerminal(t, "yes\n", nil)
			if c.agent {
				t.Setenv("CLAUDECODE", "1")
			}
			var sb strings.Builder
			goldenRun(t, &sb, append([]string{"accept", "board.kicad_sch"}, c.args...)...)
			got := sb.String()
			if real, err := filepath.EvalSymlinks(board); err == nil && real != board {
				got = strings.ReplaceAll(got, real, "<board>")
			}
			got = strings.ReplaceAll(got, board, "<board>")
			compareGolden(t, filepath.Join(pkgDir, "testdata", "accept", c.name+".txt"), normalise(w, got))
		})
	}
}
