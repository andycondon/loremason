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

// String is "internal/index (index_test.go) imports packs/foreman/issuecache".
func (b breach) String() string {
	return fmt.Sprintf("%s (%s) imports %s", b.Pkg, b.File, b.Import)
}

// compiledIn is the pack whose code mason compiles in: foreman, which holds
// the tracker code. Every folder of it is tracker code.
const compiledIn = "foreman"

// trackerCode reports whether pkg is tracker code: foreman's pack,
// packs/foreman and below, by whole path segments (so packs/foremanx isn't).
func trackerCode(pkg string) bool {
	return packOf(pkg) == compiledIn
}

// packSchema reports whether imp is the schema of pack p: packs/<p>/schema
// or a folder below it.
func packSchema(imp, p string) bool {
	root := "packs/" + p + "/schema"
	return imp == root || strings.HasPrefix(imp, root+"/")
}

// mayImportPack reports whether f may import imp, a folder of a pack: f is in
// that pack, or in cmd/<pack> (the pack's own binary), or f is in cmd/mason
// and imp is the pack's schema, which mason builds into its registry, or any
// folder of the pack mason compiles in (compiledIn), which mason wires in.
// Test files included. A core file never may; a file of another pack never
// may.
func mayImportPack(f goFile, imp string) bool {
	p := packOf(imp)
	if p == "" {
		return true
	}
	if packOf(f.Pkg) == p || f.Pkg == "cmd/"+p {
		return true
	}
	return f.Pkg == "cmd/mason" && (packSchema(imp, p) || p == compiledIn)
}

// schemaLeaks reports whether f is a non-test file of pack p's schema (or
// below it) that imports another folder of the pack. mason links the schema,
// so it must not reach the pack's code. Test files may.
func schemaLeaks(f goFile, imp string) bool {
	p := packOf(imp)
	return p != "" && !f.Test && packSchema(f.Pkg, p) && !packSchema(imp, p)
}

// sortBreaches puts out in path order.
func sortBreaches(out []breach) {
	slices.SortFunc(out, func(a, b breach) int {
		if c := strings.Compare(a.Pkg, b.Pkg); c != 0 {
			return c
		}
		if c := strings.Compare(a.File, b.File); c != 0 {
			return c
		}
		return strings.Compare(a.Import, b.Import)
	})
}

// packBreaches returns every import of a pack's code or schema by a file that
// may not, in path order. Tracker code is a pack's (compiledIn), so this is
// also every import of tracker code by a file that may not.
func packBreaches(files []goFile) []breach {
	var out []breach
	for _, f := range files {
		for _, imp := range f.Imports {
			if p := packOf(imp); p != "" && (!mayImportPack(f, imp) || schemaLeaks(f, imp)) {
				out = append(out, breach{f.Pkg, f.Name, imp})
			}
		}
	}
	sortBreaches(out)
	return out
}

