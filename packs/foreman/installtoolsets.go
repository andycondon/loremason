package foreman

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"sort"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/packs/foreman/toolset"
)

// installToolsets is `install-toolsets`: it installs each toolset a product
// in the workspace lists, and fails naming every one it couldn't.
func installToolsets(m Mason) *cli.Command {
	return &cli.Command{
		Name:    "install-toolsets",
		Summary: "install each toolset a product in the workspace lists",
		Setup: func(*flag.FlagSet) cli.Action {
			return func(env *cli.Env, args []string) error {
				w, err := m.Open(env)
				if err != nil {
					return err
				}
				listed := false
				for _, uses := range w.Config.Toolsets {
					if len(uses) > 0 {
						listed = true
					}
				}
				if !listed {
					fmt.Fprintln(env.Stdout, "no product lists a toolset")
					return nil
				}
				cat, err := m.Toolsets()
				if err != nil {
					return fmt.Errorf("the shipped toolsets are broken: %w", err)
				}
				ids := make([]string, 0, len(w.Config.Toolsets))
				for id := range w.Config.Toolsets {
					ids = append(ids, id)
				}
				sort.Strings(ids)
				bad := false
				for _, id := range ids {
					_, err := toolset.ForProduct(id, w.Config.Toolsets[id], cat)
					var unknown *toolset.UnknownError
					if err != nil && !errors.As(err, &unknown) {
						fmt.Fprintln(env.Stderr, err)
						bad = true
					}
				}
				if bad {
					return cli.ErrFailed
				}
				r := toolset.InstallAll(context.Background(), w.Config.Toolsets, cat, m.Installer(env, w.Root))
				for _, n := range r.Installed {
					fmt.Fprintln(env.Stdout, "installed "+n)
				}
				if r.OK() {
					return nil
				}
				fmt.Fprintln(env.Stderr, "toolsets missing:")
				for _, mi := range r.Missing {
					fmt.Fprintln(env.Stderr, mi.String())
				}
				return cli.ErrFailed
			}
		},
	}
}
