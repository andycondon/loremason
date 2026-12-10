package layout

import (
	"bufio"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// goFile is one Go file of the module.
type goFile struct {
	Pkg     string   // module-relative folder, such as internal/index
	Name    string   // file name, such as index_test.go
	Test    bool     // a _test.go file
	Imports []string // module-relative for the module's own packages, else as written
}

// modulePath reads the module line of root's go.mod.
func modulePath(root string) (string, error) {
	f, err := os.Open(filepath.Join(root, "go.mod"))
	if err != nil {
		return "", err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(sc.Text()), "module "); ok {
			return strings.Trim(strings.TrimSpace(rest), `"`), nil
		}
	}
	if err := sc.Err(); err != nil {
		return "", err
	}
	return "", fmt.Errorf("%s: no module line", filepath.Join(root, "go.mod"))
}

// readModule returns every Go file under root, skipping testdata, vendor and
// folders starting with . or _; root holds go.mod, whose module line makes
// the module's own imports module-relative.
func readModule(root string) ([]goFile, error) {
	mod, err := modulePath(root)
	if err != nil {
		return nil, err
	}
	var files []goFile
	fset := token.NewFileSet()
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			n := d.Name()
			if p != root && (n == "testdata" || n == "vendor" || strings.HasPrefix(n, ".") || strings.HasPrefix(n, "_")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") {
			return nil
		}
		f, err := parser.ParseFile(fset, p, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, filepath.Dir(p))
		if err != nil {
			return err
		}
		g := goFile{Pkg: filepath.ToSlash(rel), Name: d.Name(), Test: strings.HasSuffix(d.Name(), "_test.go")}
		for _, imp := range f.Imports {
			ip, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				return err
			}
			if ip == mod {
				ip = "."
			} else if rest, ok := strings.CutPrefix(ip, mod+"/"); ok {
				ip = rest
			}
			g.Imports = append(g.Imports, ip)
		}
		files = append(files, g)
		return nil
	})
	return files, err
}

// breach is one import the rules forbid.
type breach struct{ Pkg, File, Import string }

// String is "internal/index (index_test.go) imports internal/issuecache".
func (b breach) String() string {
	return fmt.Sprintf("%s (%s) imports %s", b.Pkg, b.File, b.Import)
}

// trackerRoots are the folders that hold tracker code.
var trackerRoots = []string{"internal/tracker", "internal/issuecache", "internal/issues"}

// trackerCode reports whether pkg is internal/tracker, internal/issuecache
// or internal/issues, or a folder below one, by whole path segments (so
// internal/trackerx isn't).
func trackerCode(pkg string) bool {
	for _, r := range trackerRoots {
		if pkg == r || strings.HasPrefix(pkg, r+"/") {
			return true
		}
	}
	return false
}

// mayImportTracker reports whether f may import tracker code: f is in
// cmd/mason, or f is in tracker code. Test files included.
func mayImportTracker(f goFile) bool {
	return f.Pkg == "cmd/mason" || trackerCode(f.Pkg)
}

// importBreaches returns every import of tracker code by a file that may
// not, in path order.
func importBreaches(files []goFile) []breach {
	var out []breach
	for _, f := range files {
		if mayImportTracker(f) {
			continue
		}
		for _, imp := range f.Imports {
			if trackerCode(imp) {
				out = append(out, breach{f.Pkg, f.Name, imp})
			}
		}
	}
	slices.SortFunc(out, func(a, b breach) int {
		if c := strings.Compare(a.Pkg, b.Pkg); c != 0 {
			return c
		}
		if c := strings.Compare(a.File, b.File); c != 0 {
			return c
		}
		return strings.Compare(a.Import, b.Import)
	})
	return out
}

// moduleRoot walks up from the working folder to the folder holding go.mod.
func moduleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("no go.mod above the working folder")
		}
		dir = parent
	}
}

func TestImportRules(t *testing.T) {
	files, err := readModule(moduleRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range importBreaches(files) {
		t.Errorf("%s; only cmd/mason and tracker code may import tracker code", b)
	}
	seen := false
	for _, f := range files {
		if f.Pkg == "cmd/mason" && f.Test && slices.ContainsFunc(f.Imports, trackerCode) {
			seen = true
		}
	}
	if !seen {
		t.Error("read no cmd/mason test file importing tracker code; the walk is missing files")
	}
}

func TestImportRulesReadAFixture(t *testing.T) {
	files, err := readModule("testdata/breach")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"internal/index (index.go) imports internal/issues",
		"internal/index (index_test.go) imports internal/issues",
	}
	var got []string
	for _, b := range importBreaches(files) {
		got = append(got, b.String())
	}
	if !slices.Equal(got, want) {
		t.Errorf("breaches = %q, want %q", got, want)
	}
}

