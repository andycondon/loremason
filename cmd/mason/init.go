package main

import (
	"errors"
	"flag"
	"fmt"
	"path/filepath"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/workspace"
)

var initCmd = &cli.Command{
	Name:     "init",
	Summary:  "make a folder (by default this one) a workspace",
	Args:     []string{"folder"},
	Optional: true,
	Setup: func(fs *flag.FlagSet) cli.Action {
		nested := fs.Bool("nested", false, "create the workspace even inside another one")
		return func(env *cli.Env, args []string) error {
			dir, next := ".", "mason new initiative --title \"…\""
			if len(args) > 0 {
				dir = args[0]
				if filepath.Clean(dir) != "." {
					next = "cd " + dir + " && " + next
				}
			}
			w, err := workspace.Create(dir, Version, *nested)
			switch {
			case errors.Is(err, workspace.ErrExists):
				return cli.Usagef("%v", err)
			case errors.Is(err, workspace.ErrNested):
				return cli.Usagef("%v; pass --nested to create it anyway", err)
			case err != nil:
				return err
			}
			fmt.Fprintf(env.Stdout, "created a workspace in %s\nnext: %s\n", w.Root, next)
			return nil
		}
	},
}
