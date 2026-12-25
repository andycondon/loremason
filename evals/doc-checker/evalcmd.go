package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/andycondon/loremason/internal/cli"
)

// Paths from the top of the checkout.
const (
	pluginPath  = "plugins/foreman"
	checkerPath = pluginPath + "/agents/doc-checker.md"
	resultsPath = "evals/doc-checker/results"
)

// findCheckout gives the top of the checkout that holds the current folder; a
// test replaces it.
var findCheckout = func(ctx context.Context) (string, error) {
	out, err := gitRunner{dir: ".", env: gitEnv()}.run(ctx, "rev-parse", "--show-toplevel")
	return strings.TrimSpace(string(out)), err
}

// prepareFolder makes the folder of one run; a test replaces it.
var prepareFolder = prepare

// agents gives the checker, which loads the plugin in the folder plugin, and
// the judge; a test replaces it.
var agents = func(plugin string) (checker, judge) {
	c := claude{plugin: plugin, start: execClaude}
	return c, c
}

var runCmd = &cli.Command{
	Name:    "run",
	Summary: "run the cases and score the checker on them",
	Detail: "It asks a model through the `claude` CLI, which costs a lot of tokens. Run it\n" +
		"in a checkout of loremason, whose plugins/foreman holds the checker.\n" +
		"Every result so far is kept in " + resultsPath + "/, and it exits 1\n" +
		"when a run failed.",
	Setup: func(flags *flag.FlagSet) cli.Action {
		runs := flags.Int("runs", 3, "how many times each case is run")
		name := flags.String("case", "", "run only the case of this name")
		return func(env *cli.Env, _ []string) error {
			return runEval(env, *runs, *name)
		}
	},
}

// runEval runs each case, or the one named only, times times and prints the
// scores. An interrupt or SIGTERM stops it.
func runEval(env *cli.Env, times int, only string) (err error) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if times < 1 {
		return cli.Usagef("--runs is %d: it must be at least 1", times)
	}
	cases, err := casesToRun(only)
	if err != nil {
		return err
	}
	top, err := findCheckout(ctx)
	if err != nil {
		return err
	}
	// Without the agent, claude might answer as a plain session.
	if _, err := os.Stat(filepath.Join(top, checkerPath)); err != nil {
		return fmt.Errorf("the checkout %s has no checker to score: %w", top, err)
	}

	// The checker gets a copy of the plugin, so that no path leads it to the eval.
	temp, err := os.MkdirTemp("", "plugin-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(temp)) }()
	plugin := filepath.Join(temp, "foreman")
	if err := os.CopyFS(plugin, os.DirFS(filepath.Join(top, pluginPath))); err != nil {
		return fmt.Errorf("copy the plugin: %w", err)
	}

	file := filepath.Join(top, resultsPath, time.Now().UTC().Format("20060102T150405Z")+".json")
	var results []result
	at := map[string]int{}
	e := eval{
		Prepare: func(ctx context.Context, c evalCase) (string, error) {
			at[c.Name]++
			env.Notef("%s: run %d of %d", c.Name, at[c.Name], times)
			return prepareFolder(ctx, top, c)
		},
		Done: func(r result) error {
			results = append(results, r)
			return writeResults(file, results)
		},
	}
	e.Checker, e.Judge = agents(plugin)
	_, err = e.run(ctx, cases, times)
	if len(results) > 0 {
		printScores(env.Stdout, results)
		fmt.Fprintf(env.Stdout, "results: %s\n", file)
	}
	if err != nil {
		return err
	}
	if slices.ContainsFunc(results, func(r result) bool { return r.Failed != "" }) {
		return cli.ErrFailed
	}
	return nil
}

// casesToRun gives every case, or only the one of that name.
func casesToRun(only string) ([]evalCase, error) {
	files, err := fs.Sub(embedded, "cases")
	if err != nil {
		return nil, err
	}
	cases, err := readCases(files)
	if err != nil || only == "" {
		return cases, err
	}
	i := slices.IndexFunc(cases, func(c evalCase) bool { return c.Name == only })
	if i < 0 {
		return nil, cli.Usagef("there is no case %q: `doc-checker list` shows them", only)
	}
	return cases[i : i+1], nil
}

// writeResults writes results to file. It writes beside it first and renames,
// so that an interruption leaves the results written before.
func writeResults(file string, results []result) error {
	data, err := json.MarshalIndent(results, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	next := file + ".new"
	if err := os.WriteFile(next, append(data, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(next, file)
}

// printScores prints each case with how each of its runs did. The results of
// one case follow one another.
func printScores(w io.Writer, results []result) {
	name := ""
	for _, r := range results {
		if r.Case != name {
			name = r.Case
			fmt.Fprintln(w, name)
		}
		if r.Failed != "" {
			fmt.Fprintf(w, "  run %d: failed: %s\n", r.Run, strings.Join(strings.Fields(r.Failed), " "))
			continue
		}
		fmt.Fprintf(w, "  run %d: %d of %d found, %d untrue, %d tokens\n", r.Run, r.Score.Found, r.Score.Of, r.Score.Untrue, r.Score.Tokens)
	}
}
