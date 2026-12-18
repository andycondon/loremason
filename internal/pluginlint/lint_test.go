package pluginlint

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/diag"
)

// ---- Kind ----

func TestKindString(t *testing.T) {
	for k, want := range map[Kind]string{Resolution: "resolution", Naming: "naming", Kind(0): "unknown"} {
		if got := k.String(); got != want {
			t.Errorf("Kind(%d).String() = %q, want %q", k, got, want)
		}
	}
}

// ---- checks ----

func TestEveryCheckHasAKind(t *testing.T) {
	if len(checks) == 0 {
		t.Fatal("no checks")
	}
	codeRe := regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)
	seen := map[Code]bool{}
	for _, c := range checks {
		if c.Kind != Resolution && c.Kind != Naming {
			t.Errorf("check %q has kind %v", c.Code, c.Kind)
		}
		if !codeRe.MatchString(string(c.Code)) {
			t.Errorf("check code %q is not lower-case words joined by hyphens", c.Code)
		}
		if seen[c.Code] {
			t.Errorf("two checks share the code %q", c.Code)
		}
		seen[c.Code] = true
		if c.run == nil {
			t.Errorf("check %q has no run", c.Code)
		}
	}
}

func TestTableChecksAreResolutionChecks(t *testing.T) {
	for _, code := range []Code{CodeTableNotFound, CodeTableOmits, CodeTableUnshipped} {
		found := false
		for _, c := range checks {
			if c.Code == code {
				found = true
				if c.Kind != Resolution {
					t.Errorf("%s kind = %v, want resolution", code, c.Kind)
				}
			}
		}
		if !found {
			t.Errorf("%s is not in checks", code)
		}
	}
}

// ---- Lint ----

func TestLintSetsCodesAndSorts(t *testing.T) {
	old := checks
	t.Cleanup(func() { checks = old })
	checks = []Check{
		{Code: "second", Kind: Resolution, run: func(Input) []Problem {
			return []Problem{problemAt("b.md", 2, "x"), problemAt("a.md", 9, "y")}
		}},
		{Code: "first", Kind: Naming, run: func(Input) []Problem {
			return []Problem{problemAt("b.md", 2, "z")}
		}},
	}
	want := []string{"a.md:9 second", "b.md:2 first", "b.md:2 second"}
	if got := places(Lint(Input{})); !reflect.DeepEqual(got, want) {
		t.Errorf("Lint = %v, want %v", got, want)
	}
	checks = nil
	if got := Lint(Input{}); len(got) != 0 {
		t.Errorf("Lint with no checks = %v, want none", got)
	}
}

// ---- Problem ----

func TestProblemString(t *testing.T) {
	p := Problem{Pos: diag.Pos{Path: "a/b.md", Line: 3}, Code: "c", Msg: "m"}
	if got, want := p.String(), "a/b.md:3: c: m"; got != want {
		t.Errorf("String = %q, want %q", got, want)
	}
}

// ---- the package names no repo ----

// repoNames are words that only name a repo mason lint might lint, or a
// folder in one, so that mason lint's code must not hold them. General words
// a repo's layout also uses are left out, since the code may well use them.
var repoNames = []struct{ pattern, why string }{
	{`\bloremason\b`, "the repo this code is in, which mason lint also lints"},
	{`\bforeman\b`, "a plugin one linted repo ships"},
	{`\bsparky\b`, "a plugin one linted repo ships"},
	{`\bcore\b`, "a group one linted repo's profile defines; groups mean nothing to mason lint"},
	{`\bpacks?\b`, "a group one linted repo's profile defines; groups mean nothing to mason lint"},
	{`plugins/`, "the folder one linted repo keeps its plugins in"},
}

// TestCodeNamesNoRepo checks that mason lint's code, this package and the
// command that wires it in, names no repo it might lint.
func TestCodeNamesNoRepo(t *testing.T) {
	var alts []string
	for _, n := range repoNames {
		alts = append(alts, n.pattern)
	}
	forbidden := regexp.MustCompile(`(?i)` + strings.Join(alts, "|"))
	fset := token.NewFileSet()
	names, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	names = append(names, filepath.Join("..", "..", "cmd", "mason", "lint.go"))
	parsed := 0
	check := func(pos token.Pos, text string) {
		if forbidden.MatchString(text) {
			t.Errorf("%s: %q names a repo", fset.Position(pos), text)
		}
	}
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		parsed++
		for _, g := range f.Comments {
			for _, c := range g.List {
				check(c.Pos(), c.Text)
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.ImportSpec:
				return false
			case *ast.BasicLit:
				if n.Kind == token.STRING {
					check(n.Pos(), n.Value)
				}
			case *ast.Ident:
				check(n.Pos(), n.Name)
			}
			return true
		})
	}
	if parsed == 0 {
		t.Fatal("no Go files parsed")
	}
	err = filepath.WalkDir(".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(p, ".go") {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if forbidden.Match(b) {
			t.Errorf("%s names a repo", p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
