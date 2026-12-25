package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/vcs"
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

// docsPages lists the pages of the repo whose top level is top, whose diagrams
// are rendered and which the style rules are run on; a test replaces it.
var docsPages = func(top string) ([]string, error) {
	return vcs.Files(top, "*.md")
}

var docsCmd = &cli.Command{
	Name:    "docs",
	Summary: "check a repo's docs as its .loremason.yaml says",
	Detail: "`check` runs each linter the profile's docs section lists, in the repo's top\n" +
		"level, and exits 1 when one that isn't marked warn_only finds something.\n" +
		"It also exits 1 when a page's Mermaid diagram doesn't render, which mmdc\n" +
		"decides.\n" +
		"It also warns when a page breaks one of foreman's style rules, which Vale\n" +
		"checks.",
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
// prints what it found. An interrupt or SIGTERM stops the linter, the diagram
// check or the style check that is running, with the processes it started.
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
	diagrams, err := checkDiagrams(ctx, top)
	if err != nil {
		return err
	}
	report.Findings = append(report.Findings, diagrams...)
	style, err := checkStyle(ctx, top)
	if err != nil {
		return err
	}
	report.Findings = append(report.Findings, style...)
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

// checkDiagrams renders the Mermaid diagrams on the pages of the repo whose top
// level is top. When the pages can't be listed or one can't be read, it gives a
// finding that the diagrams weren't checked, and no error. When ctx has ended by
// then, it returns an error wrapping ctx.Err() instead.
func checkDiagrams(ctx context.Context, top string) ([]docscheck.Finding, error) {
	// notChecked turns a failure to read into a finding. An interrupt also
	// reaches the git being waited for, so an ended ctx stays an error.
	notChecked := func(why error) ([]docscheck.Finding, error) {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("the diagram check was cut short: %w", err)
		}
		return docscheck.DiagramsNotChecked(why), nil
	}
	names, err := docsPages(top)
	if err != nil {
		return notChecked(err)
	}
	pages := make([]docscheck.Page, 0, len(names))
	for _, name := range names {
		text, err := os.ReadFile(filepath.Join(top, filepath.FromSlash(name)))
		if err != nil {
			return notChecked(err)
		}
		pages = append(pages, docscheck.Page{Name: name, Text: string(text)})
	}
	return docscheck.Diagrams(ctx, top, pages, docsShell)
}

// checkStyle runs foreman's style rules on the pages of the repo whose top
// level is top, from a copy of the rules that is removed when it returns. When
// the pages can't be listed or the copy can't be made, it gives a warning that
// the rules weren't checked, and no error. When ctx has ended by then, it
// returns an error wrapping ctx.Err() instead.
func checkStyle(ctx context.Context, top string) ([]docscheck.Finding, error) {
	// notChecked turns a failure to start into a warning. An interrupt also
	// reaches the git being waited for, so an ended ctx stays an error.
	notChecked := func(why error) ([]docscheck.Finding, error) {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("the style check was cut short: %w", err)
		}
		return docscheck.StyleNotChecked(why), nil
	}
	pages, err := docsPages(top)
	if err != nil {
		return notChecked(err)
	}
	rules, err := os.MkdirTemp("", "foreman-style-*")
	if err != nil {
		return notChecked(err)
	}
	defer func() { _ = os.RemoveAll(rules) }()
	if err := os.CopyFS(rules, docscheck.StyleRules()); err != nil {
		return notChecked(err)
	}
	return docscheck.Style(ctx, top, pages, rules, docsShell)
}
