package main

import (
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"strings"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/symbols"
	"github.com/andycondon/loremason/internal/words"
)

var symbolsCmd = &cli.Command{
	Name:     "symbols",
	Summary:  "check that a symbol table is well formed, or diff two",
	Args:     []string{"check or diff", "table"},
	Variadic: true,
	Setup:    func(*flag.FlagSet) cli.Action { return runSymbols },
	Detail: "A symbol table is exactly one JSON object, written as UTF-8 text with characters as themselves: " +
		"no `\\/` escape, no `\\u` escape of a character outside the Basic Multilingual Plane, " +
		"and no raw control character such as U+007F (write it as `\\u007f`). " +
		"It has three fields: `format` (always `" + symbols.Format + "`), `language`, and `symbols`, a list. " +
		"Each symbol has `name` (unique in the table, qualified by the producer), `kind`, `signature`, " +
		"`source_hash` (any non-empty text) and `callers` (a list of names, possibly empty).\n\n" +
		"For example:\n\n" +
		"  {\n" +
		"    \"format\": \"" + symbols.Format + "\",\n" +
		"    \"language\": \"go\",\n" +
		"    \"symbols\": [\n" +
		"      {\"name\": \"example.com/p.Run\", \"kind\": \"func\", \"signature\": \"func Run() error\",\n" +
		"       \"source_hash\": \"3f9a\", \"callers\": [\"example.com/p.Main\"]}\n" +
		"    ]\n" +
		"  }\n\n" +
		"`check <table>` says whether the table is well formed. " +
		"`diff <old> <new>` lists the symbols added, removed and changed (signature or source hash). " +
		"A signature that spans lines is printed in quotes, as one line. " +
		"It exits 0 whether or not the tables differ, and 1 when a table isn't well formed or can't be read.",
}

// runSymbols checks one symbol table or diffs two. It opens no workspace.
func runSymbols(env *cli.Env, args []string) error {
	switch args[0] {
	case "check":
		if len(args) != 2 {
			return cli.Usagef("check takes one table")
		}
		return checkSymbols(env, args[1])
	case "diff":
		if len(args) != 3 {
			return cli.Usagef("diff takes two tables")
		}
		return diffSymbols(env, args[1], args[2])
	}
	return cli.Usagef("unknown action `%s`: use check or diff", args[0])
}

// readTable reads a table file, naming the file in the error.
func readTable(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		var pe *fs.PathError
		if errors.As(err, &pe) {
			err = pe.Err
		}
		return nil, fmt.Errorf("can't read %s: %w", path, err)
	}
	return data, nil
}

func checkSymbols(env *cli.Env, path string) error {
	data, err := readTable(path)
	if err != nil {
		return err
	}
	t, ds := symbols.Parse(path, data)
	for _, d := range ds {
		fmt.Fprintln(env.Stdout, d)
	}
	if errs, _ := ds.Count(); errs > 0 {
		fmt.Fprintf(env.Stdout, "%s: not well formed, %s\n", path, words.Plural(errs, "error"))
		return cli.ErrFailed
	}
	fmt.Fprintf(env.Stdout, "%s: a well formed symbol table (%s, %s)\n", path, t.Language, words.Plural(len(t.Symbols), "symbol"))
	return nil
}

func diffSymbols(env *cli.Env, oldPath, newPath string) error {
	oldData, err := readTable(oldPath)
	if err != nil {
		return err
	}
	newData, err := readTable(newPath)
	if err != nil {
		return err
	}
	d, ds, failed := symbols.DiffFiles(oldPath, oldData, newPath, newData)
	if len(ds) > 0 {
		for _, x := range ds {
			fmt.Fprintln(env.Stdout, x)
		}
		for _, p := range failed {
			fmt.Fprintf(env.Stdout, "can't diff: %s isn't well formed\n", p)
		}
		return cli.ErrFailed
	}
	if d.Empty() {
		fmt.Fprintln(env.Stdout, "no differences")
		return nil
	}
	w := env.Stdout
	for _, s := range d.Added {
		fmt.Fprintf(w, "added    %s  %s\n", s.Name, oneLine(s.Signature))
	}
	for _, s := range d.Removed {
		fmt.Fprintf(w, "removed  %s\n", s.Name)
	}
	for _, c := range d.Changed {
		what := "signature"
		switch {
		case c.SignatureChanged() && c.SourceChanged():
			what = "signature and source"
		case c.SourceChanged():
			what = "source"
		}
		fmt.Fprintf(w, "changed  %s  %s\n", c.New.Name, what)
		if c.SignatureChanged() {
			fmt.Fprintf(w, "  - %s\n", oneLine(c.Old.Signature))
			fmt.Fprintf(w, "  + %s\n", oneLine(c.New.Signature))
		}
	}
	return nil
}

// oneLine quotes a signature that spans lines, so each entry stays on one line.
func oneLine(sig string) string {
	if strings.Contains(sig, "\n") {
		return strconv.Quote(sig)
	}
	return sig
}
