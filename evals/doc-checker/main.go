// Command doc-checker holds the doc checker's eval: cases with known answers,
// each a page to check against the code, that say whether a change to the
// checker helped. Somebody runs it when the checker's instructions or model
// change. It never runs in `make check`, CI or a build run, because it costs a
// lot of tokens. It is a development tool, run as `go run ./evals/doc-checker`.
//
// It stays outside cmd/, so that `make install` doesn't install it, and outside
// plugins/, so that loading a plugin never brings the answers along.
package main

import (
	"embed"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"text/tabwriter"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/version"
)

// The cases are embedded, so that the tool reads them from any folder.
//
//go:embed cases
var embedded embed.FS

var app = &cli.App{
	Name:     "doc-checker",
	Version:  version.Loremason,
	Summary:  "doc-checker holds the doc checker's eval, which scores the checker on cases with known answers.",
	Commands: []*cli.Command{listCmd, runCmd},
}

var listCmd = &cli.Command{
	Name:    "list",
	Summary: "list the eval's cases",
	Setup: func(*flag.FlagSet) cli.Action {
		return func(env *cli.Env, _ []string) error {
			files, err := fs.Sub(embedded, "cases")
			if err != nil {
				return err
			}
			cases, err := readCases(files)
			if err != nil {
				return err
			}
			w := tabwriter.NewWriter(env.Stdout, 0, 0, 2, ' ', 0)
			for _, c := range cases {
				fmt.Fprintf(w, "%s\t%s\n", c.Name, c.Title)
			}
			return w.Flush()
		}
	},
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run runs doc-checker with the given arguments (without the program name) and
// returns the exit code: 0 for success, 1 when a command fails, 2 for a
// mistake in the arguments.
func run(args []string, stdout, stderr io.Writer) int {
	return app.Run(args, stdout, stderr)
}
