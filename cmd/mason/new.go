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

	"github.com/andycondon/loremason/internal/check"
	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/diag"
	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/index"
	"github.com/andycondon/loremason/internal/pinning"
	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/words"
	"github.com/andycondon/loremason/internal/workspace"
)

// refs is a repeatable flag: each use adds one reference, in the order given.
type refs []string

func (r *refs) String() string     { return strings.Join(*r, ",") }
func (r *refs) Set(v string) error { *r = append(*r, v); return nil }

// slugNote says, for an edge that can point at an initiative, that the
// initiative may be named by its slug.
func slugNote(reg *registry.Registry, e registry.Edge) string {
	if ini, err := reg.Find("initiative"); err == nil && e.Allows(&ini.Kind) {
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
	Ready: func() error {
		if _, err := loadTypes(); err != nil {
			return fmt.Errorf("the built-in schemas are broken: %w", err)
		}
		return nil
	},
	SetupFor: func(fs *flag.FlagSet, first string) cli.Action {
		reg := types()
		title := fs.String("title", "", "the record's `title`")
		initiative := fs.String("initiative", "", "the `initiative` of the session's activity, for "+words.OrList(reg.SessionAttached()))
		reopen := false
		// A flag for each edge of the type, so a link is made as the record
		// is. An unknown type has none: the action reports it.
		links := map[string]*refs{}
		typ, typErr := reg.Find(first)
		if typ != nil {
			for _, name := range slices.Sorted(maps.Keys(typ.Edges)) {
				r := &refs{}
				links[name] = r
				again := "; repeatable"
				switch most := typ.MaxLinks(name); {
				case most == 1:
					again = "; once" // its field holds one link
				case most > 1:
					again = fmt.Sprintf("; up to %d times", most)
				}
				usage := fmt.Sprintf("a `record` to link along %s, one of %s%s%s", name, strings.Join(typ.Edges[name].To, ", "), again, slugNote(reg, typ.Edges[name]))
				if name == typ.TrackedBy {
					usage = "" // refused below, so not offered: only `mason hollow` links a tracked record to its issue
				}
				fs.Var(r, edgeFlag(name), usage)
			}
			if typ.StatusFrom != nil && typ.StatusFrom.Reopens != nil {
				fs.BoolVar(&reopen, "reopen", false, fmt.Sprintf("add to an accepted %s, putting it back to %s", words.OrList(typ.StatusHolders()), typ.StatusFrom.Reopens.To))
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
			if r := links[typ.TrackedBy]; typ.TrackedBy != "" && r != nil && len(*r) > 0 {
				flagName := edgeFlag(typ.TrackedBy)
				return cli.Usagef("--%s can't be used with a %s: a %s's content moves to the issue when it is promoted; write the %s, then run `mason hollow <%s> --%s <artifact>`", flagName, typ.Name, typ.Name, typ.Name, typ.Name, flagName)
			}
			partOfFromInitiative(typ, links, *initiative)
			given, err := resolveLinks(env, w.Root, w.Config.Allow, typ, links)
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
			filled, err := defaultPartOf(w, typ, given)
			if err != nil {
				return err
			}
			if !reopen {
				if err := checkHolderLocked(w, typ, given); err != nil {
					return err
				}
			}
			actv, madeActv, err := attachSession(env, w, typ, *initiative, len(given["generated_by"]) > 0, "pass --initiative, or run mason session <slug>, to attach it", now)
			if err != nil {
				return err
			}
			if actv != "" && len(given["generated_by"]) > 0 {
				err := cli.Usagef("--generated-by can't be used here: the session's activity generates a %s", typ.Name)
				return withCleanup(err, removeIf(madeActv))
			}
			if filled != "" {
				fmt.Fprintf(env.Stderr, "note: part_of is %s, the session's initiative\n", filled)
			}
			created, err := graph.Create(w.Root, typ, clean, now, graph.CreateOptions{GeneratedBy: actv, Links: given})
			if errors.Is(err, graph.ErrTitle) {
				err = cli.Usagef("%v", err)
			}
			if err != nil {
				return withCleanup(err, removeIf(madeActv))
			}
			if typ.Name == "initiative" {
				if err := bindNewInitiative(env, w, created, now); err != nil {
					return withCleanup(err, removeIf(filepath.Join(w.Root, filepath.FromSlash(created.Path))))
				}
			}
			if err := reopenHolder(env, w, typ, created); err != nil {
				fmt.Fprintln(env.Stdout, filepath.Join(w.Root, filepath.FromSlash(created.Path)))
				return err
			}
			if sp := types().Spec; sp != nil && typ.Name == sp.Work {
				warnUnaccepted(env, w, given["part_of"])
			}
			fmt.Fprintln(env.Stdout, filepath.Join(w.Root, filepath.FromSlash(created.Path)))
			return nil
		}
	},
}

// checkHolderLocked refuses a new record that would take its status from a
// locked one (a requirement under an accepted PRD), before anything is
// written. A holder whose file can't be read isn't known to be locked:
// reopenHolder reports it. The caller holds the lock.
func checkHolderLocked(w *workspace.Workspace, typ *registry.Type, given map[string][]string) error {
	if typ.StatusFrom == nil || typ.StatusFrom.Reopens == nil {
		return nil
	}
	g, _, err := graph.Load(w.Root, types(), w.Config.Allow)
	if err != nil {
		return err
	}
	for _, id := range given[typ.StatusFrom.Edge] {
		if h := g.Node(id); h != nil && typ.StatusFrom.Holds(h.Type().Name) {
			if err := pinning.CheckLocked(h); err != nil {
				return err
			}
		}
	}
	return nil
}

// reopenHolder puts back the status of the record the new record takes its
// status from, when its type says a change does (a requirement added under
// an accepted PRD puts the PRD back to proposed), and notes each change on
// stderr. It runs after the record is written; when it fails, the record
// stays, and the error says how to set the status by hand. The caller holds
// the lock.
func reopenHolder(env *cli.Env, w *workspace.Workspace, typ *registry.Type, created graph.Created) error {
	if typ.StatusFrom == nil || typ.StatusFrom.Reopens == nil {
		return nil
	}
	key, actor, err := sessionAndActor()
	if err != nil {
		return err
	}
	res, err := check.Run(w.Root, types(), w.Config.Allow)
	if err != nil {
		return err
	}
	n := res.Graph.Node(created.ID)
	if n == nil {
		return fmt.Errorf("%s was written but can't be read back; run mason validate", created.ID)
	}
	plan, err := pinning.Reopen(n, res.Broken(), graph.SetByNew, pinning.Trail{Session: key, Actor: actor})
	if err == nil {
		err = pinning.Apply(w.Root, plan)
	}
	if err != nil {
		to := typ.StatusFrom.Reopens.To
		if h := n.HeldStatus(); h.Inherited() {
			return fmt.Errorf("%s was written, but %s's status wasn't put back to %s: %v; run `mason status %s %s`", created.ID, h.Holder.ID, to, err, to, h.Holder.ID)
		}
		return fmt.Errorf("%s was written, but the status it takes wasn't put back to %s: %v", created.ID, to, err)
	}
	for _, a := range plan.Actions {
		fmt.Fprintf(env.Stderr, "note: %s\n", a)
	}
	return nil
}

// warnUnaccepted warns once for each initiative in inis that has no accepted
// requirement in force, as `mason where` reads them. It only warns: when the
// index can't be read, it says the requirements couldn't be checked.
func warnUnaccepted(env *cli.Env, w *workspace.Workspace, inis []string) {
	p, err := newProvider(w)
	var x *index.Index
	if err == nil {
		x, err = index.Open(w.Root, types(), w.Config.Allow, p)
	}
	if err != nil {
		env.Warnf("couldn't check whether the requirements are accepted: %v", err)
		return
	}
	defer x.Close()
	for _, ini := range inis {
		sp, err := x.Spec(ini)
		if err != nil {
			env.Warnf("couldn't check whether the requirements are accepted: %v", err)
			return
		}
		if sp == nil || sp.AnyAccepted() {
			continue
		}
		name := ini
		if slugs, err := x.SlugsOf([]string{ini}); err == nil && len(slugs) > 0 {
			name = slugs[0]
		}
		env.Warnf("%s's requirements aren't accepted yet; `mason where %s` shows what is missing", name, name)
	}
}

// partOfFilling says what a record with no --part-of gets.
type partOfFilling int

const (
	partOfNotUsed    partOfFilling = iota // part_of can't point at an initiative, or is the activity's
	partOfSession                         // part_of can only point at an initiative: filed under the session's
	partOfNeedsGiven                      // part_of can point at an initiative or something else: it needs the flag
)

// fillingFor classifies typ. A requirement's part_of can also be a PRD, so
// it needs the flag; a step's is a plan, so this doesn't concern it. The
// session's own activity isn't filed this way.
func fillingFor(typ *registry.Type) partOfFilling {
	e, ok := typ.Edges["part_of"]
	ini, err := types().Find("initiative")
	if !ok || err != nil || typ.Name == "activity" || !e.Allows(&ini.Kind) {
		return partOfNotUsed
	}
	if slices.Equal(e.To, []string{"initiative"}) {
		return partOfSession
	}
	return partOfNeedsGiven
}

// partOfFromInitiative lets --initiative stand in for a --part-of that was left
// out: it names the initiative of the session's activity, which is the one a
// record of a session-attached type belongs to too.
func partOfFromInitiative(typ *registry.Type, links map[string]*refs, initiative string) {
	if initiative == "" || !typ.SessionAttached || fillingFor(typ) != partOfSession {
		return
	}
	if r := links["part_of"]; len(*r) == 0 {
		*r = refs{initiative}
	}
}

// defaultPartOf fills in given["part_of"] with the session's initiative when
// the type takes it and no --part-of was given. It returns the slug it filled,
// or "" when it filled none, so the caller can note it once the record is sure
// to be written. It is a usage error when there is none to fill in, or the
// type needs the flag. The caller holds the lock.
func defaultPartOf(w *workspace.Workspace, typ *registry.Type, given map[string][]string) (filled string, err error) {
	filling := fillingFor(typ)
	if filling == partOfNotUsed || len(given["part_of"]) > 0 {
		return "", nil
	}
	if filling == partOfNeedsGiven {
		return "", cli.Usagef("new %s needs --part-of: its part_of can point at more than an initiative", typ.Name)
	}
	sess, ini, ok, err := sessionDefault(w)
	if err != nil {
		return "", err
	}
	if !ok {
		why := ""
		if sess != nil {
			why = "the session has none; "
		}
		return "", cli.Usagef("no initiative for this %s: %s%s", typ.Name, why, initiativeHint(sess, "pass --part-of <slug>"))
	}
	given["part_of"] = []string{ini.ID}
	return ini.Slug, nil
}

// bindNewInitiative makes the initiative just created the session's, when the
// session is named and its activity has no initiative yet, and notes it on
// stderr. A session whose activity has an initiative keeps it, and the note
// says which. The caller holds the lock.
func bindNewInitiative(env *cli.Env, w *workspace.Workspace, created graph.Created, now time.Time) error {
	sess, err := sessionFromEnv()
	if err != nil {
		return err
	}
	if sess == nil {
		return nil
	}
	cur, ok, err := sess.DefaultInitiative(w.Root, types())
	if err != nil {
		return err
	}
	if ok {
		fmt.Fprintf(env.Stderr, "note: the session keeps %s as its initiative\n", cur.Slug)
		return nil
	}
	p, err := newProvider(w)
	if err != nil {
		return err
	}
	if _, err := sess.Bind(w.Root, types(), w.Config.Allow, created.ID, now, p); err != nil {
		return err
	}
	bound, _, err := sess.DefaultInitiative(w.Root, types())
	if err != nil {
		return err
	}
	fmt.Fprintf(env.Stderr, "note: %s is now the session's initiative\n", bound.Slug)
	return nil
}

// resolveLinks checks the references the edge flags were given and returns
// their IDs by edge. Each must name a record of a type its edge allows, and an
// edge takes no more than its MaxLinks. It loads the graph only when a flag
// was used, and warns when the graph has errors, since a link into a broken
// graph may not mean what it says; it doesn't refuse, so one bad record
// elsewhere doesn't stop new work.
func resolveLinks(env *cli.Env, root string, allowed graph.Allowed, typ *registry.Type, links map[string]*refs) (map[string][]string, error) {
	var g *graph.Graph
	out := map[string][]string{}
	for _, name := range slices.Sorted(maps.Keys(links)) {
		given := *links[name]
		if len(given) == 0 {
			continue
		}
		flagName := "--" + edgeFlag(name)
		if most := typ.MaxLinks(name); most > 0 && len(given) > most {
			if most == 1 {
				return nil, cli.Usagef("%s takes one record, not %d", flagName, len(given))
			}
			return nil, cli.Usagef("%s takes at most %d records, not %d", flagName, most, len(given))
		}
		if g == nil {
			var ds diag.List
			var err error
			if g, ds, err = graph.Load(root, types(), allowed); err != nil {
				return nil, err
			}
			if errs, _ := ds.Count(); errs > 0 {
				env.Warnf("the graph has %s; run mason validate", words.Plural(errs, "error"))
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
