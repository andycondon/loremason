// Command mason creates and checks the records of a loremason context graph,
// keeps the links between them pinned, and answers questions about them.
package main

import (
	"fmt"
	"io"
	"os"
	"slices"

	"github.com/andycondon/loremason/internal/check"
	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/index"
	"github.com/andycondon/loremason/internal/version"
	"github.com/andycondon/loremason/internal/workspace"
)

// program is the name open gives the version check; the app has the same.
const program = "mason"

var app = &cli.App{
	Name:    program,
	Version: version.Loremason,
	Summary: "mason creates and checks the records of a context graph, keeps the links\nbetween them pinned, and answers questions about them.",
	Footer: "The workspace is the nearest folder, here or above, with a .loremason folder.\n" +
		"Set " + workspaceEnv + " to use another.\n" +
		"\n" +
		"To name a session, " + howToNameSession + ".\n" +
		"`new` attaches the record it writes to the session's activity when its type takes\n" +
		"--initiative (see `new <type> --help`), and `recheck -m`, `rehash -m` and\n" +
		"`file-spot-check` attach the evidence they write. " + actorEnv + " says who ran it.\n" +
		"\n" +
		"`mason session <initiative>` names the session's initiative once. `new` then fills in\n" +
		"part_of from it when the type's part_of is only an initiative and --part-of is left\n" +
		"out, `new initiative` makes the new initiative the session's if it has none, and\n" +
		"`where` with no argument shows it. With no session, pass --part-of.",
	Commands: slices.Concat([]*cli.Command{initCmd, validateCmd, newCmd, writePartCmd, fileSpotCheckCmd}, foremanCmds,
		[]*cli.Command{syncCmd, pagesCmd, reviseCmd, statusCmd, progressCmd, recheckCmd, rehashCmd, findCmd, heldCmd, pdfTextCmd, showCmd, gateCmd, dependentsCmd, staleCmd, reopenedCmd, whereCmd, sessionCmd, symbolsCmd}),
	Moved: map[string]string{"margin": "sparky margin"},
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run runs mason with the given arguments (without the program name) and
// returns the exit code: 0 for success, 1 when records have errors or a
// command fails, 2 for a mistake in the arguments.
func run(args []string, stdout, stderr io.Writer) int {
	return app.Run(args, stdout, stderr)
}

// open finds the workspace, and warns when it uses another version of
// loremason. It fails when the environment's issue fetch setting (see
// issueSettings) is not on or off, so every command rejects it alike.
func open(env *cli.Env) (*workspace.Workspace, error) {
	w, err := workspace.FindFrom(".", workspaceEnv, os.Getenv(workspaceEnv))
	if err != nil {
		return nil, err
	}
	if _, err := loadTypes(); err != nil {
		return nil, fmt.Errorf("the built-in schemas are broken: %w", err)
	}
	if _, err := issueSettings(w); err != nil {
		return nil, err
	}
	if err := w.CheckVersion(program, version.Loremason); err != nil {
		env.Warnf("%v", err)
	}
	return w, nil
}

// load checks the workspace and opens the index over the result, for a
// command that needs both the check result and the index, so the graph is
// loaded once. The signature is taken before the load, so a file edited while
// the command runs makes the next open rebuild. The caller closes the index.
func load(w *workspace.Workspace) (*check.Result, *index.Index, error) {
	root, allowed := w.Root, w.Config.Allow
	p, err := newProvider(w)
	if err != nil {
		return nil, nil, err
	}
	sig, err := index.Signature(root, allowed)
	if err != nil {
		return nil, nil, err
	}
	res, err := check.Run(root, types(), allowed)
	if err != nil {
		return nil, nil, err
	}
	x, err := index.FromCheck(root, types(), res, sig, p)
	if err != nil {
		return nil, nil, err
	}
	return res, x, nil
}