// coreParseCalls returns every call of registry.Parse whose first argument
// is the core schema package's FS, in a non-test file outside
// internal/registry, a cmd/ folder and test support (TestSupport), as breaches
// naming the call. It reads the call's selectors through each file's import
// names with go/ast, not text.
func coreParseCalls(root string, files []goFile) ([]breach, error) {
	mod, err := modulePath(root)
	if err != nil {
		return nil, err
	}
	var out []breach
	fset := token.NewFileSet()
	for _, g := range files {
		if g.Test || g.Pkg == "internal/registry" || strings.HasPrefix(g.Pkg, "cmd/") || TestSupport(g.Pkg) {
			continue
		}
		if !slices.Contains(g.Imports, "internal/registry") || !slices.Contains(g.Imports, "schema") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(root, filepath.FromSlash(path.Join(g.Pkg, g.Name))), nil, 0)
		if err != nil {
			return nil, err
		}
		var regName, schemaName string
		for _, imp := range f.Imports {
			ip, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				return nil, err
			}
			name := ""
			switch ip {
			case mod + "/internal/registry":
				name = "registry"
			case mod + "/schema":
				name = "schema"
			default:
				continue
			}
			if imp.Name != nil {
				name = imp.Name.Name
			}
			if name == "_" || name == "." {
				continue
			}
			if ip == mod+"/schema" {
				schemaName = name
			} else {
				regName = name
			}
		}
		if regName == "" || schemaName == "" {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			fun, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || fun.Sel.Name != "Parse" {
				return true
			}
			if x, ok := fun.X.(*ast.Ident); !ok || x.Name != regName {
				return true
			}
			arg, ok := call.Args[0].(*ast.SelectorExpr)
			if !ok || arg.Sel.Name != "FS" {
				return true
			}
			if x, ok := arg.X.(*ast.Ident); ok && x.Name == schemaName {
				out = append(out, breach{g.Pkg, g.Name, "registry.Parse(schema.FS)"})
			}
			return true
		})
	}
	sortBreaches(out)
	return out, nil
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
	for _, b := range packBreaches(files) {
		if trackerCode(b.Import) {
			t.Errorf("%s; only foreman's own packages, cmd/mason, which wires them in, and cmd/foreman, foreman's own binary if it gets one, may import tracker code", b)
		} else {
			t.Errorf("%s; only the pack, its own cmd/ folder, and cmd/mason for the schema, may import a pack, and a pack's schema may not import the rest of its pack", b)
		}
	}
	seen, seenMason, seenWiring, seenSparky, seenPack := false, false, false, false, false
	for _, f := range files {
		if f.Pkg == "cmd/mason" && f.Test && slices.ContainsFunc(f.Imports, trackerCode) {
			seen = true
		}
		if f.Pkg == "cmd/mason" && slices.ContainsFunc(f.Imports, func(i string) bool { return packSchema(i, packOf(i)) }) {
			seenMason = true
		}
		if f.Pkg == "cmd/mason" && !f.Test && slices.ContainsFunc(f.Imports, func(i string) bool { return trackerCode(i) && !packSchema(i, compiledIn) }) {
			seenWiring = true
		}
		if f.Pkg == "cmd/sparky" && slices.ContainsFunc(f.Imports, func(i string) bool { return packOf(i) == "sparky" && !packSchema(i, "sparky") }) {
			seenSparky = true
		}
		if p := packOf(f.Pkg); p != "" && f.Test &&
			slices.ContainsFunc(f.Imports, func(i string) bool { return packOf(i) == p }) &&
			slices.ContainsFunc(f.Imports, func(i string) bool { return strings.HasPrefix(i, "internal/") }) {
			seenPack = true
		}
	}
	if !seen {
		t.Error("read no cmd/mason test file importing tracker code; the walk is missing files")
	}
	if !seenMason {
		t.Error("read no cmd/mason file importing a pack schema; the walk is missing files")
	}
	if !seenWiring {
		t.Error("read no cmd/mason source file wiring in foreman's code; the walk is missing files")
	}
	if !seenSparky {
		t.Error("read no cmd/sparky file importing pack code; the walk is missing files")
	}
	if !seenPack {
		t.Error("read no pack test file importing the core and its own pack; the walk is missing files")
	}
}

