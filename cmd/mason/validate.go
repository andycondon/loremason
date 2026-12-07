package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/andycondon/loremason/internal/check"
	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/diag"
	"github.com/andycondon/loremason/internal/page"
	"github.com/andycondon/loremason/internal/vcs"
	"github.com/andycondon/loremason/internal/workspace"
)

var validateCmd = &cli.Command{
	Name:    "validate",
	Summary: "check every record in the workspace",
	Setup:   func(*flag.FlagSet) cli.Action { return validate },
}

// validate prints what the check found, and what is wrong with the generated
// pages, and fails when it found errors.
func validate(env *cli.Env, _ []string) error {
	w, err := open(env)
	if err != nil {
		return err
	}
	res, x, err := load(w.Root, w.Config.Allow)
	if err != nil {
		return err
	}
	defer x.Close()
	warnCache(env, x)
	_, pageProblems, err := page.Plan(w.Root, x)
	if err != nil {
		return err
	}
	disk, closeDisk, err := openDisk(w)
	if err != nil {
		return err
	}
	defer closeDisk()
	all := append(diag.List{}, res.Diagnostics...)
	all = append(all, pageProblems...)
	all = append(all, check.HeldFilesOnDisk(disk, res.Graph)...)
	all.Sort()
	for _, d := range all {
		fmt.Fprintln(env.Stdout, d)
	}
	errs, warnings := all.Count()
	fmt.Fprintf(env.Stdout, "%s: %s, %s\n", plural(res.Records, "record"), plural(errs, "error"), plural(warnings, "warning"))
	if errs > 0 {
		return cli.ErrFailed
	}
	return nil
}

// openDisk opens the workspace and each configured product's checkout through
// os.Root, so a held file can't lead out of the folder it is rooted in. A
// product folder is resolved from the workspace's main checkout, so a linked
// worktree finds the same checkouts. A checkout that can't be opened is kept
// with its error; only the workspace's own failure is returned. The returned
// func closes every root.
func openDisk(w *workspace.Workspace) (check.Disk, func(), error) {
	root, err := os.OpenRoot(w.Root)
	if err != nil {
		return check.Disk{}, nil, err
	}
	roots := []*os.Root{root}
	closeAll := func() {
		for _, r := range roots {
			r.Close()
		}
	}
	d := check.Disk{Workspace: root.FS()}
	if len(w.Config.Products) > 0 {
		base, ok := vcs.MainCheckout(w.Root)
		if !ok {
			base = w.Root
		}
		d.Products = map[string]check.Checkout{}
		for id, p := range w.Products(base) {
			c := check.Checkout{ID: id, Folder: p.Folder, Given: p.Given}
			if r, err := os.OpenRoot(p.Folder); err != nil {
				c.Err = err
			} else {
				roots = append(roots, r)
				c.FS = r.FS()
			}
			d.Products[id] = c
		}
	}
	return d, closeAll, nil
}
