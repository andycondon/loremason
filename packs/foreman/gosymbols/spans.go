package gosymbols

import (
	"go/ast"
	"go/parser"
	"go/token"

	"github.com/andycondon/loremason/internal/symbols"
)

// Spans returns the named places of the text of one Go file, in file order:
// each func, method (including interface methods), type, var and const
// declared at package level. It only parses the text, so no package is loaded
// and no type checked. A text with a syntax error gives the places the parser
// could read.
//
// A span's name is the one Build's table gives, without the package path;
// init is a place too, and a blank name isn't one. It takes up the lines of its
// declaration with the doc comment on it, as they are in the text, whatever a
// //line comment says. In a group in parentheses each spec is a place of its
// own, and the group isn't one.
func Spans(text string) []symbols.Span {
	fset := token.NewFileSet()
	// The file holds what could be read, so the syntax errors are of no use.
	file, _ := parser.ParseFile(fset, "", text, parser.ParseComments|parser.SkipObjectResolution|parser.AllErrors)
	if file == nil {
		return nil
	}

	var out []symbols.Span
	line := func(p token.Pos) int { return fset.PositionFor(p, false).Line }
	add := func(name *ast.Ident, prefix string, doc *ast.CommentGroup, from, end token.Pos) {
		if name.Name == "_" {
			return
		}
		if doc != nil {
			from = doc.Pos()
		}
		first := line(from)
		// end is just past the declaration's last character.
		out = append(out, symbols.Span{Name: prefix + name.Name, First: first, Last: max(first, line(end-1))})
	}

	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			prefix := ""
			if d.Recv != nil {
				recv := recvTypeName(d.Recv)
				if recv == "" {
					continue
				}
				prefix = recv + "."
			}
			add(d.Name, prefix, d.Doc, d.Pos(), d.End())
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				// Without parentheses the doc comment and the keyword are the
				// declaration's, not the spec's.
				from, doc := d.Pos(), d.Doc
				grouped := d.Lparen.IsValid()
				switch s := spec.(type) {
				case *ast.TypeSpec:
					if grouped {
						from, doc = s.Pos(), s.Doc
					}
					add(s.Name, "", doc, from, s.End())
					it, ok := s.Type.(*ast.InterfaceType)
					if !ok || s.Name.Name == "_" {
						continue
					}
					for _, field := range it.Methods.List {
						if _, ok := field.Type.(*ast.FuncType); !ok {
							continue
						}
						for _, id := range field.Names {
							add(id, s.Name.Name+".", field.Doc, field.Pos(), field.End())
						}
					}
				case *ast.ValueSpec:
					if grouped {
						from, doc = s.Pos(), s.Doc
					}
					for _, id := range s.Names {
						add(id, "", doc, from, s.End())
					}
				}
			}
		}
	}
	return out
}

// recvTypeName returns the name of the receiver type as written, without a
// pointer and without type parameters, or "" when there is none to read.
func recvTypeName(recv *ast.FieldList) string {
	if len(recv.List) == 0 {
		return ""
	}
	expr := recv.List[0].Type
	for {
		switch e := expr.(type) {
		case *ast.ParenExpr:
			expr = e.X
		case *ast.StarExpr:
			expr = e.X
		case *ast.IndexExpr:
			expr = e.X
		case *ast.IndexListExpr:
			expr = e.X
		case *ast.Ident:
			return e.Name
		default:
			return ""
		}
	}
}
