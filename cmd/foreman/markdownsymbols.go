package main

import (
	"context"
	"flag"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/packs/foreman/ctags"
)

var markdownSymbolsCmd = &cli.Command{
	Name:    "markdown-symbols",
	Summary: "write the headings of the Markdown pages below the current folder to stdout, as a JSON symbol table",
	Setup:   func(*flag.FlagSet) cli.Action { return runMarkdownSymbols },
}

// runMarkdownSymbols writes the table of the pages below the current folder,
// whose names in it are relative to that folder.
func runMarkdownSymbols(env *cli.Env, _ []string) error {
	pages, err := docsPages(".")
	if err != nil {
		return err
	}
	places, err := ctags.Read(context.Background(), ".", pages)
	if err != nil {
		return err
	}
	return ctags.Table("markdown", pages, places).Write(env.Stdout)
}
