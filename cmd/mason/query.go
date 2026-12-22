package main

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/index"
	"github.com/andycondon/loremason/internal/mdlink"
	"github.com/andycondon/loremason/internal/observe"
	"github.com/andycondon/loremason/internal/words"
	"github.com/andycondon/loremason/internal/workspace"
)

var findCmd = &cli.Command{
	Name:     "find",
	Summary:  "list the records whose title or body has all of the words",
	Args:     []string{"words"},
	Variadic: true,
	Setup: func(fs *flag.FlagSet) cli.Action {
		links := linksFlag(fs)
		return func(env *cli.Env, args []string) error {
			if len(index.Words(strings.Join(args, " "))) == 0 {
				env.Warnf("no words to search for; find looks for letters and digits")
				return nil
			}
			return queryIn(func(ws *workspace.Workspace, x *index.Index, p observe.Provider, args []string, w io.Writer) error {
				targets, err := x.Tracked("")
				if err != nil {
					return err
				}
				rep, x2, closeIndex, err := refreshed(env, ws, p, x, targets, false)
				defer closeIndex()
				if err != nil {
					return err
				}
				f := recordFormat{ws: ws, links: *links}
				found, err := x2.Find(strings.Join(args, " "))
				for _, s := range found {
					if sh, ok := rep.Shown[s.ID]; ok {
						s.Title = sh.Title
					}
					fmt.Fprintln(w, f.line(s))
				}
				return err
			})(env, args)
		}
	},
}

var showCmd = &cli.Command{
	Name:    "show",
	Summary: "print a record's text and its links in both directions",
	Args:    []string{"record ID"},
	Setup: func(fs *flag.FlagSet) cli.Action {
		links := linksFlag(fs)
		review := fs.Bool("review", false, "print the command that opens the record for review, which the workspace config sets as review, and nothing else")
		refresh := fs.Bool("refresh", false, "ask GitHub about the task's issue now, ignoring the expiry")
		return func(env *cli.Env, args []string) error {
			if *review && *links {
				return cli.Usagef("show takes --review or --links, not both: --review prints one command line and no record")
			}
			return queryIn(func(ws *workspace.Workspace, x *index.Index, p observe.Provider, args []string, w io.Writer) error {
				d, err := x.Show(args[0])
				if err != nil {
					return err
				}
				var sh observe.Shown
				has := false
				t, ok, err := x.TrackedTask(d.ID)
				if err != nil {
					return err
				}
				if ok {
					rep, _, closeIndex, err := refreshed(env, ws, p, x, []index.Tracked{t}, *refresh)
					defer closeIndex()
					if err != nil {
						return err
					}
					sh, has = rep.Shown[d.ID]
				}
				if *review {
					cmd, err := ws.ReviewCommand(d.ID)
					if err != nil {
						return err
					}
					fmt.Fprintln(w, cmd)
					return nil
				}
				f := recordFormat{ws: ws, links: *links}
				summary := d.Summary
				if has {
					summary.Title = sh.Title
				}
				fmt.Fprintln(w, f.line(summary))
				for _, s := range d.Shown {
					fmt.Fprintf(w, "%s  %s\n", s.Name, s.Value)
				}
				if d.StatusFrom != "" {
					fmt.Fprintf(w, "status  %s (from %s)\n", d.Status, d.StatusFrom)
				}
				if d.StatusSet != nil {
					fmt.Fprintln(w, setByLine(*d.StatusSet))
				}
				if sh.State != "" {
					fmt.Fprintln(w, "state  "+sh.State)
				}
				if sh.Notice != "" {
					fmt.Fprintln(w, sh.Notice)
				}
				body := d.Body
				if sh.HasContent() {
					body = sh.Body
				}
				if body = strings.TrimSpace(body); body != "" {
					fmt.Fprintf(w, "\n%s\n", body)
				}
				printEntries(w, f, d.Entries)
				printLinks(w, f, "links out:", d.Out)
				printLinks(w, f, "links in:", d.In)
				return nil
			})(env, args)
		}
	},
}

