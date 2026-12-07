package main

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/index"
	"github.com/andycondon/loremason/internal/issues"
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
			return queryIn(func(w *workspace.Workspace, x *index.Index, args []string, out io.Writer) error {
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
				run, x2, closeIndex, err := refreshed(env, w, x, v.Promoted, *refresh)
				defer closeIndex()
				if err != nil {
					return err
				}
				if x2 != x {
					if v, err = x2.Where(ref); err != nil {
						return err
					}
				}
				printView(out, recordFormat{ws: w, links: *links}, v, issues.Overlay(v, run))
				return nil
			})(env, args)
		}
	},
}

// whereHeadings are the headings of the fixed sections of mason where. A
// type's where heading (registry Type.Where) must not be one of them.
var whereHeadings = struct {
	InProgress, Next, Blocked, Promoted, Open, Recheck, Notes string
}{"in progress", "next up", "blocked", "promoted", "open questions", "needs a re-check", "notes"}

// printView prints the view: the initiative, then its fixed sections (see
// whereHeadings), with a section for each type that has a where heading and
// records in the initiative, and, when it has any, its notes. The promoted section prints listed (see issues.Overlay)
// in place of v.Promoted: each task, then its issue's link, state and notice.
// A section with nothing in it says "none". Records print
// as f formats them, and what belongs to a record is indented under it.
func printView(w io.Writer, f recordFormat, v *index.View, listed []issues.Listed) {
	fmt.Fprintln(w, f.line(v.Initiative))

	section(w, whereHeadings.InProgress, len(v.InProgress), func() {
		for _, s := range v.InProgress {
			fmt.Fprintf(w, "  %s\n", f.line(s))
		}
	})
	section(w, whereHeadings.Next, len(v.Next), func() {
		for _, s := range v.Next {
			fmt.Fprintf(w, "  %s\n", f.line(s))
		}
	})
	section(w, whereHeadings.Blocked, len(v.Blocked), func() {
		for _, b := range v.Blocked {
			fmt.Fprintf(w, "  %s\n", f.line(b.Task))
			for _, by := range b.By {
				fmt.Fprintf(w, "    waiting on  %s\n", f.line(by))
			}
		}
	})
	section(w, whereHeadings.Promoted, len(listed), func() {
		for _, l := range listed {
			t := l.Task
			t.Title = l.Shown.Title
			fmt.Fprintf(w, "  %s\n", f.line(t))
			url := l.Shown.URL
			if url == "" {
				url = "none"
			}
			line := "    issue  " + url
			if l.Shown.State != "" {
				line += "  " + string(l.Shown.State)
			}
			if l.Shown.MovedFrom != "" {
				line += "  (moved from " + l.Shown.MovedFrom + ")"
			}
			fmt.Fprintln(w, line)
			if l.Shown.Notice.Kind != issues.NoNotice {
				fmt.Fprintf(w, "    %s\n", l.Shown.Notice.String())
			}
		}
	})
	section(w, whereHeadings.Open, len(v.Open), func() {
		for _, q := range v.Open {
			fmt.Fprintf(w, "  %s\n", f.line(q.Summary))
			for _, p := range q.Pending {
				fmt.Fprintf(w, "    answer waiting  %s\n", f.line(p))
			}
		}
	})
	for _, ts := range v.Sections {
		fmt.Fprintf(w, "\n%s\n", ts.Heading)
		for _, r := range ts.Records {
			fmt.Fprintf(w, "  %s\n", f.line(r))
		}
	}
	section(w, whereHeadings.Recheck, len(v.Recheck), func() {
		printRechecks(w, f, v.Recheck, "  ")
	})
	if v.Notes != "" {
		fmt.Fprintf(w, "\n%s\n", whereHeadings.Notes)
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
