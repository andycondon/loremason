package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/version"
	"github.com/andycondon/loremason/internal/workspace"
)

// initCmd makes a folder a workspace for this version of mason. It ignores
// LOREMASON_WORKSPACE, which says where to work rather than where to create,
// but warns when it points at another workspace.
var initCmd = &cli.Command{
	Name:     "init",
	Summary:  "make a folder (by default this one) a workspace",
	Args:     []string{"folder"},
	Optional: true,
	Setup: func(fs *flag.FlagSet) cli.Action {
		nested := fs.Bool("nested", false, "create the workspace even inside or around another one")
		return func(env *cli.Env, args []string) error {
			dir, next := ".", "mason new initiative --title \"…\", then mason sync"
			if len(args) > 0 {
				dir = args[0]
				if dir == "" {
					return cli.Usagef("the folder can't be empty")
				}
				if clean := filepath.Clean(dir); clean != "." {
					next = "cd " + shellQuote(clean) + " && " + next
				}
			}
			w, err := workspace.Create(dir, version.Loremason, *nested)
			switch {
			case errors.Is(err, workspace.ErrExists), errors.Is(err, workspace.ErrNotFolder):
				return cli.Usagef("%v", err)
			case errors.Is(err, workspace.ErrNested), errors.Is(err, workspace.ErrContains):
				return cli.Usagef("%v; pass --nested to create it anyway", err)
			case err != nil:
				return err
			}
			fmt.Fprintf(env.Stdout, "created a workspace in %s\nnext: %s\n", w.Root, next)
			if set := os.Getenv(workspaceEnv); set != "" && !samePath(set, w.Root) {
				env.Warnf("%s is set to %s, so other commands will use that workspace, not this one", workspaceEnv, set)
			}
			return nil
		}
	},
}

var plainPath = regexp.MustCompile(`^[A-Za-z0-9._/~+-]+$`)

// shellQuote quotes s for a shell unless it holds only characters that are safe bare.
func shellQuote(s string) string {
	if plainPath.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// samePath reports whether a and b name the same folder, following symlinks where they can.
func samePath(a, b string) bool {
	return resolve(a) == resolve(b)
}

func resolve(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		p = r
	}
	return p
}
