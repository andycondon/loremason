package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/andycondon/loremason/internal/check"
	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/vcs"
	"github.com/andycondon/loremason/internal/words"
)

// filesOf lists the paths in a workspace that git knows of, symlinks among
// them, and gives what git warned of. Tests stand in a stub, so a fast test
// runs no program.
var filesOf = vcs.Listed

// pdfs is the git pathspec for a PDF, the ending in any case.
const pdfs = ":(icase)*.pdf"

var heldCmd = &cli.Command{
	Name:    "held",
	Summary: "say whether the workspace already holds a PDF",
	Args:    []string{"PDF"},
	Setup: func(*flag.FlagSet) cli.Action {
		return func(env *cli.Env, args []string) error {
			w, err := open(env)
			if err != nil {
				return err
			}
			sum, err := sumGiven(args[0])
			if err != nil {
				return err
			}
			res, err := check.Run(w.Root, types(), w.Config.Allow)
			if err != nil {
				return err
			}
			if errs, _ := res.Diagnostics.Count(); errs > 0 {
				env.Warnf("the graph has %s; run mason validate", words.Plural(errs, "error"))
			}
			if held := res.Graph.HeldWithSum(sum); len(held) > 0 {
				for _, h := range held {
					printHeld(env.Stdout, h)
				}
				return nil
			}
			printCopies(env, w.Root, res.Graph, sum)
			return nil
		}
	},
}

// sumGiven returns the checksum of the file at path, which may lie anywhere.
// Its error names path as given.
func sumGiven(path string) (string, error) {
	// Split, unlike Dir and Base, leaves the path as it is, so that it means
	// what it means to the system.
	dir, name := filepath.Split(path)
	if dir == "" {
		dir = "."
	}
	sum, err := check.FileSum(os.DirFS(dir), name)
	if pe := (*fs.PathError)(nil); errors.As(err, &pe) {
		err = pe.Err
	}
	if err != nil {
		return "", fmt.Errorf("can't read %s: %w", path, err)
	}
	return sum, nil
}

// printHeld says that h holds the file, and which parts use it.
func printHeld(w io.Writer, h graph.HeldFile) {
	fmt.Fprintf(w, "held: %s  %s\n", h.Node.ID, h.Node.Fields.Text("title"))
	fmt.Fprintf(w, "  file: %s\n", h.Path)
	used := false
	for _, n := range h.Node.LinkedFrom() {
		if n.Type().Name != "part" {
			continue
		}
		used = true
		fmt.Fprintf(w, "  part: %s  %s\n", n.ID, n.Fields.Text("title"))
	}
	if !used {
		fmt.Fprintln(w, "  no part record links to it")
	}
}

// printCopies answers for a file no record holds: the PDFs under root that are
// the same file, symlinks to it among them, or that there is none. It says
// "not held" only when it has looked at every PDF git knows of: git listed
// them without failing or warning, and each could be read.
func printCopies(env *cli.Env, root string, g *graph.Graph, sum string) {
	names, said, err := filesOf(root, pdfs)
	if err != nil {
		env.Warnf("couldn't look for copies in the workspace: %v", err)
	}
	if said != "" {
		env.Warnf("some copies in the workspace may have been missed; git said: %s", said)
	}
	copies, unread := check.SameFiles(os.DirFS(root), names, sum)
	for _, e := range unread {
		env.Warnf("couldn't look for a copy at %v", e)
	}
	if len(copies) == 0 {
		if err == nil && said == "" && len(unread) == 0 {
			fmt.Fprintln(env.Stdout, "not held")
		} else {
			fmt.Fprintln(env.Stdout, "no record holds it")
		}
		return
	}
	fmt.Fprintln(env.Stdout, "no record holds it")
	files := g.HeldFiles()
	for _, name := range copies {
		var named []string
		for _, h := range files {
			if h.Product != "" || h.Rel != name {
				continue
			}
			how := "a different checksum"
			switch {
			case h.SHA256 == "": // empty, or no such field
				how = "no checksum"
			case !h.SumWellFormed():
				how = "a malformed checksum"
			}
			named = append(named, fmt.Sprintf("%s names this file but records %s", h.Node.ID, how))
		}
		line := "  copy: " + name
		if len(named) > 0 {
			line += "  (" + strings.Join(named, "; ") + ")"
		}
		fmt.Fprintln(env.Stdout, line)
	}
}
