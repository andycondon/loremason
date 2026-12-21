package gosymbols_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/internal/symbols"
	"github.com/andycondon/loremason/packs/foreman/gosymbols"
)

func pkgOf(t *testing.T, src string) gosymbols.Package {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "p.go", src, parser.ParseComments)
	require.NoError(t, err)
	info := &types.Info{Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}}
	tp, err := (&types.Config{}).Check("p", fset, []*ast.File{f}, info)
	require.NoError(t, err)
	return gosymbols.Package{Path: "p", Fset: fset, Files: []*ast.File{f}, Types: tp, Info: info}
}

func build(t *testing.T, src string) map[string]symbols.Symbol {
	t.Helper()
	out := map[string]symbols.Symbol{}
	for _, s := range gosymbols.Build([]gosymbols.Package{pkgOf(t, src)}).Symbols {
		out[s.Name] = s
	}
	return out
}

func TestBuildGivesEachSymbolItsDetailsAndCallers(t *testing.T) {
	tbl := gosymbols.Build([]gosymbols.Package{pkgOf(t, `package p

func Run(n int) int { return step(n, n) }

func step(a, b int) int { return a + b }
`)})
	assert.Equal(t, "go", tbl.Language)
	require.Len(t, tbl.Symbols, 2)
	run, step := tbl.Symbols[0], tbl.Symbols[1]
	assert.Equal(t, "p.Run", run.Name)
	assert.Equal(t, "func", run.Kind)
	assert.Equal(t, "func Run(n int) int", run.Signature)
	assert.Regexp(t, `^[0-9a-f]{16}$`, run.SourceHash)
	assert.Empty(t, run.Callers)
	assert.Equal(t, "p.step", step.Name)
	assert.Equal(t, "func step(a int, b int) int", step.Signature)
	assert.Regexp(t, `^[0-9a-f]{16}$`, step.SourceHash)
	assert.Equal(t, []string{"p.Run"}, step.Callers)
}

func TestBuildNamesKindsAndCallers(t *testing.T) {
	const step = "func step(a, b int) int { return a + b }\n"
	cases := []struct {
		name    string
		src     string
		symbol  string
		kind    string
		callers []string
		absent  []string
	}{
		{"pointer receiver method", "package p\ntype T struct{}\nfunc (t *T) M() {}\nfunc F(t *T) { t.M() }\n",
			"p.T.M", "method", []string{"p.F"}, nil},
		{"generic receiver", "package p\ntype Box[T any] struct{ v T }\nfunc (b *Box[T]) Get() T { return b.v }\nfunc F(b *Box[int]) int { return b.Get() }\n",
			"p.Box.Get", "method", []string{"p.F"}, nil},
		{"interface method", "package p\ntype Stepper interface{ Step(n int) int }\nfunc F(s Stepper) int { return s.Step(1) }\n",
			"p.Stepper.Step", "method", []string{"p.F"}, nil},
		{"type", "package p\ntype T struct{}\n", "p.T", "type", nil, nil},
		{"var", "package p\nvar V = 1\n", "p.V", "var", nil, nil},
		{"const", "package p\nconst C = 1\n", "p.C", "const", nil, nil},
		{"func as value", "package p\n" + step + "func pick() func(int, int) int { return step }\n",
			"p.step", "func", []string{"p.pick"}, nil},
		{"var initialiser", "package p\n" + step + "var handler = step\n",
			"p.step", "func", []string{"p.handler"}, nil},
		{"blank and init", "package p\n" + step + "var _ = step\nfunc init() { step(1, 1) }\nfunc _() {}\n",
			"p.step", "func", nil, []string{"p._", "p.init"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := build(t, c.src)
			s, ok := got[c.symbol]
			require.True(t, ok, "missing %s in %v", c.symbol, got)
			assert.Equal(t, c.kind, s.Kind)
			assert.Equal(t, c.callers, s.Callers)
			for _, a := range c.absent {
				assert.NotContains(t, got, a)
			}
		})
	}
}

func TestBuildInterfaceMethodHashChangesWithItsParameters(t *testing.T) {
	a := build(t, "package p\ntype S interface{ Step(n int) int }\n")["p.S.Step"]
	b := build(t, "package p\ntype S interface{ Step(n, m int) int }\n")["p.S.Step"]
	assert.NotEqual(t, a.SourceHash, b.SourceHash)
}

func TestBuildSignatureChangesShowInTheDiff(t *testing.T) {
	v1 := `package p

func Run(n int) int {
	x := n
	y := step(n, n)
	return x + y
}

func step(a, b int) int { return a + b }
`
	v2 := `package p

func Run(n int, s string) int {
	x := n
	y := step(n, n)
	return x + y
}

func step(a, b int) int { return a + b }
`
	v3 := `package p

// Run runs.
func Run(n int) int {
	x := n
	y := step( n , n )
	return x + y // done
}

func step(a, b int) int { return a + b }
`
	build := func(src string) *symbols.Table { return gosymbols.Build([]gosymbols.Package{pkgOf(t, src)}) }
	d := build(v1).Compare(build(v2))
	require.Len(t, d.Changed, 1)
	assert.Equal(t, "p.Run", d.Changed[0].New.Name)
	assert.True(t, d.Changed[0].SignatureChanged())
	assert.True(t, build(v1).Compare(build(v3)).Empty())
}

func TestBuildHashIgnoresCommentsInsideATypeAndLineBreaks(t *testing.T) {
	base := "package p\ntype T struct {\n\tA int // old\n}\ntype I interface {\n\tM() int\n}\n"
	same := "package p\ntype T struct {\n\t// new doc\n\tA int // new\n}\ntype I interface {\n\t// M does.\n\tM() int\n}\n"
	changed := "package p\ntype T struct {\n\tA string // old\n}\ntype I interface {\n\tM() int\n}\n"
	build := func(src string) *symbols.Table { return gosymbols.Build([]gosymbols.Package{pkgOf(t, src)}) }
	assert.True(t, build(base).Compare(build(same)).Empty())
	d := build(base).Compare(build(changed))
	require.Len(t, d.Changed, 1)
	assert.Equal(t, "p.T", d.Changed[0].New.Name)
}

func TestBuildListsARecursiveFuncAmongItsOwnCallers(t *testing.T) {
	got := build(t, "package p\nfunc F(n int) int { if n == 0 { return 0 }; return F(n-1) }\n")
	assert.Equal(t, []string{"p.F"}, got["p.F"].Callers)
}