// setByLine is show's line for a status mason set: by mason status, or by
// mason new or mason revise of the record whose change set it.
func setByLine(s graph.StatusSet) string {
	by := "mason " + s.By.String()
	if s.Changed.Name != "" {
		by += " of " + s.Changed.String()
	}
	switch {
	case s.Session != "" && s.Actor != "":
		return "set by  " + by + ", session " + s.Session + ", actor " + s.Actor
	case s.Session != "":
		return "set by  " + by + ", session " + s.Session + "; no actor recorded"
	case s.Actor != "":
		return "set by  " + by + ", actor " + s.Actor + "; no session recorded"
	}
	return "set by  " + by + "; no session or actor recorded"
}

var dependentsCmd = &cli.Command{
	Name:    "dependents",
	Summary: "list the records that rely on a record, directly or through others",
	Args:    []string{"record ID"},
	Setup: func(*flag.FlagSet) cli.Action {
		return query(func(x *index.Index, args []string, w io.Writer) error {
			deps, err := x.Dependents(args[0])
			for _, d := range deps {
				fmt.Fprintf(w, "%d  %s  via %s of %s\n", d.Depth, recordFormat{}.line(d.Summary), d.Field, d.On.ID)
			}
			return err
		})
	},
}

var staleCmd = &cli.Command{
	Name:    "stale",
	Summary: "list the links that need a re-check, grouped by the record that changed: stale pins, reopened or orphaned commitments, doubted beliefs, sources acknowledged again",
	Setup: func(*flag.FlagSet) cli.Action {
		return query(func(x *index.Index, _ []string, w io.Writer) error {
			changes, err := x.Stale()
			printRechecks(w, recordFormat{}, changes, "")
			return err
		})
	},
}

// printRechecks prints each changed record, then its links, each with why it
// needs a re-check, indented by indent. Records print as f says.
func printRechecks(w io.Writer, f recordFormat, changes []index.Change, indent string) {
	for _, c := range changes {
		rev := ""
		if c.Revision > 0 {
			rev = fmt.Sprintf("  r%d", c.Revision)
		}
		fmt.Fprintf(w, "%s%s%s\n", indent, f.line(c.Target), rev)
		for _, l := range c.Links {
			fmt.Fprintf(w, "%s  %s  %s  (%s)\n", indent, l.Field, f.linkLine(l.Link), concernReasons(l.Concerns, c.Target))
		}
	}
}

// concernReasons says why a link needs a re-check, naming the target where
// that helps. It is the one place both `stale` and `where` word it.
func concernReasons(c graph.Concern, target index.Summary) string {
	var why []string
	for _, f := range c.Each() {
		switch f {
		case graph.Orphaned:
			why = append(why, fmt.Sprintf("rests on %s, which is %s", target.ID, target.Status))
		case graph.Doubted:
			why = append(why, fmt.Sprintf("%s's support is undercut or undermined", target.ID))
		case graph.Reacknowledged:
			why = append(why, fmt.Sprintf("%s's source changed and was acknowledged since this link was checked", target.ID))
		default:
			why = append(why, f.String())
		}
	}
	return strings.Join(why, ", ")
}

var reopenedCmd = &cli.Command{
	Name:    "reopened",
	Summary: "list the commitments resting on a belief that has fallen",
	Setup: func(*flag.FlagSet) cli.Action {
		return query(func(x *index.Index, _ []string, w io.Writer) error {
			rs, err := x.Reopened()
			for _, r := range rs {
				fmt.Fprintf(w, "%s  rests on  %s  %s  (%s)\n", recordFormat{}.line(r.Commitment), r.Belief.ID, r.Belief.Title, r.Status)
			}
			return err
		})
	},
}

// query makes an action that opens the index, warns when the graph has
// errors, and runs one query that prints to stdout.
func query(run func(x *index.Index, args []string, stdout io.Writer) error) cli.Action {
	return queryIn(func(_ *workspace.Workspace, x *index.Index, _ observe.Provider, args []string, stdout io.Writer) error {
		return run(x, args, stdout)
	})
}