func TestImportRulesReadAFixture(t *testing.T) {
	files, err := readModule("testdata/breach")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"cmd/sparky (main.go) imports packs/foreman",
		"internal/index (index.go) imports packs/foreman",
		"internal/index (index_test.go) imports packs/foreman",
		"internal/index (tracker.go) imports packs/foreman/tracker",
		"internal/index (tracker_test.go) imports packs/foreman/tracker",
	}
	var got []string
	for _, b := range packBreaches(files) {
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
		{"core source imports foreman's package", goFile{"internal/index", "index.go", false, []string{"packs/foreman"}},
			[]string{"internal/index (index.go) imports packs/foreman"}},
		{"core test imports foreman's package", goFile{"internal/index", "index_test.go", true, []string{"packs/foreman"}},
			[]string{"internal/index (index_test.go) imports packs/foreman"}},
		{"core source imports tracker code directly", goFile{"internal/index", "index.go", false, []string{"packs/foreman/tracker"}},
			[]string{"internal/index (index.go) imports packs/foreman/tracker"}},
		{"core test imports tracker code directly", goFile{"internal/index", "index_test.go", true, []string{"packs/foreman/tracker"}},
			[]string{"internal/index (index_test.go) imports packs/foreman/tracker"}},
		{"core file imports the cache", goFile{"internal/index", "index.go", false, []string{"packs/foreman/issuecache"}},
			[]string{"internal/index (index.go) imports packs/foreman/issuecache"}},
		{"core test imports a cache helper", goFile{"internal/index", "index_test.go", true, []string{"packs/foreman/issuecache/cachetest"}},
			[]string{"internal/index (index_test.go) imports packs/foreman/issuecache/cachetest"}},
		{"mason command wires in foreman's package", goFile{"cmd/mason", "main.go", false, []string{"packs/foreman", "packs/foreman/tracker/github"}}, nil},
		{"mason command test", goFile{"cmd/mason", "main_test.go", true, []string{"packs/foreman/issuecache"}}, nil},
		{"issues test", goFile{"packs/foreman/issues", "issues_test.go", true, []string{"packs/foreman/issuecache"}}, nil},
		{"tracker test helper", goFile{"packs/foreman/tracker/trackertest", "fake.go", false, []string{"packs/foreman/tracker"}}, nil},
		{"foreman's own binary imports tracker code", goFile{"cmd/foreman", "main.go", false, []string{"packs/foreman", "packs/foreman/tracker"}}, nil},
		{"foreman's own binary imports sparky's code", goFile{"cmd/foreman", "main.go", false, []string{"packs/sparky/margin"}},
			[]string{"cmd/foreman (main.go) imports packs/sparky/margin"}},
		{"sparky command source imports tracker code", goFile{"cmd/sparky", "main.go", false, []string{"packs/foreman/tracker"}},
			[]string{"cmd/sparky (main.go) imports packs/foreman/tracker"}},
		{"sparky command test imports a cache helper", goFile{"cmd/sparky", "main_test.go", true, []string{"packs/foreman/issuecache/cachetest"}},
			[]string{"cmd/sparky (main_test.go) imports packs/foreman/issuecache/cachetest"}},
		{"sparky's pack imports foreman's package", goFile{"packs/sparky/margin", "check.go", false, []string{"packs/foreman"}},
			[]string{"packs/sparky/margin (check.go) imports packs/foreman"}},
		{"core file imports a lookalike", goFile{"internal/index", "index.go", false, []string{"internal/foreman"}}, nil},
		{"core file imports the old tracker folder", goFile{"internal/index", "index.go", false, []string{"internal/tracker"}}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, b := range packBreaches([]goFile{tt.file}) {
				got = append(got, b.String())
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("breaches = %q, want %q", got, tt.want)
			}
		})
	}
	for _, pkg := range []string{"packs/foremanx", "internal/foreman", "packs"} {
		if trackerCode(pkg) {
			t.Errorf("%s is not tracker code", pkg)
		}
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

func TestPackImportRulesCatchABreach(t *testing.T) {
	code, schema := "packs/a/code", "packs/a/schema"
	tests := []struct {
		name string
		file goFile
		want []string
	}{
		{"core source imports pack code", goFile{"internal/index", "index.go", false, []string{code}},
			[]string{"internal/index (index.go) imports packs/a/code"}},
		{"core source imports pack schema", goFile{"internal/index", "index.go", false, []string{schema}},
			[]string{"internal/index (index.go) imports packs/a/schema"}},
		{"core test imports pack code", goFile{"internal/index", "index_test.go", true, []string{code}},
			[]string{"internal/index (index_test.go) imports packs/a/code"}},
		{"core test imports pack schema", goFile{"internal/index", "index_test.go", true, []string{schema}},
			[]string{"internal/index (index_test.go) imports packs/a/schema"}},
		{"other pack source imports pack code", goFile{"packs/b", "b.go", false, []string{code}},
			[]string{"packs/b (b.go) imports packs/a/code"}},
		{"other pack source imports pack schema", goFile{"packs/b", "b.go", false, []string{schema}},
			[]string{"packs/b (b.go) imports packs/a/schema"}},
		{"other pack test imports pack code", goFile{"packs/b", "b_test.go", true, []string{code}},
			[]string{"packs/b (b_test.go) imports packs/a/code"}},
		{"other pack test imports pack schema", goFile{"packs/b", "b_test.go", true, []string{schema}},
			[]string{"packs/b (b_test.go) imports packs/a/schema"}},
		{"lookalike pack imports pack code", goFile{"packs/ab", "ab.go", false, []string{code}},
			[]string{"packs/ab (ab.go) imports packs/a/code"}},
		{"mason command imports pack schema", goFile{"cmd/mason", "main.go", false, []string{schema}}, nil},
		{"mason command test imports pack schema", goFile{"cmd/mason", "main_test.go", true, []string{schema}}, nil},
		{"mason command imports a lookalike of the schema", goFile{"cmd/mason", "main.go", false, []string{"packs/a/schemax"}},
			[]string{"cmd/mason (main.go) imports packs/a/schemax"}},
		{"lookalike command imports pack code", goFile{"cmd/ab", "main.go", false, []string{code}},
			[]string{"cmd/ab (main.go) imports packs/a/code"}},
		{"command below a pack command imports pack code", goFile{"cmd/a/sub", "main.go", false, []string{code}},
			[]string{"cmd/a/sub (main.go) imports packs/a/code"}},
		{"pack schema source imports pack code", goFile{"packs/a/schema/sub", "x.go", false, []string{code}},
			[]string{"packs/a/schema/sub (x.go) imports packs/a/code"}},
		{"pack schema test imports pack code", goFile{"packs/a/schema", "schema_test.go", true, []string{code}}, nil},
		{"pack schema source imports its own schema folder", goFile{"packs/a/schema", "x.go", false, []string{"packs/a/schema/sub"}}, nil},
		{"mason command imports pack code", goFile{"cmd/mason", "main.go", false, []string{code}},
			[]string{"cmd/mason (main.go) imports packs/a/code"}},
		{"mason command test imports pack code", goFile{"cmd/mason", "main_test.go", true, []string{code}},
			[]string{"cmd/mason (main_test.go) imports packs/a/code"}},
		{"pack command imports its code and schema", goFile{"cmd/a", "main.go", false, []string{code, schema}}, nil},
		{"pack command test imports its code and schema", goFile{"cmd/a", "main_test.go", true, []string{code, schema}}, nil},
		{"pack command imports another pack's schema", goFile{"cmd/b", "main.go", false, []string{schema}},
			[]string{"cmd/b (main.go) imports packs/a/schema"}},
		{"pack command imports another pack's code", goFile{"cmd/b", "main.go", false, []string{code}},
			[]string{"cmd/b (main.go) imports packs/a/code"}},
		{"pack command test imports another pack's code", goFile{"cmd/b", "main_test.go", true, []string{code}},
			[]string{"cmd/b (main_test.go) imports packs/a/code"}},
		{"pack test imports the core and its schema", goFile{"packs/a/code", "code_test.go", true, []string{"internal/graph", schema}}, nil},
		{"pack test support imports pack code", goFile{"packs/a/atest", "atest.go", false, []string{code}}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, b := range packBreaches([]goFile{tt.file}) {
				got = append(got, b.String())
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("breaches = %q, want %q", got, tt.want)
			}
		})
	}
	for pkg, want := range map[string]string{
		"packs/a": "a", "packs/a/code": "a", "packs/ab/x": "ab",
		"packs": "", "packsx/a": "", "internal/packs/a": "",
	} {
		if got := packOf(pkg); got != want {
			t.Errorf("packOf(%q) = %q, want %q", pkg, got, want)
		}
	}
}

