package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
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

// docsPages lists the pages below the folder top, their names relative to it. A
// test replaces it.
var docsPages = func(top string) ([]string, error) {
	return vcs.Files(top, "*.md")
}

// docsFiles lists every file of the repo whose top level is top, which the
// paths its pages name are compared with; a test replaces it.
var docsFiles = func(top string) ([]string, error) {
	return vcs.Files(top, "*")
}

var docsCmd = &cli.Command{
	Name:    "docs",
	Summary: "check a repo's docs as its .loremason.yaml says",
	Detail: "`check` runs each linter the profile's docs section lists, in the repo's top\n" +
		"level, and exits 1 when one that isn't marked warn_only finds something.\n" +
		"Links, diagrams and style are for such linters to check.\n" +
		"It also fails on a file path a page names that doesn't exist, and on a\n" +
		"command or flag that a program's `--help` doesn't show, for the programs\n" +
		"the profile lists. The profile can list text to pass over.\n" +
		"It also warns about a runbook, as the profile lists them, that nobody has\n" +
		"recorded following.\n" +
		"It also warns about a page over its word limit: the max_words of its area in\n" +
		"the profile's docs.areas or, when that sets none, its kind's: 600 for a guide,\n" +
		"1000 for a readme or internals, 1500 for reference. Any other page has 2500.\n" +
		"What is inside a Mermaid diagram doesn't count.",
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
// prints what it found. An interrupt or SIGTERM stops the linter or the program
// asked for its help that is running, with the processes it started.
func runDocsCheck(env *cli.Env) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	top, profile, err := repoprofile.Find(".")
	if err != nil {
		return err
	}
	docs := profile.Docs
	pages, err := readPages(top)
	if err != nil {
		return err
	}
	files, err := docsFiles(top)
	if err != nil {
		return err
	}
	report, err := docscheck.Check(ctx, top, docs, docsShell)
	if err != nil {
		return err
	}
	commands, err := docscheck.Commands(ctx, top, pages, docs.Programs, docs.PassOver, docsShell)
	if err != nil {
		return err
	}
	report.Findings = slices.Concat(report.Findings, docscheck.Paths(pages, files, docs.PassOver), commands,
		docscheck.Runbooks(pages, docs), docscheck.Length(pages, docs))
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

// readPages lists and reads the pages below the folder top.
func readPages(top string) ([]docscheck.Page, error) {
	names, err := docsPages(top)
	if err != nil {
		return nil, err
	}
	pages := make([]docscheck.Page, 0, len(names))
	for _, name := range names {
		text, err := os.ReadFile(filepath.Join(top, filepath.FromSlash(name)))
		if err != nil {
			return nil, err
		}
		pages = append(pages, docscheck.Page{Name: name, Text: string(text)})
	}
	return pages, nil
}
