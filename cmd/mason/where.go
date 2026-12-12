package main

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/index"
	"github.com/andycondon/loremason/internal/observe"
	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/words"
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
				held := p.Held(targets(v.HeldTargets()))
				for _, l := range held.Warnings {
					env.Warnf("%s", l)
				}
				k := index.Known{Refreshed: rep.Shown, Held: held.Shown}
				rel := v.Settle(k)
				var st *index.StageReport
				if v.Spec != nil {
					r := v.Spec.Stage(k) // the same Known Settle reads
					st = &r
				}
				printView(out, recordFormat{ws: w, links: *links}, v, rel, st, trackedSection(v, rep))
				return nil
			})(env, args)
		}
	},
}

// listed is a promoted task with what to print for its issue.
type listed struct {
	Task     index.Summary
	Shown    observe.Shown
	Artifact string // the artifact that names the issue
	Changed  bool   // a change to the issue is not yet acknowledged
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
		out = append(out, listed{Task: p.Task, Shown: s, Artifact: p.Artifact, Changed: p.Changed})
	}
	return out
}

// printView prints the view: the initiative, then its fixed sections (see
// registry.FixedWhereHeadings), with a section for each type that has a where heading and
// records in the initiative, and, when it has any, its notes. When st isn't
// nil, the stage section (see printStage) comes first, before the fixed
// sections. The loose ideas section (index.View.Loose) comes next, only
// when it lists an idea: unlike the others, it is left out rather than
// saying "none". The promoted section prints listed (see trackedSection)
// in place of v.Tracked: each task, then its issue's link, state and notice.
// A section with nothing in it says "none". Records print
// as f formats them, and what belongs to a record is indented under it.
// Next up and blocked print rel (see index.View.Settle): each next-up task
// with the blockers that released it, each blocked task with the blockers it
// still waits on.
func printView(w io.Writer, f recordFormat, v *index.View, rel index.Release, st *index.StageReport, ls []listed) {
	fmt.Fprintln(w, f.line(v.Initiative))
	if st != nil {
		printStage(w, f, st, v.InProgress)
	}
	if len(v.Loose) > 0 {
		fmt.Fprintf(w, "\n%s\n", registry.FixedWhereHeadings.Loose)
		for _, s := range v.Loose {
			fmt.Fprintf(w, "  %s\n", f.line(s))
		}
	}
	judged := func(label string, j index.Judgement) {
		line := "    " + label + "  " + f.line(j.Summary)
		suffix, notice := blockerNote(j)
		if suffix != "" {
			line += "  " + suffix
		}
		fmt.Fprintln(w, line)
		if notice != "" {
			fmt.Fprintf(w, "      %s\n", notice)
		}
	}

	section(w, registry.FixedWhereHeadings.InProgress, len(v.InProgress), func() {
		for _, s := range v.InProgress {
			fmt.Fprintf(w, "  %s\n", f.line(s))
		}
	})
	section(w, registry.FixedWhereHeadings.Next, len(rel.Next), func() {
		for _, n := range rel.Next {
			fmt.Fprintf(w, "  %s\n", f.line(n.Task))
			for _, j := range n.ReleasedBy {
				judged("released by", j)
			}
		}
	})
	section(w, registry.FixedWhereHeadings.Blocked, len(rel.Blocked), func() {
		for _, b := range rel.Blocked {
			fmt.Fprintf(w, "  %s\n", f.line(b.Task))
			for _, j := range b.By {
				judged("waiting on", j)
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
			if l.Changed {
				fmt.Fprintf(w, "    its issue changed since it was last acknowledged; acknowledge it with mason rehash %s\n", l.Artifact)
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

// printStage prints the stage section: the stage, then each missing item,
// or each record the stage rests on. At building it prints one summary line
// first, counting the works not done and those of them in inProgress (the
// initiative's tasks in progress; see index.StageReport.Building), then each
// work not done on a line of its own, a promoted one with its issue's state
// and notice. printView calls it first, when st isn't nil.
func printStage(w io.Writer, f recordFormat, st *index.StageReport, inProgress []index.Summary) {
	fmt.Fprintf(w, "\n%s\n", registry.FixedWhereHeadings.Stage)
	fmt.Fprintf(w, "  %s\n", st.Stage)
	if st.Stage == index.StageBuilding {
		fmt.Fprintln(w, "    missing  "+notDoneLine(st.Building(inProgress)))
	}
	for _, m := range st.Missing {
		line, notice := missingLine(f, m)
		fmt.Fprintln(w, "    missing  "+line)
		if notice != "" {
			fmt.Fprintln(w, "      "+notice)
		}
	}
	for _, r := range st.RestsOn {
		fmt.Fprintln(w, "    rests on  "+f.line(r.Work)+"  "+trackedSuffix(r.Shown))
		if r.Shown.Notice != "" {
			fmt.Fprintln(w, "      "+r.Shown.Notice)
		}
	}
}

// notDoneLine words the building stage's summary: c.NotDone works not done,
// c.InProgress of them in progress.
func notDoneLine(c index.BuildingCount) string {
	noun := types().Spec.Work
	if c.NotDone != 1 {
		noun += "s"
	}
	line := fmt.Sprintf("%d %s not done", c.NotDone, noun)
	if c.InProgress > 0 {
		line += fmt.Sprintf(" (%d in progress)", c.InProgress)
	}
	return line
}

// missingLine words one missing item: the line after "missing  ", and the
// notice to print under it ("" for none). It reads m.Shown for a tracked work.
func missingLine(f recordFormat, m index.Missing) (line, notice string) {
	switch m.Kind {
	case index.NoPRD:
		return "no PRD", ""
	case index.PRDNotAccepted:
		return f.line(m.Record) + "  (not yet accepted)", ""
	case index.PRDNoRequirements:
		return f.line(m.Record) + "  (no requirements)", ""
	case index.Unimplemented:
		return f.line(m.Record) + "  (no " + types().Spec.Work + " implements it)", ""
	case index.ImplementsNothing:
		return f.line(m.Record) + "  (implements no " + types().Spec.Requirement + ")", ""
	case index.NotDone:
		if m.Shown != nil {
			return f.line(m.Record) + "  " + trackedSuffix(m.Shown), m.Shown.Notice
		}
		return f.line(m.Record), ""
	}
	return f.line(m.Record), ""
}

// blockerNote words a judged blocker for a released-by or waiting-on line: the suffix after the record and the notice line under it, each "" when there is none.
func blockerNote(j index.Judgement) (suffix, notice string) {
	switch j.Work {
	case graph.WorkGone:
		return "(no longer in force, so it never releases this task)", ""
	case graph.WorkNone:
		return "(" + words.Article(j.Type) + " has no progress, so it never releases this task)", ""
	case graph.WorkTracked:
		if !j.Member {
			return elsewhereNote(j)
		}
		if j.Shown != nil {
			notice = j.Shown.Notice
		}
		return trackedSuffix(j.Shown), notice
	}
	return "", ""
}

// elsewhereNote words a tracked blocker that isn't a member of the initiative: it was judged on what the provider holds and never refreshed.
func elsewhereNote(j index.Judgement) (suffix, notice string) {
	elsewhere := "it isn't part of this initiative"
	if len(j.Initiatives) > 0 {
		names := make([]string, len(j.Initiatives))
		for i, ini := range j.Initiatives {
			names[i] = ini.ID
			if ini.Slug != "" {
				names[i] += " (" + ini.Slug + ")"
			}
		}
		elsewhere = "it belongs to " + strings.Join(names, ", ")
	}
	if j.Shown != nil && j.Shown.Notice != "" {
		notice = j.Shown.Notice + "; "
	}
	return trackedSuffix(j.Shown), notice + "not refreshed: " + elsewhere
}

// trackedSuffix is the one wording of a tracked record's state:
// "(promoted, issue <State>)" when s has a State, "(promoted, its issue
// couldn't be found)" when s.NotFound, else "(promoted, its issue state
// isn't known)", s nil included.
func trackedSuffix(s *observe.Shown) string {
	switch {
	case s != nil && s.State != "":
		return "(promoted, issue " + s.State + ")"
	case s != nil && s.NotFound:
		return "(promoted, its issue couldn't be found)"
	}
	return "(promoted, its issue state isn't known)"
}
