package main

import (
	"errors"
	"flag"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/diag"
	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/registry"
)

// refs is a repeatable flag: each use adds one reference, in the order given.
type refs []string

func (r *refs) String() string     { return strings.Join(*r, ",") }
func (r *refs) Set(v string) error { *r = append(*r, v); return nil }

// slugNote says, for an edge that can point at an initiative, that the
// initiative may be named by its slug.
func slugNote(e registry.Edge) string {
	if ini, err := registry.Load().Find("initiative"); err == nil && e.Allows(&ini.Kind) {
		return "; an initiative may be named by its slug"
	}
	return ""
}

// edgeFlag is the flag for an edge: its name with underscores as dashes.
func edgeFlag(edge string) string { return strings.ReplaceAll(edge, "_", "-") }

var newCmd = &cli.Command{
	Name:    "new",
	Summary: "create a record and print its path",
	Args:    []string{"record type"},
	SetupFor: func(fs *flag.FlagSet, first string) cli.Action {
		title := fs.String("title", "", "the record's `title`")
		initiative := fs.String("initiative", "", "the `initiative` of the session's activity, for a finding or evidence")
		// A flag for each edge of the type, so a link is made as the record
		// is. An unknown type has none: the action reports it.
		links := map[string]*refs{}
		typ, typErr := registry.Load().Find(first)
		if typ != nil {
			for _, name := range slices.Sorted(maps.Keys(typ.Edges)) {
				r := &refs{}
				links[name] = r
				fs.Var(r, edgeFlag(name), fmt.Sprintf("a `record` to link along %s, one of %s; repeatable%s", name, strings.Join(typ.Edges[name].To, ", "), slugNote(typ.Edges[name])))
			}
		}
		return func(env *cli.Env, args []string) error {
			if typ == nil {
				return cli.Usagef("%v", typErr)
			}
			if args[0] != first {
				return cli.Usagef("put the record type before its flags: `new %s ...`, not `new ... %s`", args[0], args[0])
			}
			if *title == "" {
				return cli.Usagef("new needs --title")
			}
			w, err := open(env)
			if err != nil {
				return err
			}
			now := time.Now()
			// Check the title and the links first, so a mistake leaves no
			// activity behind.
			clean, err := graph.CleanTitle(*title)
			if err != nil {
				return cli.Usagef("%v", err)
			}
			given, err := resolveLinks(env, w.Root, typ, links)
			if err != nil {
				return err
			}
			// Hold the lock from before the session is attached until the record
			// is written, so a recheck -m can't remove the activity in between.
			unlock, err := w.Lock()
			if err != nil {
				return err
			}
			defer unlock()
			actv, madeActv, err := attachSession(env, w, typ, *initiative, len(given["generated_by"]) > 0, "pass --initiative to attach it", now)
			if err != nil {
				return err
			}
			if actv != "" && len(given["generated_by"]) > 0 {
				err := cli.Usagef("--generated-by can't be used here: the session's activity generates a %s", typ.Name)
				return withCleanup(err, removeIf(madeActv))
			}
			created, err := graph.Create(w.Root, typ, clean, now, graph.CreateOptions{GeneratedBy: actv, Links: given})
			if errors.Is(err, graph.ErrTitle) {
				err = cli.Usagef("%v", err)
			}
			if err != nil {
				return withCleanup(err, removeIf(madeActv))
			}
			fmt.Fprintln(env.Stdout, filepath.Join(w.Root, filepath.FromSlash(created.Path)))
			return nil
		}
	},
}

// resolveLinks checks the references the edge flags were given and returns
// their IDs by edge. Each must name a record of a type its edge allows, and a
// single-link edge takes one. It loads the graph only when a flag was used,
// and warns when the graph has errors, since a link into a broken graph may
// not mean what it says; it doesn't refuse, so one bad record elsewhere
// doesn't stop new work.
func resolveLinks(env *cli.Env, root string, typ *registry.Type, links map[string]*refs) (map[string][]string, error) {
	var g *graph.Graph
	out := map[string][]string{}
	for _, name := range slices.Sorted(maps.Keys(links)) {
		given := *links[name]
		if len(given) == 0 {
			continue
		}
		flagName := "--" + edgeFlag(name)
		if typ.SingleLink(name) && len(given) > 1 {
			return nil, cli.Usagef("%s takes one record, not %d", flagName, len(given))
		}
		if g == nil {
			var ds diag.List
			var err error
			if g, ds, err = graph.Load(root, registry.Load()); err != nil {
				return nil, err
			}
			if errs, _ := ds.Count(); errs > 0 {
				env.Warnf("the graph has %s; run mason validate", plural(errs, "error"))
			}
		}
		for _, text := range given {
			n, err := g.LinkTarget(name, typ.Edges[name], text)
			if err != nil {
				return nil, cli.Usagef("%s: %v", flagName, err)
			}
			out[name] = append(out[name], n.ID)
		}
	}
	return out, nil
}
