// Command foreman holds the go toolset's symbol producer, the filter in front
// of its code lookup server, the markdown and javascript toolsets' symbol
// producers, the check of a repo's docs, the saving of a page's claims and the
// list of the doubtful ones; foreman's other commands run in mason.
package main

import (
	"io"
	"os"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/version"
)

var app = &cli.App{
	Name:     "foreman",
	Version:  version.Loremason,
	Summary:  "foreman holds the go toolset's symbol producer and code lookup filter and the markdown and javascript toolsets' symbol producers, and checks a repo's docs, saves their claims and lists the doubtful ones.",
	Commands: []*cli.Command{goSymbolsCmd, markdownSymbolsCmd, javascriptSymbolsCmd, lookupCmd, docsCmd},
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run runs foreman with the given arguments (without the program name) and
// returns the exit code: 0 for success, 1 when a command fails, 2 for a
// mistake in the arguments.
func run(args []string, stdout, stderr io.Writer) int {
	return app.Run(args, stdout, stderr)
}
