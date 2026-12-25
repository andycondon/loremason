//go:build slow

package tsread_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/internal/slowtest"
	"github.com/andycondon/loremason/packs/foreman/jssymbols"
	"github.com/andycondon/loremason/packs/foreman/jssymbols/tsread"
)

// No test here is parallel: slowtest.TypeScript sets the PATH.

func read(t *testing.T, sources ...jssymbols.Source) []jssymbols.File {
	t.Helper()
	slowtest.TypeScript(t)
	files, err := tsread.Read(context.Background(), sources)
	require.NoError(t, err)
	require.Len(t, files, len(sources))
	return files
}

// used says what each declaration of f uses, and its outside code under "",
// each Ref as file#name, once.
func used(f jssymbols.File) map[string][]string {
	out := map[string][]string{}
	add := func(by string, refs []jssymbols.Ref) {
		seen := map[jssymbols.Ref]bool{}
		for _, r := range refs {
			if !seen[r] {
				seen[r] = true
				out[by] = append(out[by], r.File+"#"+r.Name)
			}
		}
	}
	add("", f.Outside.Uses)
	for _, d := range f.Decls {
		add(d.Name, d.Uses)
	}
	return out
}

func TestReadSaysWhatEachDeclarationUses(t *testing.T) {
	files := read(t,
		jssymbols.Source{Name: "a.js", Text: `import main, {far as near} from './lib/b.mjs';
import * as ns from './lib/b.mjs';
export function helper() {}
export const limit = 3;
function call() { return helper(); }
function shorthand() { return {helper}; }
function shadowed(helper) { const limit = 1; return helper(limit); }
function again(n) { return again(n - 1); }
function imported() { near(); main(); return ns.other; }
export {call};
export default call;
call(limit);
`},
		jssymbols.Source{Name: "lib/b.mjs", Text: `export function far() {}
export function other() {}
export default function () {}
function helper() {}
helper();
`},
		jssymbols.Source{Name: "c.js", Text: "function helper() {}\nfunction own() { helper(); }\n"},
		jssymbols.Source{Name: "d.js", Text: "function helper() {}\nfunction mine() { helper(); }\n"},
	)

	assert.Equal(t, map[string][]string{
		"":          {"a.js#call", "a.js#limit"},
		"call":      {"a.js#helper"},
		"shorthand": {"a.js#helper"},
		"again":     {"a.js#again"},
		"imported":  {"lib/b.mjs#far", "lib/b.mjs#default", "lib/b.mjs#other"},
	}, used(files[0]))
	assert.Equal(t, map[string][]string{"": {"lib/b.mjs#helper"}}, used(files[1]))
	assert.Equal(t, map[string][]string{"own": {"c.js#helper"}}, used(files[2]))
	assert.Equal(t, map[string][]string{"mine": {"d.js#helper"}}, used(files[3]))
}

func TestReadFindsAUseAtTheEndOfALongChain(t *testing.T) {
	chain := strings.Repeat("'a' + ", 2999) + "last()"
	files := read(t,
		jssymbols.Source{Name: "long.js", Text: "function last() {}\nfunction chain() { return " + chain + "; }\n"},
		jssymbols.Source{Name: "small.js", Text: "function one() {}\n"},
	)

	assert.Equal(t, map[string][]string{"chain": {"long.js#last"}}, used(files[0]))
	require.Len(t, files[1].Decls, 1)
}

func TestReadSaysWhatADestructuredNameUses(t *testing.T) {
	files := read(t,
		jssymbols.Source{Name: "a.js", Text: `import * as ns from './b.js';
function taken() { const {other, renamed: r} = ns; return r; }
function nested() { const {deep: {inner}} = ns; }
function reexported() { const {again} = ns; }
function left() { const {...rest} = ns; const [other] = ns; }
function unknown() { const {stray} = missing; return stray; }
const {own} = ns;
`},
		jssymbols.Source{Name: "b.js", Text: `export function other() {}
export function renamed() {}
export function rest() {}
export function own() {}
function inner() {}
export const deep = {inner};
export {far as again} from './c.js';
`},
		jssymbols.Source{Name: "c.js", Text: "export function far() {}\n"},
	)

	assert.Equal(t, map[string][]string{
		"taken":      {"b.js#other", "b.js#renamed"},
		"nested":     {"b.js#deep"},
		"reexported": {"c.js#far"},
		"own":        {"b.js#own"},
	}, used(files[0]))
}

