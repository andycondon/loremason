package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/packs/foreman/docscheck"
	"github.com/andycondon/loremason/packs/foreman/repoprofile"
	"github.com/andycondon/loremason/packs/foreman/toolset"
	"github.com/andycondon/loremason/packs/foreman/toolset/shell"
)

// docsShell runs a linter in dir with this process's environment, all it
// prints going to output; a test replaces it.
var docsShell docscheck.Shell = func(dir string, output io.Writer) toolset.Runner {
	return shell.Runner{Dir: dir, Stdout: output, Stderr: output}
}

var docsCmd = &cli.Command{
	Name:    "docs",
	Summary: "check a repo's docs as its .loremason.yaml says",
	Detail: "`check` runs each linter the profile's docs section lists, in the repo's top\n" +
		"level, and exits 1 when one that isn't marked warn_only finds something.",
	Args: []string{"action"},
	Setup: func(*flag.FlagSet) cli.Action {
		return func(env *cli.Env, args []string) error {
			if args[0] != "check" {
				return cli.Usagef("%s isn't something docs does; give check", args[0])
			}
			return runDocsCheck(env)
		}
	},
}

// runDocsCheck checks the docs of the repo that holds the current folder and
// prints what it found. An interrupt or SIGTERM stops the linter that is
// running, with the processes it started.
func runDocsCheck(env *cli.Env) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	top, profile, err := repoprofile.Find(".")
	if err != nil {
		return err
	}
	report, err := docscheck.Check(ctx, top, profile.Docs, docsShell)
	if err != nil {
		return err
	}
	for _, f := range report.Findings {
		kind := "failed"
		if f.Warning {
			kind = "warning"
		}
		fmt.Fprintf(env.Stdout, "%s: %s\n%s\n", f.From, kind, strings.TrimSuffix(f.Text, "\n"))
	}
	if report.Failed() {
		return cli.ErrFailed
	}
	return nil
}
