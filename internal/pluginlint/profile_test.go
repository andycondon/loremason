package pluginlint

import (
	"testing"

	"github.com/andycondon/loremason/internal/diag"
)

// ---- Refusal ----

func TestRefusalString(t *testing.T) {
	r := Refusal{Pos: diag.Pos{Path: ProfilePath, Line: 3}, Kind: RefusedSchema, Msg: "m"}
	if got, want := r.String(), ".mason-lint.yaml:3: m"; got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
}

// ---- ProfileError ----

func TestProfileErrorString(t *testing.T) {
	a := Refusal{Pos: diag.Pos{Path: ProfilePath, Line: 2}, Kind: RefusedSchema, Msg: "a"}
	b := Refusal{Pos: diag.Pos{Path: ProfilePath, Line: 5}, Kind: RefusedSchema, Msg: "b"}
	e := &ProfileError{Refusals: []Refusal{a, b}}
	if got, want := e.Error(), a.String()+"\n"+b.String(); got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
}
