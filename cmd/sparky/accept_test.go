package main

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/internal/workspace"
	"github.com/andycondon/loremason/packs/sparky/sparkytest"
)

// changedDrawing is goodDrawing with another value on R2.
var changedDrawing = netlist([]string{"U1", "R2=10k"}, netOf("U1.2", "R2.1"))

// acceptedCircuit is goodCircuit once changedDrawing is accepted.
var acceptedCircuit = strings.Replace(goodCircuit, "4k7", "10k", 1)

// noAgent clears the variables that mark an agent's commands, since an agent
// may be running these tests.
func noAgent(t *testing.T) {
	t.Helper()
	for _, name := range agentEnvVars {
		t.Setenv(name, "") // restores it after the test
		require.NoError(t, os.Unsetenv(name))
	}
}

// typing is an input that calls asked when it is first read.
type typing struct {
	asked func()
	input io.Reader
}

func (r *typing) Read(p []byte) (int, error) {
	if r.asked != nil {
		r.asked()
		r.asked = nil
	}
	return r.input.Read(p)
}

// atATerminal plays a person at a terminal who types input. asked, unless nil,
// runs when sparky reads the answer.
func atATerminal(t *testing.T, input string, asked func()) {
	t.Helper()
	noAgent(t)
	typed(t, input, asked)
	old := atTerminal
	atTerminal = func() bool { return true }
	t.Cleanup(func() { atTerminal = old })
}

// typed gives sparky input to read.
func typed(t *testing.T, input string, asked func()) {
	t.Helper()
	old := answers
	answers = &typing{asked: asked, input: strings.NewReader(input)}
	t.Cleanup(func() { answers = old })
}

// drawnBoard is a workspace, and the current folder a board with goodCircuit
// that KiCad reads as drawing.
func drawnBoard(t *testing.T, drawing string) {
	t.Helper()
	newWorkspace(t, boardRecords())
	t.Chdir(newBoard(t, goodCircuit))
	sparkytest.FakeKiCad(t, drawing)
}

func fileText(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(data)
}

// standardStreams puts a terminal or a pipe in os.Stdin and os.Stdout for the
// rest of the test, so that atTerminal judges real files.
func standardStreams(t *testing.T, inTerminal, outTerminal bool) {
	t.Helper()
	stream := func(isTerm bool, end int) *os.File {
		if isTerm {
			return terminal(t)
		}
		r, w, err := os.Pipe()
		require.NoError(t, err)
		t.Cleanup(func() {
			r.Close()
			w.Close()
		})
		return []*os.File{r, w}[end]
	}
	in, out := stream(inTerminal, 0), stream(outTerminal, 1)
	oldIn, oldOut := os.Stdin, os.Stdout
	t.Cleanup(func() { os.Stdin, os.Stdout = oldIn, oldOut })
	os.Stdin, os.Stdout = in, out
}

// terminal opens a new pseudo-terminal, which runs no program. Only Linux is
// sure to have one here; elsewhere the test is skipped without it.
func terminal(t *testing.T) *os.File {
	t.Helper()
	f, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil && runtime.GOOS != "linux" {
		t.Skipf("no terminal to test with: %v", err)
	}
	require.NoError(t, err)
	t.Cleanup(func() { f.Close() })
	if !isTerminal(f) {
		if runtime.GOOS != "linux" {
			t.Skip("/dev/ptmx doesn't count as a terminal here")
		}
		require.Fail(t, "/dev/ptmx doesn't count as a terminal")
	}
	return f
}

func TestThePersonApproves(t *testing.T) {
	// The drawing fails the comparison with the records, which accept ignores.
	drawnBoard(t, strings.Replace(changedDrawing, ">BUF1<", ">BUF2<", 1))
	var atTheQuestion string
	atATerminal(t, "yes\n", func() { atTheQuestion = fileText(t, "board.circuit.yaml") })

	code, out, errOut := sparky("accept", "board.kicad_sch")

	require.Equal(t, 0, code, out+errOut)
	assert.Contains(t, out, "give R2 value 10k in place of 4k7\n")
	assert.Equal(t, goodCircuit, atTheQuestion)
	assert.Equal(t, acceptedCircuit, fileText(t, "board.circuit.yaml"))
	_, checked, _ := sparky("check", "board.kicad_sch")
	assert.Contains(t, checked, "the drawing against the intended circuit:\nno differences\n")
}

