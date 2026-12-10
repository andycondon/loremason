// Command mason creates and checks the records of a loremason context graph,
// keeps the links between them pinned, and answers questions about them.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/andycondon/loremason/internal/check"
	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/index"
	"github.com/andycondon/loremason/internal/workspace"
)

// Version is the loremason version. Release builds may override it with
// -ldflags "-X main.Version=…".
var Version = "0.0.1"

var app = &cli.App{
	Name:    "mason",
	Version: Version,
	Summary: "mason creates and checks the records of a context graph, keeps the links\nbetween them pinned, and answers questions about them.",
	Footer: "The workspace is the nearest folder, here or above, with a .loremason folder.\n" +
		"Set " + workspaceEnv + " to use another.\n" +
		"\n" +
		"To name a session, " + howToNameSession + ".\n" +
		"`new` attaches each finding, evidence and task it writes to the session's activity, and\n" +
		"`recheck -m` and `rehash -m` attach the evidence they write. " + actorEnv + " says who ran it.\n" +
		"\n" +
		"`mason session <initiative>` names the session's initiative once. `new` then fills in\n" +
		"part_of from it when the type's part_of is only an initiative and --part-of is left\n" +
		"out, `new initiative` makes the new initiative the session's if it has none, and\n" +
		"`where` with no argument shows it. With no session, pass --part-of.",
	Commands: []*cli.Command{initCmd, validateCmd, newCmd, issueBodyCmd, hollowCmd, syncCmd, reviseCmd, statusCmd, recheckCmd, rehashCmd, findCmd, showCmd, gateCmd, dependentsCmd, staleCmd, reopenedCmd, whereCmd, marginCmd, sessionCmd},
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
	w, err := workspace.Find(".", os.Getenv(workspaceEnv))
	var unmarked *workspace.NotMarkedError
	if errors.As(err, &unmarked) {
		return nil, fmt.Errorf("%s is %w", workspaceEnv, err)
	} else if err != nil {
		return nil, err
	}
	if _, err := loadTypes(); err != nil {
		return nil, fmt.Errorf("the built-in schemas are broken: %w", err)
	}
	if _, err := issueSettings(w); err != nil {
		return nil, err
	}
	if err := w.CheckVersion(Version); err != nil {
		env.Warnf("%v", err)
	}
	return w, nil
}

func plural(n int, noun string) string {
	if n != 1 {
		noun += "s"
	}
	return fmt.Sprintf("%d %s", n, noun)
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
