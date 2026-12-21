// Package gosymbols is the go toolset's symbol producer, over type-checked
// packages. It loads nothing: goload loads the packages and passes them in.
package gosymbols

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"go/ast"
	"go/printer"
	"go/scanner"
	"go/token"
	"go/types"
	"sort"

	"github.com/andycondon/loremason/internal/symbols"
)

// Package is one type-checked package. Info holds Defs and Uses.
type Package struct {
	Path  string
	Fset  *token.FileSet
	Files []*ast.File
	Types *types.Package
	Info  *types.Info
}

// referrer is a declaration whose body or initialiser refers to funcs: the
// symbols it counts for, and the nodes to search.
type referrer struct {
	pkg   Package
	names []string
	nodes []ast.Node
}

// Build returns the symbol table of pkgs, its symbols sorted by name.
//
// Each package-level func, method (including interface methods), type, var
// and const is a symbol named <path>.<name>, or <path>.<type>.<name> for a
// method; a blank name and init are left out. Its signature is the type
// checker's description of the object, relative to its package. Its source
// hash is the first 16 hex digits of the SHA-256 of the Go tokens of its
// printed declaration, so comments (doc, trailing and inside a body),
// formatting and line breaks do not change it. Callers are static references
// from funcs, methods and package-level var initialisers, a recursive func
// among its own callers: a call through an interface names the
// interface's method, and a func taken as a value counts. Only funcs and
// methods have callers; a generic method is found through its origin.
//
// Build panics if a declaration can't be printed, which can't happen for
// the nodes it passes.
func Build(pkgs []Package) *symbols.Table {
	var syms []symbols.Symbol
	funcIdx := map[*types.Func]int{}
	var refs []referrer

	add := func(pkg Package, name, kind string, obj types.Object, node ast.Node) int {
		syms = append(syms, symbols.Symbol{
			Name:       name,
			Kind:       kind,
			Signature:  types.ObjectString(obj, types.RelativeTo(pkg.Types)),
			SourceHash: mustHash(pkg.Fset, node),
		})
		i := len(syms) - 1
		if f, ok := obj.(*types.Func); ok {
			funcIdx[f] = i
		}
		return i
	}

	for _, pkg := range pkgs {
		for _, file := range pkg.Files {
			for _, decl := range file.Decls {
				switch d := decl.(type) {
				case *ast.FuncDecl:
					if d.Name.Name == "_" || (d.Recv == nil && d.Name.Name == "init") {
						continue
					}
					obj := pkg.Info.Defs[d.Name]
					if obj == nil {
						continue
					}
					name, kind := pkg.Path+"."+d.Name.Name, "func"
					if d.Recv != nil {
						name, kind = pkg.Path+"."+recvName(obj)+"."+d.Name.Name, "method"
					}
					cp := *d
					cp.Doc = nil
					add(pkg, name, kind, obj, &cp)
					if d.Body != nil {
						refs = append(refs, referrer{pkg, []string{name}, []ast.Node{d.Body}})
					}
				case *ast.GenDecl:
					for _, spec := range d.Specs {
						switch s := spec.(type) {
						case *ast.TypeSpec:
							if s.Name.Name == "_" {
								continue
							}
							obj := pkg.Info.Defs[s.Name]
							if obj == nil {
								continue
							}
							cp := *s
							cp.Doc, cp.Comment = nil, nil
							add(pkg, pkg.Path+"."+s.Name.Name, "type", obj, &cp)
							if it, ok := s.Type.(*ast.InterfaceType); ok {
								addInterfaceMethods(pkg, s.Name.Name, it, add)
							}
						case *ast.ValueSpec:
							kind := "var"
							if d.Tok == token.CONST {
								kind = "const"
							}
							cp := *s
							cp.Doc, cp.Comment = nil, nil
							var names []string
							for _, id := range s.Names {
								if id.Name == "_" {
									names = append(names, "")
									continue
								}
								obj := pkg.Info.Defs[id]
								if obj == nil {
									names = append(names, "")
									continue
								}
								name := pkg.Path + "." + id.Name
								add(pkg, name, kind, obj, &cp)
								names = append(names, name)
							}
							if d.Tok == token.VAR {
								refs = append(refs, valueRefs(pkg, s, names)...)
							}
						}
					}
				}
			}
		}
	}

	callers := make([]map[string]bool, len(syms))
	for _, r := range refs {
		for _, n := range r.nodes {
			ast.Inspect(n, func(n ast.Node) bool {
				id, ok := n.(*ast.Ident)
				if !ok {
					return true
				}
				f, ok := r.pkg.Info.Uses[id].(*types.Func)
				if !ok {
					return true
				}
				i, ok := funcIdx[f.Origin()]
				if !ok {
					return true
				}
				if callers[i] == nil {
					callers[i] = map[string]bool{}
				}
				for _, name := range r.names {
					callers[i][name] = true
				}
				return true
			})
		}
	}
	for i, set := range callers {
		for name := range set {
			syms[i].Callers = append(syms[i].Callers, name)
		}
		sort.Strings(syms[i].Callers)
	}
	sort.SliceStable(syms, func(i, j int) bool { return syms[i].Name < syms[j].Name })
	return &symbols.Table{Language: "go", Symbols: syms}
}

