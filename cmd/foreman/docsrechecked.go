package main

import (
	"fmt"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/packs/foreman/claims"
	"github.com/andycondon/loremason/packs/foreman/repoprofile"
)

// runDocsRechecked records r in the repo that holds the current folder, and
// prints what it recorded.
func runDocsRechecked(env *cli.Env, r claims.Recheck) error {
	top, err := repoprofile.TopLevel(".")
	if err != nil {
		return err
	}
	file, err := claims.AddRecheck(top, r)
	if err != nil {
		return err
	}
	fmt.Fprintf(env.Stdout, "%s: %s: %d listed, %d changed, %d tokens\n", file, r.Page, r.Listed, r.Changed, r.Tokens)
	return nil
}
