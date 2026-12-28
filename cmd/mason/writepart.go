package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/andycondon/loremason/internal/check"
	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/extraction"
	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/pinning"
	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/reread"
	"github.com/andycondon/loremason/internal/workspace"
)

var writePartCmd = newWritePartCmd(nil)

// syncTries is how often write-part runs sync while records keep changing
// under it.
const syncTries = 3

// newWritePartCmd makes the write-part command. between is handed to each sync
// it runs, as for newSyncCmd: the registered command passes nil.
func newWritePartCmd(between func()) *cli.Command {
	return &cli.Command{
		Name:    "write-part",
		Summary: "write or update the record of a part from an extraction file",
		Detail: "Without --record, it writes the record of a part that has none yet. With --record, it updates " +
			"that filed part's record: it keeps the wording of rows that are certainly the same, lists what it " +
			"can't match and what the record no longer says. The title keeps its words, its ratings take the new " +
			"values, and a rating it can't be sure of is listed. It names each record that cites wording whose " +
			"numbers it changed, and changes none of them. A file that isn't right, or whose decimal marker " +
			"isn't the one on the datasheet's artifact, is refused: no record is written or changed. " +
			"`mason write-part --format` says what is right.",
		Args:     []string{"extraction file"},
		Optional: true,
		Setup: func(fs *flag.FlagSet) cli.Action {
			format := fs.Bool("format", false, "print the extraction file's format, with an example, and do nothing else")
			var filed *string // nil when --record isn't given, unlike an empty ID
			fs.Func("record", "the ID of a filed part whose record to update from the file", func(id string) error {
				filed = &id
				return nil
			})
			return func(env *cli.Env, args []string) error {
				switch {
				case *format && filed != nil:
					return cli.Usagef("write-part takes --record or --format, not both")
				case *format && len(args) > 0:
					return cli.Usagef("write-part takes an extraction file or --format, not both")
				case *format:
					fmt.Fprint(env.Stdout, extraction.Format())
					return nil
				case len(args) == 0:
					return cli.Usagef("write-part needs an extraction file, or --format")
				case filed != nil:
					return updatePart(env, *filed, args[0], between)
				}
				return writePart(env, args[0], between)
			}
		},
	}
}

// writePart writes a new part's record from the extraction file at path, syncs
// and validates the record alone. That verdict is its error: cli.ErrFailed
// when the record has errors.
func writePart(env *cli.Env, path string, between func()) error {
	w, err := open(env)
	if err != nil {
		return err
	}
	typ, err := types().Find("part")
	if err != nil {
		return err
	}
	read, err := readExtraction(w, typ, path, false)
	if err != nil {
		return err
	}
	id, err := createAndSync(env, w, typ, read.title, read.opts, between)
	if err != nil {
		return err
	}
	return validateWritten(env, w, id)
}

// updatePart updates the filed part record called name from the extraction
// file at path, syncs and validates that record alone. Its error is as for
// writePart. A refusal leaves every file as it was.
func updatePart(env *cli.Env, name, path string, between func()) error {
	w, err := open(env)
	if err != nil {
		return err
	}
	typ, err := types().Find("part")
	if err != nil {
		return err
	}
	read, err := readExtraction(w, typ, path, true)
	if err != nil {
		return err
	}
	id, err := rewriteAndSync(env, w, typ, name, read, between)
	if err != nil {
		return err
	}
	return validateWritten(env, w, id)
}

// extracted is an extraction file that was read and checked: the file, the
// datasheet's artifact, and the title and options of a new record of it.
type extracted struct {
	file  *extraction.File
	sheet *graph.Node
	title string
	opts  graph.CreateOptions
}

// readExtraction reads and checks the extraction file at path. It writes
// nothing. It refuses a file that isn't right or whose decimal marker isn't the
// artifact's. Its errors name the file, and those about what is in it say that
// no record was written or, when filed says the file is for a filed record,
// that the record wasn't changed. Once the file parses, one refusal gives its
// faults, an artifact it may not link to and a marker that differs from the
// artifact's, each on its own line.
func readExtraction(w *workspace.Workspace, typ *registry.Type, path string, filed bool) (extracted, error) {
	var none extracted
	outcome := "no record was written"
	if filed {
		outcome = "the record wasn't changed"
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if filed {
			return none, fmt.Errorf("%s: %w", outcome, err)
		}
		return none, err // it names the file
	}
	refused := func(err error) (extracted, error) {
		return none, fmt.Errorf("%s: %s:\n%w", path, outcome, err)
	}
	f, err := extraction.Parse(data)
	if err != nil {
		return refused(err)
	}
	faults := f.Check(typ)
	g, _, err := graph.Load(w.Root, types(), w.Config.Allow)
	if err != nil {
		return none, err
	}
	var sheet *graph.Node
	// Check has reported an artifact that isn't named.
	if id := f.Datasheet.Artifact; strings.TrimSpace(id) != "" {
		sheet, err = g.LinkTarget("datasheets", typ.Edges["datasheets"], id)
		if err != nil {
			faults = errors.Join(faults, fmt.Errorf("datasheet.artifact: %w", err))
		} else {
			faults = errors.Join(faults, f.CheckMarker(sheet))
		}
	}
	if faults != nil {
		return refused(faults)
	}
	title, err := graph.CleanTitle(f.Title())
	if err != nil {
		return refused(err)
	}
	opts, err := f.Options(typ, sheet.ID, today())
	if err != nil {
		return refused(err)
	}
	return extracted{file: f, sheet: sheet, title: title, opts: opts}, nil
}

