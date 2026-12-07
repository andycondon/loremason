package main

import (
	"os"

	"github.com/andycondon/loremason/internal/check"
	"github.com/andycondon/loremason/internal/vcs"
	"github.com/andycondon/loremason/internal/workspace"
)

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
			c := check.Checkout{Folder: p.Folder, Given: p.Given}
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
