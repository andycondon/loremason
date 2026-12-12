package foreman

import (
	"flag"
	"fmt"

	"github.com/andycondon/loremason/internal/check"
	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/pinning"
	"github.com/andycondon/loremason/packs/foreman/tracker"
)

// issueBody is `issue-body <task ID>`: it prints a task's body, to file as an
// issue, after warning of what won't carry over.
func issueBody(m Mason) *cli.Command {
	return &cli.Command{
		Name:    "issue-body",
		Summary: "print a task's body, to file as an issue",
		Args:    []string{"task ID"},
		Setup: func(fs *flag.FlagSet) cli.Action {
			return func(env *cli.Env, args []string) error {
				w, err := m.Open(env)
				if err != nil {
					return err
				}
				res, err := check.Run(w.Root, m.Types(), w.Config.Allow)
				if err != nil {
					return err
				}
				n, err := res.Graph.Lookup(args[0])
				if err != nil {
					return err
				}
				if err := pinning.CheckHollow(n, res.Broken(), m.Today()); err != nil {
					return err
				}
				for _, l := range tracker.Unportable(n.Body(), func(id string) bool { return res.Graph.Node(id) != nil }) {
					env.Warnf("%s: %s won't work in an issue", n.ID, l)
				}
				for _, name := range n.UnwrittenSections() {
					env.Warnf("%s: %s still holds only the template; it will be filed as is", n.ID, name)
				}
				fmt.Fprint(env.Stdout, n.BodyWithoutEmptyOptional())
				return nil
			}
		},
	}
}