// queryIn is query for a run that also needs the workspace the action found,
// which is opened once.
func queryIn(run func(w *workspace.Workspace, x *index.Index, p observe.Provider, args []string, stdout io.Writer) error) cli.Action {
	return func(env *cli.Env, args []string) error {
		w, err := open(env)
		if err != nil {
			return err
		}
		x, p, err := openGraph(env, w)
		if err != nil {
			return err
		}
		defer x.Close()
		return run(w, x, p, args, env.Stdout)
	}
}

// openGraph opens the index for a command and warns when the issue cache
// can't be read or the graph has errors. The caller closes the index.
func openGraph(env *cli.Env, w *workspace.Workspace) (*index.Index, observe.Provider, error) {
	p, err := newProvider(w)
	if err != nil {
		return nil, nil, err
	}
	x, err := index.Open(w.Root, types(), w.Config.Allow, p)
	if err != nil {
		return nil, nil, err
	}
	warnCache(env, x)
	if n := x.Problems(); n > 0 {
		env.Warnf("the graph has %s; run mason validate", words.Plural(n, "error"))
	}
	return x, p, nil
}

// recordFormat is how a record is written in a list. The zero value writes
// the plain line; with links on, the record's title is a link to its file.
type recordFormat struct {
	ws    *workspace.Workspace // where record files are; needed only for links
	links bool
}

// linksFlag declares the --links flag of the commands that list records.
func linksFlag(fs *flag.FlagSet) *bool {
	return fs.Bool("links", false, "write each record as a Markdown link to its file, with its ID after the title")
}

// line is the one format for a record in a list. Plain, it is ID, type,
// status and title, two spaces apart. With links, it is
// "[title](file:///path) (ID)  type  status". A record with no status shows
// "-". A record with no known file, or a format with no workspace, is plain.
func (f recordFormat) line(s index.Summary) string {
	status := words.OrDash(s.Status)
	if !f.links || f.ws == nil || s.Path == "" {
		return words.RecordLine(s.ID, s.Type, s.Status, s.Title)
	}
	return fmt.Sprintf("[%s](%s) (%s)  %s  %s", mdlink.Text(s.Title), mdlink.FileURL(f.ws.File(s.Path)), s.ID, s.Type, status)
}

// linkLine is the record at the other end of a link, with its pin if any.
func (f recordFormat) linkLine(l index.Link) string {
	s := f.line(l.Other)
	if l.Pin != nil {
		s += fmt.Sprintf("  pinned r%d", l.Pin.Rev)
		if l.Pin.FP != "" {
			s += " " + l.Pin.FP
		}
	}
	return s
}

// printEntries prints each list of a record's entries: the list's name, then
// per entry its local name, status, title when it has one and shown fields,
// then the links it holds.
func printEntries(w io.Writer, f recordFormat, lists []index.EntryList) {
	for _, l := range lists {
		fmt.Fprintf(w, "\n%s:\n", l.List)
		for _, it := range l.Entries {
			parts := []string{it.Local, words.OrDash(it.Status)}
			if it.Title != "" {
				parts = append(parts, it.Title)
			}
			for _, s := range it.Shown {
				parts = append(parts, s.Name+" "+s.Value)
			}
			fmt.Fprintf(w, "  %s\n", strings.Join(parts, "  "))
			for _, k := range it.Links {
				fmt.Fprintf(w, "    %s  %s\n", k.Field, f.linkLine(k))
			}
		}
	}
}

func printLinks(w io.Writer, f recordFormat, heading string, links []index.Link) {
	if len(links) == 0 {
		return
	}
	fmt.Fprintf(w, "\n%s\n", heading)
	for _, l := range links {
		field := l.Field
		if l.Local != "" {
			field += " [" + l.Local + "]" // made by that entry of the record named
		}
		fmt.Fprintf(w, "  %s  %s\n", field, f.linkLine(l))
	}
}

// warnCache warns, once, when the issue cache couldn't be read and x was built as if it were empty. A refresh that then
// meets the same cache adds no second warning.
func warnCache(env *cli.Env, x *index.Index) {
	if err := x.ObserveErr(); err != nil {
		env.Warnf("couldn't read the issue cache, so issues are fetched each time or show as never fetched: %v", err)
	}
}
