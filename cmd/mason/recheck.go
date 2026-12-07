package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/andycondon/loremason/internal/check"
	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/issuecache"
	"github.com/andycondon/loremason/internal/issues"
	"github.com/andycondon/loremason/internal/pinning"
	"github.com/andycondon/loremason/internal/record"
	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/textdiff"
	"github.com/andycondon/loremason/internal/workspace"
)

var recheckCmd = &cli.Command{
	Name:    "recheck",
	Summary: "show what changed in a link's target, or with -m record that it still holds, moving every link that needs a re-check; a closed or fallen target is refused",
	Args:    []string{"record", "target"},
	Setup: func(fs *flag.FlagSet) cli.Action {
		reason := fs.String("m", "", "why the links still hold; writes the evidence and re-pins every link from the record to the target that needs a re-check. A blank reason is an error. A closed or fallen target is refused")
		return func(env *cli.Env, args []string) error {
			reasonSet := false
			fs.Visit(func(f *flag.Flag) { reasonSet = reasonSet || f.Name == "m" })
			if reasonSet && strings.TrimSpace(*reason) == "" {
				return cli.Usagef("-m needs a reason: say why the links still hold")
			}
			w, err := open(env)
			if err != nil {
				return err
			}
			if reasonSet {
				unlock, err := w.Lock()
				if err != nil {
					return err
				}
				defer unlock()
			}
			res, err := check.Run(w.Root, registry.Load(), w.Config.Allow)
			if err != nil {
				return err
			}
			if errs, _ := res.Diagnostics.Count(); errs > 0 {
				env.Warnf("the graph has %s; run mason validate", plural(errs, "error"))
			}
			if _, err := issuecache.Observe(w.Root, res.Graph); err != nil {
				env.Warnf("the issue cache can't be read: %v", err)
			}
			rec, err := res.Graph.Lookup(args[0])
			if err != nil {
				return err
			}
			target, err := res.Graph.Lookup(args[1])
			if err != nil {
				return err
			}
			edges := rec.LinksTo(target)
			if len(edges) == 0 {
				return fmt.Errorf("%s has no link to %s", rec.ID, target.ID)
			}
			// Evidence is rendered with whole seconds, so that is the time
			// the re-check is judged at.
			now := time.Now().Truncate(time.Second)
			r, err := pinning.NewRecheck(edges, res.Broken(), now)
			if errors.Is(err, pinning.ErrNoConcern) {
				return fmt.Errorf("the link from %s to %s needs no re-check", rec.ID, target.ID)
			} else if err != nil {
				return err
			}
			if !reasonSet {
				for _, e := range r.Links {
					printChange(env.Stdout, w.Root, e)
				}
				return nil
			}
			title := fmt.Sprintf("Re-check of %s against %s@r%d", rec.ID, target.ID, target.Current().Rev)
			path, madeActv, err := writeEvidence(env, w, title, rec.ID, *reason, now)
			if err != nil {
				return err
			}
			created := graph.Ref{Name: strings.TrimSuffix(filepath.Base(path), ".md")}
			plan := r.Plan(created)
			if err := pinning.Apply(w.Root, plan); err != nil {
				return withCleanup(err, errors.Join(os.Remove(path), removeIf(madeActv)))
			}
			fmt.Fprintln(env.Stdout, path)
			for _, a := range plan.Actions {
				fmt.Fprintln(env.Stdout, a)
			}
			return nil
		}
	},
}

// writeEvidence writes an evidence record titled title, about the record
// about, with reason as its body, attached to the session's activity. It
// returns the evidence's path and the activity's when it had to make one, so
// a caller whose own write fails can remove both. When it fails, it leaves
// nothing behind.
func writeEvidence(env *cli.Env, w *workspace.Workspace, title, about, reason string, now time.Time) (path, madeActv string, err error) {
	typ, err := registry.Load().Find("evidence")
	if err != nil {
		return "", "", err
	}
	sess, err := sessionFromEnv()
	if err != nil {
		return "", "", err
	}
	actv, madeActv, err := attachSession(env, w, typ, "", false, initiativeHint(sess, ""), now)
	if err != nil {
		return "", "", err
	}
	created, err := graph.Create(w.Root, typ, title, now, graph.CreateOptions{GeneratedBy: actv, Links: map[string][]string{"about": {about}}, Body: reason})
	if err != nil {
		return "", "", withCleanup(err, removeIf(madeActv))
	}
	return filepath.Join(w.Root, filepath.FromSlash(created.Path)), madeActv, nil
}

