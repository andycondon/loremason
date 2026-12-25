package jssymbols_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/symbols"
	"github.com/andycondon/loremason/packs/foreman/jssymbols"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// named returns the symbols of the files by name.
func named(files ...jssymbols.File) map[string]symbols.Symbol {
	out := map[string]symbols.Symbol{}
	for _, s := range jssymbols.Build(files).Symbols {
		out[s.Name] = s
	}
	return out
}

// fn is a function declaration whose signature and text are made from its name.
func fn(name string, uses ...jssymbols.Ref) jssymbols.Decl {
	sig := "function " + name + "()"
	return jssymbols.Decl{Name: name, Kind: "function", Signature: sig, Text: sig + " {}", Uses: uses}
}

func TestBuildNamesWhatUsesEachSymbol(t *testing.T) {
	ref := func(file, name string) jssymbols.Ref { return jssymbols.Ref{File: file, Name: name} }
	got := named(
		jssymbols.File{Name: "a.js", Decls: []jssymbols.Decl{
			fn("helper"),
			fn("zed", ref("a.js", "helper"), ref("a.js", "helper")),
			fn("main", ref("a.js", "helper"), ref("a.js", "main"), ref("a.js", "gone"), ref("c.js", "helper")),
		}, Outside: jssymbols.Outside{Text: "main()", Uses: []jssymbols.Ref{ref("a.js", "main")}}},
		jssymbols.File{Name: "b.js", Decls: []jssymbols.Decl{
			fn("helper"),
			fn("other", ref("b.js", "helper"), ref("a.js", "zed")),
		}},
	)

	for name, want := range map[string][]string{
		"a.js":        nil,
		"a.js#helper": {"a.js#main", "a.js#zed"},
		"a.js#main":   {"a.js", "a.js#main"},
		"a.js#zed":    {"b.js#other"},
		"b.js#helper": {"b.js#other"},
		"b.js#other":  nil,
	} {
		assert.Equal(t, want, got[name].Callers, name)
	}
	assert.Len(t, got, 6)
}

func TestBuildListsEachFilesOutsideCodeThenItsDeclarations(t *testing.T) {
	table := jssymbols.Build([]jssymbols.File{
		{Name: "z.js", Decls: []jssymbols.Decl{
			{Name: "Z", Kind: "class", Signature: "class Z\n  extends Y", Text: "class Z extends Y {}"},
			{Name: "a", Kind: "const", Signature: "const a", Text: "const a = 1"},
		}, Outside: jssymbols.Outside{Text: "go()"}},
		{Name: "lib/a.mjs", Decls: []jssymbols.Decl{fn("f")}},
	})

	var listed []string
	for _, s := range table.Symbols {
		listed = append(listed, s.Name+" | "+s.Kind+" | "+s.Signature)
	}
	assert.Equal(t, "javascript", table.Language)
	assert.Equal(t, []string{
		"z.js | module | module z.js",
		"z.js#Z | class | class Z extends Y",
		"z.js#a | const | const a",
		"lib/a.mjs#f | function | function f()",
	}, listed)
}

func TestANameDeclaredTwiceIsOneSymbol(t *testing.T) {
	first := jssymbols.Decl{Name: "f", Kind: "var", Signature: "var f", Text: "var f = 1"}
	second := fn("f", jssymbols.Ref{File: "a.js", Name: "g"})
	file := func(decls ...jssymbols.Decl) jssymbols.File {
		return jssymbols.File{Name: "a.js", Decls: decls}
	}
	user := fn("g", jssymbols.Ref{File: "a.js", Name: "f"})

	got := named(file(first, user, second))
	require.Len(t, got, 2)
	f := got["a.js#f"]
	assert.Equal(t, "var", f.Kind)
	assert.Equal(t, "var f", f.Signature)
	assert.Equal(t, []string{"a.js#g"}, f.Callers)
	assert.Equal(t, []string{"a.js#f"}, got["a.js#g"].Callers, "the second declaration's uses count")

	changed := second
	changed.Text = "function f() { return 2 }"
	assert.NotEqual(t, f.SourceHash, named(file(first, user, changed))["a.js#f"].SourceHash)
	assert.NotEqual(t, f.SourceHash, named(file(first, user))["a.js#f"].SourceHash)
}

func TestASymbolsHashChangesOnlyWithItsOwnText(t *testing.T) {
	build := func(fText, outside string) map[string]symbols.Symbol {
		f := fn("f")
		f.Text = fText
		return named(jssymbols.File{Name: "a.js", Decls: []jssymbols.Decl{f, fn("g")},
			Outside: jssymbols.Outside{Text: outside}})
	}
	before, after := build("abc", "go()"), build("abd", "go()")

	// The first 16 hex digits of the SHA-256 of "abc".
	assert.Equal(t, "ba7816bf8f01cfea", before["a.js#f"].SourceHash)
	assert.NotEqual(t, before["a.js#f"].SourceHash, after["a.js#f"].SourceHash)
	assert.Equal(t, before["a.js#g"], after["a.js#g"])
	assert.Equal(t, before["a.js"], after["a.js"])
	assert.NotEqual(t, before["a.js"].SourceHash, build("abc", "stop()")["a.js"].SourceHash)
}

func TestBuildsTableParses(t *testing.T) {
	long := jssymbols.Decl{Name: "f", Kind: "function", Signature: "function f(a,\n\tb = '\u007f<&>\U0001F600')", Text: "x",
		Uses: []jssymbols.Ref{{File: "a.js", Name: "f"}}}
	var out bytes.Buffer
	require.NoError(t, jssymbols.Build([]jssymbols.File{{
		Name: "a.js", Decls: []jssymbols.Decl{long, long},
		Outside: jssymbols.Outside{Text: "f()", Uses: []jssymbols.Ref{{File: "a.js", Name: "f"}}},
	}}).Write(&out))

	table, diags := symbols.Parse("table.json", out.Bytes())
	require.Empty(t, diags, strings.TrimSpace(out.String()))
	assert.Len(t, table.Symbols, 2)
}
