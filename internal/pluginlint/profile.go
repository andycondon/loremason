package pluginlint

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/andycondon/loremason/internal/diag"
)

// ProfilePath is where a linted repo keeps its lint profile, relative to its root.
const ProfilePath = ".mason-lint.yaml"

// RefusalKind is why a lint profile is refused.
type RefusalKind uint8

const (
	// RefusedYAML is a profile that isn't YAML a profile can hold.
	RefusedYAML RefusalKind = iota + 1
	// RefusedVersion is a profile that doesn't start with version: 1.
	RefusedVersion
	// RefusedSchema is a profile that doesn't match the profile format's JSON Schema.
	RefusedSchema
)

// Refusal is one reason a lint profile is refused, at a line of it.
type Refusal struct {
	diag.Pos // the profile's path, relative to the linted repo's root, and the line
	Kind     RefusalKind
	Msg      string
}

// String is "<path>:<line>: <message>".
func (r Refusal) String() string { return fmt.Sprintf("%s:%d: %s", r.Path, r.Line, r.Msg) }

// refusalAt is a refusal of kind k at line of the profile.
func refusalAt(k RefusalKind, line int, format string, args ...any) Refusal {
	return Refusal{Pos: diag.Pos{Path: ProfilePath, Line: line}, Kind: k, Msg: fmt.Sprintf(format, args...)}
}

// ErrNoProfile is the error for a repo with no lint profile at ProfilePath.
var ErrNoProfile = errors.New("found no " + ProfilePath)

// ProfileError refuses a lint profile: every reason found, ordered by line.
type ProfileError struct{ Refusals []Refusal }

// Error is each refusal's String, one per line.
func (e *ProfileError) Error() string {
	lines := make([]string, len(e.Refusals))
	for i, r := range e.Refusals {
		lines[i] = r.String()
	}
	return strings.Join(lines, "\n")
}

// sortRefusals orders refusals by line, then message.
func sortRefusals(rs []Refusal) {
	slices.SortStableFunc(rs, func(a, b Refusal) int {
		return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(a.Msg, b.Msg))
	})
}

// ItemKinds is which kinds of a target group's items a naming rule forbids naming.
type ItemKinds struct {
	Skills bool // may_not_name lists skills
	Agents bool // may_not_name lists agents
}

// TableKind is what the first cell of each row of a profile's table names.
type TableKind uint8

const (
	// TableOfPlugins is lists: plugins: a shipped plugin by name; the row's other cells name its skills and agents.
	TableOfPlugins TableKind = iota + 1
	// TableOfSkills is lists: skills: a skill written <plugin>:<name>.
	TableOfSkills
	// TableOfAgents is lists: agents: an agent written <plugin>:<name>.
	TableOfAgents
)

// Table is one Markdown table a profile maps to what is shipped.
type Table struct {
	File   string    // the Markdown file it is in, relative to the repo's root
	Header string    // the text of its first header cell, which tells it from the file's other tables
	Lists  TableKind // what each row names
	Line   int       // the line of the profile its entry starts on
}
