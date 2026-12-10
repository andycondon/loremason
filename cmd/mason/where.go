package main

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/index"
	"github.com/andycondon/loremason/internal/observe"
	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/workspace"
)

var whereCmd = &cli.Command{
	Name:     "where",
	Summary:  "show where an initiative stands",
	Args:     []string{"initiative"},
	Optional: true,
	Setup: func(fs *flag.FlagSet) cli.Action {
		links := linksFlag(fs)
		refresh := fs.Bool("refresh", false, "ask GitHub about every promoted task now, ignoring the expiry")
		return func(env *cli.Env, args []string) error {
			return queryIn(func(w *workspace.Workspace, x *index.Index, p observe.Provider, args []string, out io.Writer) error {
				ref := ""
				if len(args) > 0 && strings.TrimSpace(args[0]) == "" {
					return cli.Usagef("where needs an initiative: a slug, ID or alias, not an empty name")
				}
				if len(args) > 0 {
					ref = args[0]
				} else {
					sess, ini, ok, err := sessionDefault(w)
					if err != nil {
						return err
					}
					if !ok {
						return cli.Usagef("where needs an initiative: %s", initiativeHint(sess, "pass an initiative"))
					}
					ref = ini.ID
				}
				v, err := x.Where(ref)
				if err != nil {
					return err
				}
				rep, x2, closeIndex, err := refreshed(env, w, p, x, v.Tracked, *refresh)
				defer closeIndex()
				if err != nil {
					return err
				}
				if x2 != x {
					if v, err = x2.Where(ref); err != nil {
						return err
					}
				}
				printView(out, recordFormat{ws: w, links: *links}, v, trackedSection(v, rep))
				return nil
			})(env, args)
		}
	},
}

// listed is a promoted task with what to print for its issue.
type listed struct {
	Task  index.Summary
	Shown observe.Shown
}

// trackedSection returns the promoted section of v with each task's issue shown: its
// title, URL, state and notice. Tasks whose issue is closed are dropped. A
// task with nothing in r is shown with the title it was promoted with. r
// may be nil.
func trackedSection(v *index.View, r *observe.Report) []listed {
	var out []listed
	for _, p := range v.Tracked {
		var s observe.Shown
		ok := false
		if r != nil {
			s, ok = r.Shown[p.Task.ID]
		}
		if !ok {
			s = observe.Shown{Title: p.Task.Title, URL: p.URL}
		}
		if s.Closed {
			continue
		}
		out = append(out, listed{Task: p.Task, Shown: s})
	}
	return out
}

// printView prints the view: the initiative, then its fixed sections (see
// registry.FixedWhereHeadings), with a section for each type that has a where heading and
// records in the initiative, and, when it has any, its notes. The promoted section prints listed (see trackedSection)
// in place of v.Tracked: each task, then its issue's link, state and notice.
// A section with nothing in it says "none". Records print
// as f formats them, and what belongs to a record is indented under it.
func printView(w io.Writer, f recordFormat, v *index.View, ls []listed) {
	fmt.Fprintln(w, f.line(v.Initiative))

	section(w, registry.FixedWhereHeadings.InProgress, len(v.InProgress), func() {
		for _, s := range v.InProgress {
			fmt.Fprintf(w, "  %s\n", f.line(s))
		}
	})
	section(w, registry.FixedWhereHeadings.Next, len(v.Next), func() {
		for _, s := range v.Next {
			fmt.Fprintf(w, "  %s\n", f.line(s))
		}
	})
	section(w, registry.FixedWhereHeadings.Blocked, len(v.Blocked), func() {
		for _, b := range v.Blocked {
			fmt.Fprintf(w, "  %s\n", f.line(b.Task))
			for _, by := range b.By {
				fmt.Fprintf(w, "    waiting on  %s\n", f.line(by))
			}
		}
	})
	section(w, registry.FixedWhereHeadings.Tracked, len(ls), func() {
		for _, l := range ls {
			t := l.Task
			t.Title = l.Shown.Title
			fmt.Fprintf(w, "  %s\n", f.line(t))
			url := l.Shown.URL
			if url == "" {
				url = "none"
			}
			line := "    issue  " + url
			if l.Shown.State != "" {
				line += "  " + l.Shown.State
			}
			if l.Shown.MovedFrom != "" {
				line += "  (moved from " + l.Shown.MovedFrom + ")"
			}
			fmt.Fprintln(w, line)
			if l.Shown.Notice != "" {
				fmt.Fprintf(w, "    %s\n", l.Shown.Notice)
			}
		}
	})
	section(w, registry.FixedWhereHeadings.Open, len(v.Open), func() {
		for _, q := range v.Open {
			fmt.Fprintf(w, "  %s\n", f.line(q.Summary))
			for _, p := range q.Pending {
				fmt.Fprintf(w, "    answer waiting  %s\n", f.line(p))
			}
		}
	})
	for _, ts := range v.ByType {
		fmt.Fprintf(w, "\n%s\n", ts.Heading)
		for _, r := range ts.Records {
			fmt.Fprintf(w, "  %s\n", f.line(r))
		}
	}
	section(w, registry.FixedWhereHeadings.Recheck, len(v.Recheck), func() {
		printRechecks(w, f, v.Recheck, "  ")
	})
	if v.Notes != "" {
		fmt.Fprintf(w, "\n%s\n", registry.FixedWhereHeadings.Notes)
		for _, l := range strings.Split(v.Notes, "\n") {
			if l == "" {
				fmt.Fprintln(w)
				continue
			}
			fmt.Fprintf(w, "  %s\n", l)
		}
	}
}

// section prints a heading, then what fill prints, or "none" when n is zero.
func section(w io.Writer, heading string, n int, fill func()) {
	fmt.Fprintf(w, "\n%s\n", heading)
	if n == 0 {
		fmt.Fprintln(w, "  none")
		return
	}
	fill()
}
