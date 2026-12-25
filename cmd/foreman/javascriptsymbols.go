package main

import (
	"context"
	"flag"
	"os"
	"path/filepath"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/vcs"
	"github.com/andycondon/loremason/packs/foreman/jssymbols"
	"github.com/andycondon/loremason/packs/foreman/jssymbols/tsread"
)

// javascriptFiles lists the JavaScript files below the folder top, their names
// relative to it, leaving out what git ignores. A test replaces it.
var javascriptFiles = func(top string) ([]string, error) {
	return vcs.Files(top, "*.js", "*.mjs")
}

var javascriptSymbolsCmd = &cli.Command{
	Name:    "javascript-symbols",
	Summary: "write the symbol table of the JavaScript files below the current folder to stdout, as JSON",
	Setup:   func(*flag.FlagSet) cli.Action { return runJavaScriptSymbols },
}

// runJavaScriptSymbols reads every JavaScript file below the current folder and
// writes their symbol table, its names relative to the current folder.
func runJavaScriptSymbols(env *cli.Env, _ []string) error {
	names, err := javascriptFiles(".")
	if err != nil {
		return err
	}
	sources := make([]jssymbols.Source, 0, len(names))
	for _, name := range names {
		text, err := os.ReadFile(filepath.FromSlash(name))
		if err != nil {
			return err
		}
		sources = append(sources, jssymbols.Source{Name: name, Text: string(text)})
	}
	files, err := tsread.Read(context.Background(), sources)
	if err != nil {
		return err
	}
	return jssymbols.Build(files).Write(env.Stdout)
}
