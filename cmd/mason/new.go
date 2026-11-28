package main

import (
	"errors"
	"flag"
	"fmt"
	"path/filepath"
	"time"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/registry"
)

var newCmd = &cli.Command{
	Name:    "new",
	Summary: "create a record and print its path",
	Args:    []string{"record type"},
	Setup: func(fs *flag.FlagSet) cli.Action {
		title := fs.String("title", "", "the record's `title`")
		return func(env *cli.Env, args []string) error {
			typ, err := registry.Load().Find(args[0])
			if err != nil {
				return cli.Usagef("%v", err)
			}
			if *title == "" {
				return cli.Usagef("new needs --title")
			}
			w, err := open(env)
			if err != nil {
				return err
			}
			now := time.Now()
			// Check the title first, so a bad one leaves no activity behind.
			clean, err := graph.CleanTitle(*title)
			if err != nil {
				return cli.Usagef("%v", err)
			}
			// Hold the lock from before the session is attached until the record
			// is written, so a recheck -m can't remove the activity in between.
			unlock, err := w.Lock()
			if err != nil {
				return err
			}
			defer unlock()
			actv, _, err := attachSession(env, w, typ, now)
			if err != nil {
				return err
			}
			opts := graph.CreateOptions{GeneratedBy: actv}
			created, err := graph.Create(w.Root, typ, clean, now, opts)
			if errors.Is(err, graph.ErrTitle) {
				return cli.Usagef("%v", err)
			}
			if err != nil {
				return err
			}
			fmt.Fprintln(env.Stdout, filepath.Join(w.Root, filepath.FromSlash(created.Path)))
			return nil
		}
	},
}
