package main

import (
	"context"
	"flag"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/packs/foreman/gosymbols"
	"github.com/andycondon/loremason/packs/foreman/gosymbols/goload"
)

var goSymbolsCmd = &cli.Command{
	Name:     "go-symbols",
	Summary:  "write the symbol table of the Go packages the patterns match to stdout, as JSON",
	Args:     []string{"pattern"},
	Variadic: true,
	Setup:    func(*flag.FlagSet) cli.Action { return runGoSymbols },
}

// runGoSymbols loads the packages the patterns match, in the current folder,
// and writes their symbol table.
func runGoSymbols(env *cli.Env, patterns []string) error {
	pkgs, err := goload.Load(context.Background(), ".", patterns)
	if err != nil {
		return err
	}
	return gosymbols.Build(pkgs).Write(env.Stdout)
}
