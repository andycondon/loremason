package pluginlint

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/andycondon/loremason/internal/diag"
)

// Kind is which of the two kinds of check a check is. Every check is one of them.
type Kind uint8

const (
	// Resolution reports a reference that resolves to nothing shipped, or a
	// plugin folder, skill or agent that the marketplace, or a table the
	// linted repo's profile names, leaves out.
	Resolution Kind = iota + 1
	// Naming reports a resolving reference that a naming rule in the linted
	// repo's profile forbids.
	Naming
)

// String is "resolution", "naming", or "unknown".
func (k Kind) String() string {
	switch k {
	case Resolution:
		return "resolution"
	case Naming:
		return "naming"
	}
	return "unknown"
}

// Code names a check in what mason lint prints, such as unlisted-plugin.
type Code string

// Problem is one thing a check reports, at a place in a file.
type Problem struct {
	diag.Pos      // the file, relative to the linted repo's root, and the line
	Code     Code // the check that reported it
	Msg      string
}

// String is "<path>:<line>: <code>: <message>".
func (p Problem) String() string { return fmt.Sprintf("%s:%d: %s: %s", p.Path, p.Line, p.Code, p.Msg) }

// Input is everything a check reads.
type Input struct {
	Repo    *Repo
	Profile *Profile      // the linted repo's lint profile; nil when it has none
	Scanned []Doc         // the Markdown files the profile names to scan, as ReadScan reads them; nil with no profile
	Tables  []MappedTable // the tables the profile maps to what is shipped, as ReadTables finds them; nil with no profile
}

// Check is one of mason lint's checks, declared with its kind.
type Check struct {
	Code Code
	Kind Kind
	run  func(Input) []Problem // reports each problem's place and message; Lint sets its Code
}

// checks is every check mason lint makes, each declared with its kind, the
// one table of them. A check enters only if it reports a reference that
// resolves to nothing shipped, or a plugin folder, skill or agent that
// marketplace.json or a profile-mapped table leaves out, or a profile entry
// that maps a table nobody can find (Resolution), or reports a resolving
// reference that a naming rule forbids (Naming): never wording, never that
// two copies of something match, and never what `claude plugin validate`
// already checks (the shape of manifests and frontmatter, JSON syntax,
// missing fields).
var checks = []Check{
	{Code: CodeUnlistedPlugin, Kind: Resolution, run: unlistedPlugins},
	{Code: CodeNotPluginFolder, Kind: Resolution, run: notPluginFolders},
	{Code: CodePluginNameMismatch, Kind: Resolution, run: misnamedPlugins},
	{Code: CodeUnknownAgent, Kind: Resolution, run: unknownAgents},
	{Code: CodeUnreadAgentField, Kind: Resolution, run: unreadAgentFields},
	{Code: CodeBareAgent, Kind: Resolution, run: bareAgents},
	{Code: CodeUnknownReference, Kind: Resolution, run: unknownReferences},
	{Code: CodeUnknownPrefix, Kind: Resolution, run: unknownPrefixes},
	{Code: CodeForbiddenReference, Kind: Naming, run: forbiddenReferences},
	{Code: CodeTableNotFound, Kind: Resolution, run: tablesNotFound},
	{Code: CodeTableOmits, Kind: Resolution, run: tableOmissions},
	{Code: CodeTableUnshipped, Kind: Resolution, run: tableUnshipped},
}

// Lint runs every check over in and returns what they report, each with its
// check's code, sorted by file, line, code and message.
func Lint(in Input) []Problem {
	var out []Problem
	for _, c := range checks {
		for _, p := range c.run(in) {
			p.Code = c.Code
			out = append(out, p)
		}
	}
	slices.SortStableFunc(out, func(a, b Problem) int {
		return cmp.Or(
			cmp.Compare(a.Path, b.Path),
			cmp.Compare(a.Line, b.Line),
			cmp.Compare(a.Code, b.Code),
			cmp.Compare(a.Msg, b.Msg),
		)
	})
	return out
}

// problemAt is a problem at path's line, with a message; Lint sets its Code.
func problemAt(path string, line int, format string, args ...any) Problem {
	return Problem{Pos: diag.Pos{Path: path, Line: line}, Msg: fmt.Sprintf(format, args...)}
}
