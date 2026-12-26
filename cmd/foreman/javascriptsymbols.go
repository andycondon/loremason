package main

import (
	"context"
	"flag"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/vcs"
	"github.com/andycondon/loremason/packs/foreman/ctags"
)

var javascriptSymbolsCmd = &cli.Command{
	Name:    "javascript-symbols",
	Summary: "write the top-level names of the JavaScript files below the current folder to stdout, as a JSON symbol table",
	Setup:   func(*flag.FlagSet) cli.Action { return runJavaScriptSymbols },
}

// runJavaScriptSymbols writes the table of the JavaScript files below the
// current folder, whose names in it are relative to that folder.
func runJavaScriptSymbols(env *cli.Env, _ []string) error {
	names, err := vcs.Files(".", "*.js", "*.mjs")
	if err != nil {
		return err
	}
	places, err := ctags.Read(context.Background(), ".", names)
	if err != nil {
		return err
	}
	return ctags.Table("javascript", names, places).Write(env.Stdout)
}