// removeIf removes the file at path, unless path is empty.
func removeIf(path string) error {
	if path == "" {
		return nil
	}
	return os.Remove(path)
}

// withCleanup returns err, adding cleanup's error when what was written
// couldn't be removed.
func withCleanup(err, cleanup error) error {
	if cleanup != nil {
		return fmt.Errorf("%w (and what was written couldn't be removed: %v)", err, cleanup)
	}
	return err
}

// printChange prints what a re-check of the link needs to judge. root is the
// workspace root, where a drifted issue's cached copy is read.
func printChange(w io.Writer, root string, e *graph.Edge) {
	c := e.Change()
	head := fmt.Sprintf("%s %s %s: %s", e.From.ID, e.Name, e.Target.ID, c.Concerns)
	if c.From > 0 && c.From < c.To {
		head += fmt.Sprintf(", pinned r%d, now r%d (%s)", c.From, c.To, changeKinds(c.Between))
	}
	fmt.Fprintln(w, head)
	switch {
	case c.Before != nil:
		printWording(w, fmt.Sprintf("r%d", c.From), c.Before)
		printWording(w, fmt.Sprintf("r%d", c.To), c.After)
	case c.Commit != "":
		fmt.Fprintf(w, "  r%d is in commit %s; see git diff %s -- %s\n", c.From, c.Commit, c.Commit, e.Target.File.Path)
	case c.From > 0 && c.From < c.To:
		fmt.Fprintf(w, "  r%d's text isn't in a commit; see git log -- %s\n", c.From, e.Target.File.Path)
	}
	if len(c.DoubtedBy) > 0 {
		fmt.Fprintln(w, "  doubted by:")
		for _, n := range c.DoubtedBy {
			fmt.Fprintf(w, "    %s  %s\n", n.ID, n.Fields.Text("title"))
		}
	}
	if c.Concerns.Has(graph.Drifted) {
		printIssueChange(w, root, e.Target)
	}
}

// printIssueChange prints what t's issue says now, from this checkout's cache,
// and how it differs from the text t acknowledged.
func printIssueChange(w io.Writer, root string, t *graph.Node) {
	ack, err := issues.Acknowledgement(root, t.TrackedURL(), t.Acknowledged())
	if err != nil {
		fmt.Fprintf(w, "  the issue cache can't be read: %v\n", err)
		return
	}
	if ack == nil {
		fmt.Fprintf(w, "  the issue isn't in this checkout's cache; run `mason show %s --refresh`\n", t.ID)
		return
	}
	fmt.Fprintf(w, "  the issue now, fetched %s: %s\n", issues.Ago(ack.Age), ack.URL)
	fmt.Fprintf(w, "    title: %s\n", ack.Current.Title)
	for _, l := range strings.Split(strings.TrimSpace(ack.Current.Body), "\n") {
		if l == "" {
			fmt.Fprintln(w)
		} else {
			fmt.Fprintf(w, "    %s\n", l)
		}
	}
	if ack.Acknowledged == nil {
		fmt.Fprintf(w, "  the acknowledged text (%s) isn't in this checkout's cache; see the issue's edit history at %s\n", t.Acknowledged(), ack.URL)
		return
	}
	fmt.Fprintf(w, "  changed since it was acknowledged (%s):\n", t.Acknowledged())
	for _, l := range strings.Split(strings.TrimSuffix(textdiff.Diff(issueText(*ack.Acknowledged), issueText(ack.Current)), "\n"), "\n") {
		fmt.Fprintf(w, "    %s\n", l)
	}
}

// issueText is the text of a cached issue copy that the diff compares.
func issueText(c issuecache.Copy) string {
	return "# " + c.Title + "\n\n" + c.Body
}

// changeKinds says whether the revisions between were breaking: "breaking"
// for one, "r2 breaking, r3 non-breaking" for several.
func changeKinds(revs []graph.Revision) string {
	kind := func(r graph.Revision) string {
		if r.Breaking {
			return "breaking"
		}
		return "non-breaking"
	}
	if len(revs) == 1 {
		return kind(revs[0])
	}
	var parts []string
	for _, r := range revs {
		parts = append(parts, fmt.Sprintf("r%d %s", r.Rev, kind(r)))
	}
	return strings.Join(parts, ", ")
}

// printWording prints a revision's meaning fields, one line each by name.
func printWording(w io.Writer, rev string, fields map[string]record.Out) {
	for _, name := range slices.Sorted(maps.Keys(fields)) {
		fmt.Fprintf(w, "  %s %s: %s\n", rev, name, strings.TrimSpace(fmt.Sprint(fields[name].Plain())))
	}
}
