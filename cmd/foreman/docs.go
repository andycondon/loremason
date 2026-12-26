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
	"time"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/vcs"
	"github.com/andycondon/loremason/packs/foreman/claims"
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
	Summary: "check a repo's docs as its .loremason.yaml says, save a page's claims, list the doubtful ones or record a recheck",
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
		"What is inside a Mermaid diagram doesn't count.\n" +
		"\n" +
		"`save <page>` reads a page's claims on standard input, as YAML or JSON,\n" +
		"copies the lines that prove them and writes them to the page's claims file.\n" +
		"It needs no .loremason.yaml and no workspace. The page and each proof's\n" +
		"file are paths from the repo's top level:\n" +
		"\n" +
		"  claims:\n" +
		"    - text: A save with no proof is refused.\n" +
		"      basis: enforced\n" +
		"      proofs:\n" +
		"        - file: prove.go\n" +
		"          lines: 40-42\n" +
		"    - text: Nothing is pushed.\n" +
		"      basis: told\n" +
		"      proofs:\n" +
		"        - file: agents/builder.md\n" +
		"          whole: true\n" +
		"\n" +
		"`text` is the sentence as the page writes it, Markdown included.\n" +
		"The basis says how strong the proof is: enforced when code makes the claim\n" +
		"so, told when an agent's instructions say it, and observed when somebody\n" +
		"saw it in a real run. A proof gives the lines that make the claim true, one\n" +
		"number or two, or `whole: true` for a claim that something doesn't happen.\n" +
		"The claims file goes beside the page, named after it with .claims.yaml in\n" +
		"place of .md. A save without --keep replaces all the page's claims.\n" +
		"\n" +
		"`save --keep <page>` changes some of them and leaves the others as they\n" +
		"are, with their saved proofs. `claims` then holds only those to put in: each\n" +
		"takes the place of the claim with its sentence, or is added. `drop` lists\n" +
		"the sentences whose claims to take out, and is done first. A corrected\n" +
		"sentence is given as a claim and its old text dropped:\n" +
		"\n" +
		"  claims:\n" +
		"    - text: A save with no proof is refused.\n" +
		"      basis: enforced\n" +
		"      proofs:\n" +
		"        - file: prove.go\n" +
		"          lines: 40-42\n" +
		"  drop:\n" +
		"    - A save with no proof fails.\n" +
		"\n" +
		"`due` lists the claims, of every claims file in the repo, that may no longer\n" +
		"hold, each with its page, its sentence and why. A claim is doubtful when its\n" +
		"sentence is no longer on the page, or any of its proofs has changed or gone:\n" +
		"its lines were edited, removed or moved to another file, the function or\n" +
		"heading around them has another name, or a file that is a whole proof\n" +
		"changed. Lines that only moved within their file, under the same name,\n" +
		"don't count. When the same lines stand in several places under one name, a\n" +
		"change to any of them lists the claim.\n" +
		"It needs no .loremason.yaml and no workspace, and exits 0\n" +
		"whether or not it lists a claim. Saving a claim again takes it off the list.\n" +
		"The claims file of a page that was removed or renamed has to be deleted by\n" +
		"hand.\n" +
		"\n" +
		"`rechecked <page> --listed <n> --changed <n> --tokens <n>` records that a\n" +
		"page's doubtful claims were rechecked: how many `due` had listed, how many\n" +
		"of those needed a change, and the tokens the recheck used. `--changed`\n" +
		"counts the listed claims whose sentence was wrong or misleading. It adds a\n" +
		"line of JSON, with today's date, to .loremason-rechecks.jsonl in the repo's\n" +
		"top level, which holds the rechecks of all its pages and is meant to be\n" +
		"committed with them. It needs no .loremason.yaml and no workspace.",
	Args:     []string{"action", "page"},
	Optional: true,
	Setup: func(fs *flag.FlagSet) cli.Action {
		keep := fs.Bool("keep", false, "with save, change only the claims given or dropped")
		listed := fs.Int("listed", 0, "with rechecked, how many claims due had listed")
		changed := fs.Int("changed", 0, "with rechecked, how many of the listed claims needed a change")
		tokens := fs.Int("tokens", 0, "with rechecked, the tokens the recheck used")
		// only names the one action that takes each flag.
		only := map[string]string{"keep": "save", "listed": "rechecked", "changed": "rechecked", "tokens": "rechecked"}
		return func(env *cli.Env, args []string) error {
			// given holds the flags on the command line: a count of 0 is one too.
			given := map[string]bool{}
			misplaced := ""
			fs.Visit(func(f *flag.Flag) {
				given[f.Name] = true
				if action, ok := only[f.Name]; ok && action != args[0] && misplaced == "" {
					misplaced = f.Name
				}
			})
			// The action is picked here and run below, so that an unknown one is
			// refused before any flag.
			var run func() error
			switch args[0] {
			case "check":
				run = func() error {
					if len(args) > 1 {
						return cli.Usagef("docs check takes no page")
					}
					return runDocsCheck(env)
				}
			case "save":
				run = func() error {
					if len(args) < 2 {
						return cli.Usagef("docs save needs the page whose claims it saves")
					}
					return runDocsSave(env, args[1], *keep)
				}
			case "due":
				run = func() error {
					if len(args) > 1 {
						return cli.Usagef("docs due takes no page")
					}
					return runDocsDue(env)
				}
			case "rechecked":
				run = func() error {
					if len(args) < 2 {
						return cli.Usagef("docs rechecked needs the page that was rechecked")
					}
					for _, name := range []string{"listed", "changed", "tokens"} {
						if !given[name] {
							return cli.Usagef("docs rechecked needs --%s", name)
						}
					}
					return runDocsRechecked(env, claims.Recheck{
						Date: time.Now().Format(time.DateOnly), Page: args[1],
						Listed: *listed, Changed: *changed, Tokens: *tokens,
					})
				}
			default:
				return cli.Usagef("%s isn't something docs does; give check, save, due or rechecked", args[0])
			}
			if misplaced != "" {
				return cli.Usagef("docs %s takes no --%s; only %s does", args[0], misplaced, only[misplaced])
			}
			return run()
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