// addInterfaceMethods adds each method of an interface type as a symbol.
func addInterfaceMethods(pkg Package, iface string, it *ast.InterfaceType,
	add func(Package, string, string, types.Object, ast.Node) int) {
	for _, field := range it.Methods.List {
		ft, ok := field.Type.(*ast.FuncType)
		if !ok {
			continue
		}
		for _, id := range field.Names {
			obj := pkg.Info.Defs[id]
			if obj == nil {
				continue
			}
			add(pkg, pkg.Path+"."+iface+"."+id.Name, "method", obj, &ast.FuncDecl{Name: id, Type: ft})
		}
	}
}

// valueRefs returns the referrers of a package-level var spec: each value
// counts for its own name, or for every name when one value feeds several.
func valueRefs(pkg Package, s *ast.ValueSpec, names []string) []referrer {
	var out []referrer
	switch {
	case len(s.Values) == len(s.Names):
		for i, v := range s.Values {
			if names[i] != "" {
				out = append(out, referrer{pkg, []string{names[i]}, []ast.Node{v}})
			}
		}
	case len(s.Values) == 1:
		var live []string
		for _, n := range names {
			if n != "" {
				live = append(live, n)
			}
		}
		if len(live) > 0 {
			out = append(out, referrer{pkg, live, []ast.Node{s.Values[0]}})
		}
	}
	return out
}

// recvName returns the name of a method's receiver type, without a pointer
// and without type parameters.
func recvName(obj types.Object) string {
	t := types.Unalias(obj.(*types.Func).Type().(*types.Signature).Recv().Type())
	if p, ok := t.(*types.Pointer); ok {
		t = types.Unalias(p.Elem())
	}
	return t.(*types.Named).Obj().Name()
}

func mustHash(fset *token.FileSet, node ast.Node) string {
	h, err := hashDecl(fset, node)
	if err != nil {
		panic(err)
	}
	return h
}

// hashDecl returns the first 16 hex digits of the SHA-256 of the tokens of
// node as printed. Comments are skipped, and so are line breaks: only the
// token kinds and their text count.
func hashDecl(fset *token.FileSet, node ast.Node) (string, error) {
	var buf bytes.Buffer
	if err := printer.Fprint(&buf, fset, node); err != nil {
		return "", err
	}
	src := buf.Bytes()
	var sc scanner.Scanner
	sc.Init(token.NewFileSet().AddFile("", -1, len(src)), src, nil, 0)
	h := sha256.New()
	for {
		_, tok, lit := sc.Scan()
		if tok == token.EOF {
			break
		}
		if tok == token.SEMICOLON {
			lit = "" // an explicit ; and a line break mean the same
		}
		fmt.Fprintf(h, "%d %s\n", tok, lit)
	}
	return hex.EncodeToString(h.Sum(nil))[:16], nil
}
