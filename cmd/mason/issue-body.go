package main

import (
	"flag"
	"fmt"
	"strings"

	"github.com/andycondon/loremason/internal/check"
	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/pinning"
	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/tracker"
)

var issueBodyCmd = &cli.Command{
	Name:    "issue-body",
	Summary: "print a task's body, to file as an issue",
	Args:    []string{"task ID"},
	Setup: func(fs *flag.FlagSet) cli.Action {
		return func(env *cli.Env, args []string) error {
			w, err := open(env)
			if err != nil {
				return err
			}
			res, err := check.Run(w.Root, registry.Load(), w.Config.Allow)
			if err != nil {
				return err
			}
			n, err := res.Graph.Lookup(args[0])
			if err != nil {
				return err
			}
			if err := pinning.CheckHollow(n, res.Broken(), today()); err != nil {
				return err
			}
			for _, l := range tracker.Unportable(n.Body(), func(id string) bool { return res.Graph.Node(id) != nil }) {
				env.Warnf("%s: %s won't work in an issue", n.ID, l)
			}
			for _, name := range n.TemplateOnly() {
				if !strings.EqualFold(name, "Notes") {
					env.Warnf("%s: %s still holds only the template; it will be filed as is", n.ID, name)
				}
			}
			fmt.Fprint(env.Stdout, n.BodyWithoutEmptyOptional())
			return nil
		}
	},
}