func TestReadFollowsImportsToTheDeclaration(t *testing.T) {
	files := read(t,
		jssymbols.Source{Name: "a.js", Text: `import {plain} from './plain';
import {module} from './module';
import {folder} from './folder';
import {modules} from './modules';
import {x} from './again.js';
function bare() { plain(); }
function mjs() { module(); }
function indexJS() { folder(); }
function indexMJS() { modules(); }
function reexported() { x(); }
`},
		jssymbols.Source{Name: "plain.js", Text: "export function plain() {}\n"},
		jssymbols.Source{Name: "module.mjs", Text: "export function module() {}\n"},
		jssymbols.Source{Name: "folder/index.js", Text: "export function folder() {}\n"},
		jssymbols.Source{Name: "modules/index.mjs", Text: "export function modules() {}\n"},
		jssymbols.Source{Name: "again.js", Text: "export {far as x} from './far.js';\n"},
		jssymbols.Source{Name: "far.js", Text: "export function far() {}\n"},
	)

	assert.Equal(t, map[string][]string{
		"bare":       {"plain.js#plain"},
		"mjs":        {"module.mjs#module"},
		"indexJS":    {"folder/index.js#folder"},
		"indexMJS":   {"modules/index.mjs#modules"},
		"reexported": {"far.js#far"},
	}, used(files[0]))
}

func TestReadLeavesOutTextThatOnlyLooksLikeCode(t *testing.T) {
	files := read(t, jssymbols.Source{Name: "a.js", Text: "// function inComment() {}\n" +
		"/*\nfunction inBlockComment() {}\n*/\n" +
		"const text = `\nfunction inTemplate() {}\n`;\n"})

	require.Len(t, files[0].Decls, 1)
	assert.Equal(t, "text", files[0].Decls[0].Name)
	assert.Empty(t, files[0].Outside.Text)
}

func TestReadListsEachKindOfTopLevelDeclaration(t *testing.T) {
	files := read(t, jssymbols.Source{Name: "a.mjs", Text: `import x from 'y';
// Not part of the text.
export async function f(a, b = 2) { function inner() {} }
export class C extends x { method() {} }
export const one = 1, two = (a, {b}) => a;
let {p, q: [r]} = x;
var v = function (n) {};
export default function () {}
if (x) { const inBlock = 1; }
`})

	type decl struct{ Name, Kind, Signature, Text string }
	var got []decl
	for _, d := range files[0].Decls {
		got = append(got, decl{d.Name, d.Kind, d.Signature, d.Text})
	}
	assert.Equal(t, []decl{
		{"f", "function", "async function f(a, b = 2)", "export async function f(a, b = 2) { function inner() {} }"},
		{"C", "class", "class C extends x", "export class C extends x { method() {} }"},
		{"one", "const", "const one", "one = 1"},
		{"two", "const", "const two(a, {b})", "two = (a, {b}) => a"},
		{"p", "let", "let p", "{p, q: [r]} = x"},
		{"r", "let", "let r", "{p, q: [r]} = x"},
		{"v", "var", "var v(n)", "v = function (n) {}"},
		{"default", "function", "function ()", "export default function () {}"},
	}, got)
	assert.Equal(t, "import x from 'y';\nif (x) { const inBlock = 1; }", files[0].Outside.Text)
}

func TestReadSaysWhichLinesEachDeclarationTakesUp(t *testing.T) {
	files := read(t, jssymbols.Source{Name: "a.js", Text: `export function exported(a) {
  return a;
}

// Directly above,
/* both of them. */
function documented() {}

// Set apart.

function apart() {}
export class C {
  method() {}
}
// The first of two.
export const one = 1,
  two = 2;
const {
  p,
  q,
} = x;
const text = ` + "`a\u2028b`" + `;
function below() {}
` + "function crlf() {\r\n}\r\n"})

	got := map[string][2]int{}
	for _, d := range files[0].Decls {
		got[d.Name] = [2]int{d.First, d.Last}
	}
	assert.Equal(t, map[string][2]int{
		"exported":   {1, 3},
		"documented": {5, 7},
		"apart":      {11, 11},
		"C":          {12, 14},
		"one":        {15, 16},
		"two":        {17, 17},
		"p":          {18, 21},
		"q":          {18, 21},
		"text":       {22, 22},
		"below":      {23, 23},
		"crlf":       {24, 25},
	}, got)
}

func TestReadReadsTopLevelExportAwaitAndReturnAndSyntaxErrors(t *testing.T) {
	files := read(t,
		jssymbols.Source{Name: "flow.js", Text: `export const meta = {};
const got = await ask();
function ask() {}
if (!got) return null;
class Last {}
return got;
`},
		jssymbols.Source{Name: "broken.js", Text: "function kept() {}\nconst = ;\nfunction also( {\n"},
	)

	var names []string
	for _, d := range files[0].Decls {
		names = append(names, d.Name)
	}
	assert.Equal(t, []string{"meta", "got", "ask", "Last"}, names)
	assert.Equal(t, map[string][]string{"": {"flow.js#got"}, "got": {"flow.js#ask"}}, used(files[0]))
	require.NotEmpty(t, files[1].Decls)
	assert.Equal(t, "kept", files[1].Decls[0].Name)
}
