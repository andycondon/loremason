// Package docscheck checks a repo's docs as the docs section of its profile
// says, by running the linters the section lists. It warns when a page breaks
// one of foreman's own style rules, which it holds and has Vale check, and
// fails a page with a link to a page or heading that doesn't exist, which
// lychee decides, with a Mermaid diagram that doesn't render, which Mermaid's
// mmdc decides, whose code names a file path that isn't among the repo's
// files, which it is given, or whose code names a command or a flag that the
// program's --help doesn't show. It warns about a runbook, a page the profile
// lists as one, that nobody has recorded following. It warns about a page over
// its word limit, which the profile may set for an area. It runs programs
// through a port, reads no disk and imports no adapter. The markdown toolset's install
// command, in toolsets/markdown.yaml, installs what the check needs, except
// git, which the command runs to list the pages and which is taken as already
// installed, and the programs the profile lists, which are the repo's own to
// provide.
package docscheck

import (
	"bytes"
	"context"
	"fmt"
	"io"

	"github.com/andycondon/loremason/packs/foreman/repoprofile"
	"github.com/andycondon/loremason/packs/foreman/toolset"
)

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
