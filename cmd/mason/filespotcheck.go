package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/andycondon/loremason/internal/check"
	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/pinning"
	"github.com/andycondon/loremason/internal/spotcheck"
	"github.com/andycondon/loremason/internal/workspace"
)

var fileSpotCheckCmd = &cli.Command{
	Name:    "file-spot-check",
	Summary: "file what a spot check of a part's record found",
	Detail: "It writes one evidence record about the part, from the datasheet that was checked, holding the " +
		"report as written, and it puts how the check went in the part record. Run it after what the check " +
		"found has been fixed, since evidence is never edited: --fixed says what was fixed. A report whose " +
		"verdicts can't be counted is refused, and then nothing is written.",
	Args: []string{"report file"},
	Setup: func(fs *flag.FlagSet) cli.Action {
		part := fs.String("part", "", "the ID of the part record that was checked (required)")
		from := fs.String("from", "", "the ID of the datasheet's artifact that was checked, when the part has several")
		var fixed *string // nil when --fixed isn't given, unlike a blank note
		fs.Func("fixed", "what was fixed, added to the evidence", func(note string) error {
			fixed = &note
			return nil
		})
		return func(env *cli.Env, args []string) error {
			switch {
			case strings.TrimSpace(*part) == "":
				return cli.Usagef("file-spot-check needs --part, the ID of the part record that was checked")
			case fixed != nil && strings.TrimSpace(*fixed) == "":
				return cli.Usagef("--fixed says what was fixed, so it can't be blank; leave it out when nothing was")
			}
			note := ""
			if fixed != nil {
				note = *fixed
			}
			return fileSpotCheck(env, *part, *from, note, args[0])
		}
	},
}

// fileSpotCheck files the report at path as the spot check of the part record
// called name, against its datasheet from (empty when it has only one), with
// fixed saying what was fixed (empty when nothing was). It writes the evidence
// and the part record, both or neither, and syncs and validates nothing.
func fileSpotCheck(env *cli.Env, name, from, fixed, path string) error {
	unfiled := func(err error) error {
		return fmt.Errorf("%s: nothing was filed: %w", name, err)
	}
	w, err := open(env)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return unfiled(err)
	}
	spot, err := spotcheck.Read(string(data))
	if err != nil {
		return fmt.Errorf("%s: nothing was filed:\n%w", path, err)
	}
	unlock, err := w.Lock()
	if err != nil {
		return unfiled(err)
	}
	defer unlock()
	res, err := check.Run(w.Root, types(), w.Config.Allow)
	if err != nil {
		return unfiled(err)
	}
	n, sheet, err := checkedPart(res.Graph, name, from)
	if err != nil {
		return unfiled(err)
	}
	// The line names the evidence, which isn't written yet: this asks only
	// whether the record holds the pending line.
	if _, err := spot.Record(n, ""); err != nil {
		return unfiled(err)
	}

	title := "Spot check of " + n.Fields.Text("title")
	links := map[string][]string{"about": {n.ID}, "from": {sheet}}
	ev, madeActv, err := writeEvidence(env, w, title, links, spot.Evidence(fixed), time.Now().Truncate(time.Second))
	if err != nil {
		return unfiled(err)
	}
	evPath := w.File(ev.Path)
	plan, err := planSpotCheck(w, res, n, spot, ev.ID)
	if err == nil {
		plan.Warn(env.Warnf)
		err = pinning.Apply(w.Root, plan)
	}
	if err != nil {
		if cleanup := errors.Join(os.Remove(evPath), removeIf(madeActv)); cleanup != nil {
			return withCleanup(fmt.Errorf("%s: the spot check wasn't filed: %w", name, err), cleanup)
		}
		return unfiled(err)
	}

	fmt.Fprintln(env.Stdout, evPath)
	fmt.Fprintln(env.Stdout, filepath.Join(w.Root, filepath.FromSlash(n.File.Path)))
	for _, a := range plan.Actions {
		fmt.Fprintln(env.Stdout, a)
	}
	return nil
}

// checkedPart returns the part record called name and the ID of its datasheet
// that was checked: from, which must be one of the record's datasheets, or the
// only one it has when from is empty.
func checkedPart(g *graph.Graph, name, from string) (*graph.Node, string, error) {
	typ, err := types().Find("part")
	if err != nil {
		return nil, "", err
	}
	n, err := g.Lookup(name)
	if err != nil {
		return nil, "", err
	}
	if n.IsSubrecord() || n.Type().Name != typ.Name {
		return nil, "", fmt.Errorf("%s isn't a part record", n.ID)
	}
	var sheets []string
	for _, e := range n.Links("datasheets") {
		if e.Target != nil {
			sheets = append(sheets, e.Target.ID)
		}
	}
	switch {
	case len(sheets) == 0:
		return nil, "", fmt.Errorf("%s has no datasheet", n.ID)
	case from != "":
		sheet, err := g.Lookup(from)
		if err != nil {
			return nil, "", fmt.Errorf("--from: %w", err)
		}
		if !slices.Contains(sheets, sheet.ID) {
			return nil, "", fmt.Errorf("--from: %s isn't a datasheet of %s, which has %s", sheet.ID, n.ID, strings.Join(sheets, ", "))
		}
		return n, sheet.ID, nil
	case len(sheets) > 1:
		return nil, "", fmt.Errorf("%s has several datasheets; say which was checked with --from: %s", n.ID, strings.Join(sheets, ", "))
	}
	return n, sheets[0], nil
}

// planSpotCheck plans writing how the check went into the part record, naming
// the evidence. It isn't a breaking change. It writes nothing.
func planSpotCheck(w *workspace.Workspace, res *check.Result, n *graph.Node, spot *spotcheck.Report, evidence string) (*pinning.Plan, error) {
	body, err := spot.Record(n, evidence)
	if err != nil {
		return nil, err
	}
	return pinning.Rewrite(n, nil, body, false, res.Broken(), today(), commitOf(w.Root, n.File.Path))
}
