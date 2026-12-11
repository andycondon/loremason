// Command sparky checks the electrical design records of a loremason
// workspace: the chains of parts that carry power from a supply to its loads.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/version"
	"github.com/andycondon/loremason/internal/workspace"
)

// program is the name open gives the version check; the app has the same.
const program = "sparky"

// workspaceEnv points at a workspace explicitly. It is the one variable
// sparky reads.
const workspaceEnv = "LOREMASON_WORKSPACE"

var app = &cli.App{
	Name:    program,
	Version: version.Loremason,
	Summary: "sparky checks the electrical design records of a context graph: the chains\nof parts that carry power from a supply to its loads.",
	Footer: "The workspace is the nearest folder, here or above, with a .loremason folder.\n" +
		"Set " + workspaceEnv + " to use another.",
	Commands: []*cli.Command{marginCmd},
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run runs sparky with the given arguments (without the program name) and
// returns the exit code: 0 for success, 1 when a check fails, 2 for a mistake
// in the arguments.
func run(args []string, stdout, stderr io.Writer) int {
	return app.Run(args, stdout, stderr)
}

// open finds the workspace, and warns when it uses another version of
// loremason.
func open(env *cli.Env) (*workspace.Workspace, error) {
	w, err := workspace.FindFrom(".", workspaceEnv, os.Getenv(workspaceEnv))
	if err != nil {
		return nil, err
	}
	if _, err := loadTypes(); err != nil {
		return nil, fmt.Errorf("the built-in schemas are broken: %w", err)
	}
	if err := w.CheckVersion(program, version.Loremason); err != nil {
		env.Warnf("%v", err)
	}
	return w, nil
}