func TestImportRulesCatchABreach(t *testing.T) {
	tests := []struct {
		name string
		file goFile
		want []string
	}{
		{"core file imports the cache", goFile{"internal/index", "index.go", false, []string{"internal/issuecache"}},
			[]string{"internal/index (index.go) imports internal/issuecache"}},
		{"core test imports a cache helper", goFile{"internal/index", "index_test.go", true, []string{"internal/issuecache/cachetest"}},
			[]string{"internal/index (index_test.go) imports internal/issuecache/cachetest"}},
		{"mason command test", goFile{"cmd/mason", "main_test.go", true, []string{"internal/issuecache"}}, nil},
		{"issues test", goFile{"internal/issues", "issues_test.go", true, []string{"internal/issuecache"}}, nil},
		{"tracker test helper", goFile{"internal/tracker/trackertest", "fake.go", false, []string{"internal/tracker"}}, nil},
		{"core file imports a lookalike", goFile{"internal/index", "index.go", false, []string{"internal/trackerx"}}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, b := range importBreaches([]goFile{tt.file}) {
				got = append(got, b.String())
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("breaches = %q, want %q", got, tt.want)
			}
		})
	}
	if trackerCode("internal/trackerx") {
		t.Error("internal/trackerx is not tracker code")
	}
}

// nameAllowed lists the declared names the rule lets stand, by package: the
// issues: config section moves out with the provider.
var nameAllowed = map[string][]string{
	"internal/workspace": {"Issues", "IssuesConfig"},
}

var trackerName = regexp.MustCompile(`(?i)issue|promot`)

// declared calls add for every identifier in a declaring position in f.
func declared(f *ast.File, add func(*ast.Ident)) {
	idents := func(fl *ast.FieldList) {
		if fl == nil {
			return
		}
		for _, fld := range fl.List {
			for _, n := range fld.Names {
				add(n)
			}
		}
	}
	add(f.Name)
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.ImportSpec:
			if n.Name != nil {
				add(n.Name)
			}
		case *ast.FuncDecl:
			add(n.Name)
			idents(n.Recv)
			if n.Recv != nil {
				for _, fld := range n.Recv.List {
					t := fld.Type
					if star, ok := t.(*ast.StarExpr); ok {
						t = star.X
					}
					switch t := t.(type) {
					case *ast.IndexExpr:
						if id, ok := t.Index.(*ast.Ident); ok {
							add(id)
						}
					case *ast.IndexListExpr:
						for _, e := range t.Indices {
							if id, ok := e.(*ast.Ident); ok {
								add(id)
							}
						}
					}
				}
			}
		case *ast.FuncType:
			idents(n.TypeParams)
			idents(n.Params)
			idents(n.Results)
		case *ast.TypeSpec:
			add(n.Name)
			idents(n.TypeParams)
		case *ast.StructType:
			idents(n.Fields)
		case *ast.InterfaceType:
			idents(n.Methods)
		case *ast.ValueSpec:
			for _, id := range n.Names {
				add(id)
			}
		case *ast.AssignStmt:
			if n.Tok == token.DEFINE {
				for _, l := range n.Lhs {
					if id, ok := l.(*ast.Ident); ok {
						add(id)
					}
				}
			}
		case *ast.RangeStmt:
			if n.Tok == token.DEFINE {
				for _, e := range []ast.Expr{n.Key, n.Value} {
					if id, ok := e.(*ast.Ident); ok {
						add(id)
					}
				}
			}
		case *ast.LabeledStmt:
			add(n.Label)
		}
		return true
	})
}

func TestDeclaredFindsReceiverTypeParams(t *testing.T) {
	src := `package p
type box[T any] struct{}
type pair[K, V any] struct{}
func (b *box[IssueT]) get() IssueT { var z IssueT; return z }
func (b box[PromotedT]) put() {}
func (p *pair[KeyT, IssuesT]) both() {}
`
	f, err := parser.ParseFile(token.NewFileSet(), "p.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	declared(f, func(id *ast.Ident) {
		if trackerName.MatchString(id.Name) {
			got = append(got, id.Name)
		}
	})
	want := []string{"IssueT", "PromotedT", "IssuesT"}
	for _, w := range want {
		if !slices.Contains(got, w) {
			t.Errorf("declared missed %s; found %q", w, got)
		}
	}
}

func TestCoreNamesAreGeneral(t *testing.T) {
	root := moduleRoot(t)
	files, err := readModule(root)
	if err != nil {
		t.Fatal(err)
	}
	read := 0
	fset := token.NewFileSet()
	for _, g := range files {
		if g.Test || g.Pkg == "cmd/mason" || trackerCode(g.Pkg) {
			continue
		}
		p := filepath.Join(root, filepath.FromSlash(path.Join(g.Pkg, g.Name)))
		f, err := parser.ParseFile(fset, p, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		read++
		declared(f, func(id *ast.Ident) {
			if id.Name == "_" || !trackerName.MatchString(id.Name) || slices.Contains(nameAllowed[g.Pkg], id.Name) {
				return
			}
			t.Errorf("%s:%d: %s declares %s; the core's names are general", path.Join(g.Pkg, g.Name), fset.Position(id.Pos()).Line, g.Pkg, id.Name)
		})
	}
	if read == 0 {
		t.Error("read no core files; the walk is missing files")
	}
}
