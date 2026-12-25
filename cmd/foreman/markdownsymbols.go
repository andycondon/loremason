package main

import (
	"flag"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/packs/foreman/mdsymbols"
)

var markdownSymbolsCmd = &cli.Command{
	Name:    "markdown-symbols",
	Summary: "write the symbol table of the Markdown pages below the current folder to stdout, as JSON",
	Setup:   func(*flag.FlagSet) cli.Action { return runMarkdownSymbols },
}

// runMarkdownSymbols reads every page below the current folder and writes their
// symbol table. It doesn't look for the repo's top level, so the table's names
// are relative to the current folder.
func runMarkdownSymbols(env *cli.Env, _ []string) error {
	pages, err := readPages(".")
	if err != nil {
		return err
	}
	return mdsymbols.Build(pages).Write(env.Stdout)
}
