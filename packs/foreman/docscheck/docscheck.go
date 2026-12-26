// Package docscheck checks a repo's docs as the docs section of its profile
// says. It runs the linters the section lists, which is how links, diagrams and
// style are checked, by tools such as lychee, mmdc and Vale. What no such tool
// does it checks itself: it fails a page whose code names a file path that isn't
// among the repo's files, or a command or flag that the program's --help doesn't
// show, and warns about a runbook nobody has recorded following and a page over
// its word limit. It runs programs through a port, reads no disk and imports no
// adapter.
package docscheck

import (
	"bytes"
	"context"
	"fmt"
	"io"

	"github.com/andycondon/loremason/packs/foreman/repoprofile"
	"github.com/andycondon/loremason/packs/foreman/toolset"
)

// Page is a page of the docs.
type Page struct {
	Name string // its path relative to the top level
	Text string
}

// Shell makes what runs a command in dir, its standard output and error both
// written to output.
type Shell func(dir string, output io.Writer) toolset.Runner

// Finding is what one check found.
type Finding struct {
	From    string // the check or linter that found it
	Warning bool   // it doesn't fail the check
	Text    string // what it printed, or why it failed or couldn't run
}

// Report is what a check of the docs found.
type Report struct {
	Findings []Finding
}

// Failed reports whether a finding is more than a warning.
func (r Report) Failed() bool {
	for _, f := range r.Findings {
		if !f.Warning {
			return true
		}
	}
	return false
}

// Check runs every linter docs lists, one after the other in that order, each
// in the folder top. A linter whose command fails, one that can't be run
// included, gives a finding; one that passes gives none. When ctx ends, Check
// returns an error wrapping ctx.Err() and runs no further linter; the report
// then holds only what the linters before had found.
func Check(ctx context.Context, top string, docs repoprofile.Docs, shell Shell) (Report, error) {
	var r Report
	for _, l := range docs.Linters {
		if err := ctx.Err(); err != nil {
			return r, fmt.Errorf("linter %s wasn't run: %w", l.Name, err)
		}
		var out bytes.Buffer
		err := shell(top, &out).Run(ctx, toolset.Command(l.Run))
		if ctxErr := ctx.Err(); ctxErr != nil {
			return r, fmt.Errorf("linter %s was cut short: %w", l.Name, ctxErr)
		}
		if err == nil {
			continue
		}
		text := out.String()
		if text == "" {
			text = err.Error()
		}
		r.Findings = append(r.Findings, Finding{From: l.Name, Warning: l.WarnOnly, Text: text})
	}
	return r, nil
}
