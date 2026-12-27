package main

import (
	"flag"
	"fmt"

	"github.com/andycondon/loremason/internal/check"
	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/diag"
	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/index"
	"github.com/andycondon/loremason/internal/observe"
	"github.com/andycondon/loremason/internal/words"
	"github.com/andycondon/loremason/internal/workspace"
)

var validateCmd = &cli.Command{
	Name:     "validate",
	Summary:  "check every record in the workspace, or only the one named",
	Args:     []string{"record"},
	Optional: true,
	Setup:    func(*flag.FlagSet) cli.Action { return validate },
}

// validate prints what the check found and fails when it found errors. With a
// record's ID or alias it reports only that record's file, and fails only if
// that file has errors. It also reads, from what the provider holds and asking
// no one, whether each tracked record is closed.
func validate(env *cli.Env, args []string) error {
	w, err := open(env)
	if err != nil {
		return err
	}
	return validateWorkspace(env, w, args)
}

// validateWorkspace is validate on a workspace already opened: opening it again
// would repeat open's warnings.
func validateWorkspace(env *cli.Env, w *workspace.Workspace, args []string) error {
	res, x, err := load(w)
	if err != nil {
		return err
	}
	defer x.Close()
	warnCache(env, x)
	p, err := newProvider(w)
	if err != nil {
		return err
	}
	ts, err := x.Tracked("")
	if err != nil {
		return err
	}
	res.Diagnostics = append(res.Diagnostics, check.RequiredLinks(res.Graph, trackedClosed(p, ts))...)
	res.Diagnostics.Sort()
	disk, closeDisk, err := openDisk(w)
	if err != nil {
		return err
	}
	defer closeDisk()
	if len(args) == 1 {
		return validateRecord(env, res, disk, args[0])
	}
	all := append(diag.List{}, res.Diagnostics...)
	all = append(all, check.HeldFilesOnDisk(disk, res.Graph)...)
	all.Sort()
	for _, d := range all {
		fmt.Fprintln(env.Stdout, d)
	}
	errs, warnings := all.Count()
	fmt.Fprintf(env.Stdout, "%s: %s, %s\n", words.Plural(res.Records, "record"), words.Plural(errs, "error"), words.Plural(warnings, "warning"))
	if errs > 0 {
		return cli.ErrFailed
	}
	return nil
}

// validateRecord prints the diagnostics at one record's file, held files
// included, and fails when it has errors.
func validateRecord(env *cli.Env, res *check.Result, disk check.Disk, name string) error {
	path, all, err := res.About(disk, name)
	if err != nil {
		return err
	}
	for _, d := range all {
		fmt.Fprintln(env.Stdout, d)
	}
	errs, warnings := all.Count()
	fmt.Fprintf(env.Stdout, "%s and the held files it touches: %s, %s\n", path, words.Plural(errs, "error"), words.Plural(warnings, "warning"))
	if errs > 0 {
		return cli.ErrFailed
	}
	return nil
}

// trackedClosed asks p.Held about ts' targets (Tracked.Target), which reads
// what is held and asks no one, and returns which it holds as closed
// (Shown.Closed), by ID.
func trackedClosed(p observe.Provider, ts []index.Tracked) check.Closed {
	closed := map[string]bool{}
	for id, s := range p.Held(targets(ts)).Shown {
		if s.Closed {
			closed[id] = true
		}
	}
	return func(n *graph.Node) bool { return closed[n.ID] }
}