// createAndSync writes the record, prints its path and syncs, all under the
// workspace lock, and returns the record's ID.
func createAndSync(env *cli.Env, w *workspace.Workspace, typ *registry.Type, title string, opts graph.CreateOptions, between func()) (string, error) {
	unlock, err := w.Lock()
	if err != nil {
		return "", err
	}
	defer unlock()
	created, err := graph.Create(w.Root, typ, title, time.Now(), opts)
	if err != nil {
		return "", err
	}
	fmt.Fprintln(env.Stdout, filepath.Join(w.Root, filepath.FromSlash(created.Path)))
	if err := syncWritten(env, w, created.ID, between); err != nil {
		return "", err
	}
	return created.ID, nil
}

// rewriteAndSync updates the filed record from the file, prints its path, what
// changed and what a person has to look at, and syncs, all under the workspace
// lock. It returns the record's ID.
func rewriteAndSync(env *cli.Env, w *workspace.Workspace, typ *registry.Type, name string, read extracted, between func()) (string, error) {
	unchanged := func(err error) (string, error) {
		return "", fmt.Errorf("%s: the record wasn't changed: %w", name, err)
	}
	unlock, err := w.Lock()
	if err != nil {
		return unchanged(err)
	}
	defer unlock()
	n, again, plan, err := planUpdate(w, typ, name, read)
	if err != nil {
		return unchanged(err)
	}
	plan.Warn(env.Warnf)
	// A record that changed since it was loaded is refused, not retried: the
	// report would be about wording that is gone.
	if err := pinning.Apply(w.Root, plan); err != nil {
		return unchanged(err)
	}
	fmt.Fprintln(env.Stdout, filepath.Join(w.Root, filepath.FromSlash(n.File.Path)))
	if plan.Empty() {
		fmt.Fprintln(env.Stdout, "the record already holds this")
	}
	for _, a := range plan.Actions {
		fmt.Fprintln(env.Stdout, a)
	}
	fmt.Fprint(env.Stdout, again.Report())
	if err := syncWritten(env, w, n.ID, between); err != nil {
		return "", err
	}
	return n.ID, nil
}

// planUpdate loads the records and returns the filed part record, what the file
// makes of it and the plan that writes that. It writes nothing.
func planUpdate(w *workspace.Workspace, typ *registry.Type, name string, read extracted) (*graph.Node, *reread.Result, *pinning.Plan, error) {
	res, err := check.Run(w.Root, types(), w.Config.Allow)
	if err != nil {
		return nil, nil, nil, err
	}
	n, err := res.Graph.Lookup(name)
	if err != nil {
		return nil, nil, nil, err
	}
	if n.IsSubrecord() || n.Type().Name != typ.Name {
		return nil, nil, nil, fmt.Errorf("%s isn't a part record", n.ID)
	}
	again, err := reread.New(read.file, typ, n, read.sheet.ID, today())
	if err != nil {
		return nil, nil, nil, err
	}
	plan, err := pinning.Rewrite(n, again.Values, again.Body, again.Breaking, res.Broken(), today(), commitOf(w.Root, n.File.Path))
	if err != nil {
		return nil, nil, nil, err
	}
	return n, again, plan, nil
}

// syncWritten syncs after the record was written. Others may edit records
// meanwhile, so a sync that found a file changed runs again; records that
// still change leave a warning, not an error.
func syncWritten(env *cli.Env, w *workspace.Workspace, id string, between func()) error {
	var err error
	var changed *pinning.ChangedError
	for range syncTries {
		_, err = syncWorkspace(env, w, syncOpts{Between: between, ActionsOnly: true})
		if !errors.As(err, &changed) {
			break
		}
	}
	switch {
	case errors.As(err, &changed):
		env.Warnf("records kept changing, so nothing is synced; run `mason sync`")
	case err != nil:
		return fmt.Errorf("%s was written, but syncing failed: %w", id, err)
	}
	return nil
}

// validateWritten validates the written record alone. That verdict is its
// error: cli.ErrFailed when the record has errors. The workspace lock is
// released by then: validating writes nothing.
func validateWritten(env *cli.Env, w *workspace.Workspace, id string) error {
	err := validateWorkspace(env, w, []string{id})
	if err != nil && !errors.Is(err, cli.ErrFailed) {
		return fmt.Errorf("%s was written, but validating it failed: %w", id, err)
	}
	return err
}
