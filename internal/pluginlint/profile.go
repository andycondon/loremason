package pluginlint

import (
	"fmt"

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