func TestPackImportRulesReadAFixture(t *testing.T) {
	files, err := readModule("testdata/packs")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"cmd/mason (mason.go) imports packs/a/code",
		"cmd/mason (mason_test.go) imports packs/a/code",
		"internal/core (core.go) imports packs/a/code",
		"internal/core (core_test.go) imports packs/a/schema",
		"packs/b (b.go) imports packs/a/code",
		"packs/b (b_test.go) imports packs/a/schema",
	}
	var got []string
	for _, b := range packBreaches(files) {
		got = append(got, b.String())
	}
	if !slices.Equal(got, want) {
		t.Errorf("breaches = %q, want %q", got, want)
	}
}

func TestOnlyCommandsBuildTheTypes(t *testing.T) {
	root := moduleRoot(t)
	files, err := readModule(root)
	if err != nil {
		t.Fatal(err)
	}
	calls, err := coreParseCalls(root, files)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range calls {
		t.Errorf("%s (%s) calls %s; only a cmd/ folder builds the types from the core schema, and a core test takes coretypes.Registry()", b.Pkg, b.File, b.Import)
	}

	files, err = readModule("testdata/packs")
	if err != nil {
		t.Fatal(err)
	}
	got, err := coreParseCalls("testdata/packs", files)
	if err != nil {
		t.Fatal(err)
	}
	const call = "registry.Parse(schema.FS)"
	want := []breach{{"internal/alias", "alias.go", call}, {"internal/core", "types.go", call}, {"packs/a/code", "types.go", call}}
	if !slices.Equal(got, want) {
		t.Errorf("calls = %v, want %v", got, want)
	}
}

func TestTestSupport(t *testing.T) {
	for pkg, want := range map[string]bool{
		"internal/testws":                    true,
		"internal/testws/coretypes":          true,
		"packs/foreman/issuecache/cachetest": true,
		"packs/a/atest":                      true,
		"packs/sparky/sparkytest":            true,
		"packs/foreman/issuecache":           false,
		"packs/a/code":                       false,
		"packs/a/btest":                      false,
		"internal/testwsx":                   false,
		"packs":                              false,
	} {
		if got := TestSupport(pkg); got != want {
			t.Errorf("TestSupport(%q) = %v, want %v", pkg, got, want)
		}
	}
}