func TestThePersonDoesntApprove(t *testing.T) {
	for name, input := range map[string]string{
		"no": "no\n", "only y": "y\n", "nothing typed": "\n", "end of input": "", "yes cut off": "yes",
	} {
		t.Run(name, func(t *testing.T) {
			drawnBoard(t, changedDrawing)
			atATerminal(t, input, nil)

			code, out, _ := sparky("accept", "board.kicad_sch")

			assert.Equal(t, 1, code)
			assert.Contains(t, out, "nothing was written")
			assert.Equal(t, goodCircuit, fileText(t, "board.circuit.yaml"))
		})
	}
}

func TestAnAgentsAnswerIsntApproval(t *testing.T) {
	refused := func(t *testing.T) {
		t.Helper()
		code, out, _ := sparky("accept", "board.kicad_sch")

		assert.Equal(t, 1, code)
		assert.Contains(t, out, "give R2 value 10k in place of 4k7\n")
		assert.Contains(t, out, "a person has to approve")
		assert.Contains(t, out, " sparky accept board.kicad_sch\n")
		assert.Equal(t, goodCircuit, fileText(t, "board.circuit.yaml"))
	}
	for _, row := range []struct {
		name            string
		inTerm, outTerm bool
	}{
		{"input a terminal and output a pipe", true, false},
		{"input a pipe and output a terminal", false, true},
		// The only row written, so the others are refused for the pipe alone.
		{"input and output both terminals", true, true},
	} {
		t.Run("yes with "+row.name, func(t *testing.T) {
			drawnBoard(t, changedDrawing)
			noAgent(t)
			typed(t, "yes\n", nil)
			standardStreams(t, row.inTerm, row.outTerm)

			if !row.inTerm || !row.outTerm {
				refused(t)
				return
			}
			code, out, errOut := sparky("accept", "board.kicad_sch")

			require.Equal(t, 0, code, out+errOut)
			assert.Equal(t, acceptedCircuit, fileText(t, "board.circuit.yaml"))
		})
	}
	for _, name := range []string{
		"CLAUDECODE", "CLAUDE_CODE_SESSION_ID", "AI_AGENT", "CODEX_SANDBOX",
		"CODEX_SANDBOX_NETWORK_DISABLED", "CURSOR_AGENT", "GEMINI_CLI",
	} {
		for value, set := range map[string]string{"set": "1", "set to nothing": ""} {
			t.Run("yes at a terminal with "+name+" "+value, func(t *testing.T) {
				drawnBoard(t, changedDrawing)
				atATerminal(t, "yes\n", nil)
				t.Setenv(name, set)

				refused(t)
			})
		}
	}
}

func TestTheCommandToApproveWithNamesTheFolderAndTheWorkspace(t *testing.T) {
	refusedCommand := func(t *testing.T, schematic string) string {
		t.Helper()
		noAgent(t)
		typed(t, "", nil)
		code, out, errOut := sparky("accept", schematic)
		require.Equal(t, 1, code, out+errOut)
		_, command, found := strings.Cut(out, "run this there:\n  ")
		require.True(t, found, out)
		return strings.TrimSuffix(command, "\n")
	}
	folder := func(t *testing.T) string {
		t.Helper()
		dir, err := os.Getwd()
		require.NoError(t, err)
		return workspace.ShellQuote(dir)
	}

	t.Run("the variable set", func(t *testing.T) {
		drawnBoard(t, changedDrawing)
		root := workspace.ShellQuote(os.Getenv(workspaceEnv))

		command := refusedCommand(t, "board.kicad_sch")

		assert.Equal(t, "cd "+folder(t)+" && LOREMASON_WORKSPACE="+root+" sparky accept board.kicad_sch", command)
	})
	t.Run("the variable not set, inside the workspace", func(t *testing.T) {
		w := newWorkspace(t, boardRecords())
		require.NoError(t, os.Unsetenv(workspaceEnv)) // newWorkspace's Setenv restores it
		dir := filepath.Join(w.Root, "board")
		require.NoError(t, os.CopyFS(dir, os.DirFS(newBoard(t, goodCircuit))))
		t.Chdir(dir)
		sparkytest.FakeKiCad(t, changedDrawing)

		command := refusedCommand(t, "board.kicad_sch")

		assert.Equal(t, "cd "+folder(t)+" && sparky accept board.kicad_sch", command)
	})
	t.Run("a schematic a shell would expand", func(t *testing.T) {
		drawnBoard(t, changedDrawing)
		require.NoError(t, os.Rename("board.kicad_sch", "rev$2.kicad_sch"))
		require.NoError(t, os.Rename("board.circuit.yaml", "rev$2.circuit.yaml"))

		command := refusedCommand(t, "rev$2.kicad_sch")

		assert.True(t, strings.HasSuffix(command, " sparky accept 'rev$2.kicad_sch'"), command)
	})
}

