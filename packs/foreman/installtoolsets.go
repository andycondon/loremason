package foreman

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"maps"
	"slices"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/packs/foreman/toolset"
)

// installToolsets is `install-toolsets`: it installs each toolset a product
// in the workspace lists, and fails naming every one it couldn't. It refuses
// a config the build would refuse (an override of a tool the toolset lacks,
// a fixer named like a tool or a step) before it installs anything, naming
// every fault and every unknown toolset.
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
				var products []toolset.Product
				var faults, unknowns []error
				for _, id := range slices.Sorted(maps.Keys(w.Config.Toolsets)) {
					p, errs := toolset.Resolve(id, w.Config.Toolsets[id], cat)
					products = append(products, p)
					for _, err := range errs {
						var unknown *toolset.UnknownError
						if errors.As(err, &unknown) {
							unknowns = append(unknowns, err)
						} else {
							faults = append(faults, err)
						}
					}
				}
				if len(faults) > 0 {
					for _, err := range append(faults, unknowns...) {
						fmt.Fprintln(env.Stderr, err)
					}
					return cli.ErrFailed
				}
				r := toolset.InstallAll(context.Background(), products, cat, m.Installer(env, w.Root))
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