func TestANewPartNeedsItsBOMLine(t *testing.T) {
	drawing := netlist([]string{"U1", "R2=4.7k", "R11=330"}, netOf("U1.2", "R2.1", "R11.1"))

	t.Run("a line given", func(t *testing.T) {
		drawnBoard(t, drawing)
		atATerminal(t, "yes\n", nil)

		code, out, errOut := sparky("accept", "board.kicad_sch", "--line", "R11="+pullLineID)

		require.Equal(t, 0, code, out+errOut)
		assert.Contains(t, fileText(t, "board.circuit.yaml"), "R11: {line: "+pullLineID)
		_, checked, _ := sparky("check", "board.kicad_sch")
		assert.Contains(t, checked, "the drawing against the intended circuit:\nno differences\n")
	})
	t.Run("none given", func(t *testing.T) {
		drawnBoard(t, drawing)
		atATerminal(t, "yes\n", nil)

		code, out, _ := sparky("accept", "board.kicad_sch")

		assert.Equal(t, 1, code)
		assert.Contains(t, out, "R11 is new, and needs a line of the bill of materials\n")
		assert.Equal(t, goodCircuit, fileText(t, "board.circuit.yaml"))
	})
}

func TestTheSchematicIsNeverChanged(t *testing.T) {
	for _, row := range []struct {
		name, command, input string
		code                 int
	}{
		{"runs sparky's check on the board", "check", "", 1},
		{"asks sparky to accept the drawing's changes and approves", "accept", "yes\n", 0},
		{"asks sparky to accept the drawing's changes and doesn't", "accept", "no\n", 1},
	} {
		t.Run(row.name, func(t *testing.T) {
			drawnBoard(t, changedDrawing)
			atATerminal(t, row.input, nil)
			before := fileText(t, "board.kicad_sch")

			code, out, errOut := sparky(row.command, "board.kicad_sch")

			assert.Equal(t, row.code, code, out+errOut)
			assert.Equal(t, before, fileText(t, "board.kicad_sch"))
		})
	}
}

func TestAcceptLeavesAFileChangedWhileItAsks(t *testing.T) {
	drawnBoard(t, changedDrawing)
	edited := goodCircuit + "# edited\n"
	atATerminal(t, "yes\n", func() {
		require.NoError(t, os.WriteFile("board.circuit.yaml", []byte(edited), 0o644))
	})

	code, _, errOut := sparky("accept", "board.kicad_sch")

	assert.Equal(t, 1, code)
	assert.Contains(t, errOut, "changed after it was read")
	assert.Equal(t, edited, fileText(t, "board.circuit.yaml"))
}

func TestAcceptStopsAtFaultsAsCheckDoes(t *testing.T) {
	newWorkspace(t, boardRecords())
	dir := newBoard(t, "parts:\n  C3: \"\"\n")
	schematic := filepath.Join(dir, "board.kicad_sch")

	code, out, _ := sparky("accept", schematic)
	_, checked, _ := sparky("check", schematic)

	assert.Equal(t, 1, code)
	assert.Contains(t, out, "1 fault in the intended circuit")
	assert.Equal(t, checked, out)
}

func TestAcceptRefusesABadLineFlag(t *testing.T) {
	for name, args := range map[string][]string{
		"no line":  {"--line", "R11"},
		"no part":  {"--line", "=" + pullLineID},
		"repeated": {"--line", "R11=" + pullLineID, "--line", "R11=" + bufferLineID},
	} {
		t.Run(name, func(t *testing.T) {
			code, out, errOut := sparky(append([]string{"accept", "board.kicad_sch"}, args...)...)

			assert.Equal(t, 2, code)
			assert.Empty(t, out)
			assert.Contains(t, errOut, "-line")
		})
	}
}
