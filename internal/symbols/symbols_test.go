package symbols

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseReadsAWellFormedTable(t *testing.T) {
	tbl, ds := Parse("t.json", []byte(table(symF, symG)))
	require.Empty(t, ds)
	require.NotNil(t, tbl)
	assert.Equal(t, "go", tbl.Language)
	assert.Equal(t, []Symbol{
		{Name: "example.com/p.F", Kind: "func", Signature: "func F(x int) error", SourceHash: "sha256:aa11", Callers: []string{"example.com/p.G"}},
		{Name: "example.com/p.G", Kind: "func", Signature: "func G()", SourceHash: "sha256:bb22"},
	}, tbl.Symbols)
}

func TestParseNamesTheSymbolAndTheMissingField(t *testing.T) {
	fields := map[string]string{
		"name":        `{"kind": "func", "signature": "func G()", "source_hash": "h", "callers": []}`,
		"kind":        `{"name": "example.com/p.G", "signature": "func G()", "source_hash": "h", "callers": []}`,
		"signature":   `{"name": "example.com/p.G", "kind": "func", "source_hash": "h", "callers": []}`,
		"source_hash": `{"name": "example.com/p.G", "kind": "func", "signature": "func G()", "callers": []}`,
		"callers":     `{"name": "example.com/p.G", "kind": "func", "signature": "func G()", "source_hash": "h"}`,
	}
	for field, sym := range fields {
		t.Run(field, func(t *testing.T) {
			tbl, ds := Parse("t.json", []byte(table(symF, sym)))
			assert.Nil(t, tbl)
			require.Len(t, ds, 1)
			assert.Equal(t, "t.json", ds[0].Path)
			assert.Equal(t, 6, ds[0].Line)
			if field == "name" {
				assert.Equal(t, "symbols[1] has no name", ds[0].Msg)
				return
			}
			assert.Contains(t, ds[0].Msg, `"example.com/p.G"`)
			assert.Contains(t, ds[0].Msg, field)
		})
	}
}

func TestParseTakesEmptyTextAsAMissingField(t *testing.T) {
	for _, field := range []string{"name", "kind", "signature", "source_hash"} {
		t.Run(field, func(t *testing.T) {
			sym := map[string]string{"name": "example.com/p.G", "kind": "func", "signature": "func G()", "source_hash": "h"}
			sym[field] = ""
			text := fmt.Sprintf(`{"name": %q, "kind": %q, "signature": %q, "source_hash": %q, "callers": []}`,
				sym["name"], sym["kind"], sym["signature"], sym["source_hash"])
			tbl, ds := Parse("t.json", []byte(table(symF, text)))
			assert.Nil(t, tbl)
			require.Len(t, ds, 1)
			if field == "name" {
				assert.Equal(t, "symbols[1] has no name", ds[0].Msg)
				return
			}
			assert.Equal(t, fmt.Sprintf("symbol %q has no %s", "example.com/p.G", field), ds[0].Msg)
		})
	}
}

func TestParseTakesAnEmptyListOfCallers(t *testing.T) {
	tbl, ds := Parse("t.json", []byte(table(symG)))
	require.Empty(t, ds)
	assert.Empty(t, tbl.Symbols[0].Callers)
}

func TestParseRefusesWhatIsNotASymbolTable(t *testing.T) {
	cases := map[string]string{
		"not json":       `{"format": `,
		"a list":         `[1, 2]`,
		"record header":  "id: task_a\ntitle: A task\n",
		"other format":   `{"format": "other/1", "language": "go", "symbols": []}`,
		"trailing text":  table(symF) + " garbage",
		"trailing brace": table(symF) + "}",
		"second table":   table(symF) + "\n" + table(symG),
		"yaml after":     table(symF) + "\n---\nanything: [unclosed",
	}
	for name, text := range cases {
		t.Run(name, func(t *testing.T) {
			tbl, ds := Parse("t.json", []byte(text))
			assert.Nil(t, tbl)
			require.Len(t, ds, 1)
			assert.True(t, strings.HasPrefix(ds[0].Msg, "isn't a symbol table:"), ds[0].Msg)
		})
	}
}

func TestParseExplainsAnObjectTheReaderRefuses(t *testing.T) {
	cases := map[string]string{
		"astral escape": strings.Replace(table(symF), `"go"`, `"\ud83d\ude00"`, 1),
		"slash escape":  strings.Replace(table(symF), `"go"`, `"a\/b"`, 1),
	}
	for name, text := range cases {
		t.Run(name, func(t *testing.T) {
			tbl, ds := Parse("t.json", []byte(text))
			assert.Nil(t, tbl)
			require.Len(t, ds, 1)
			assert.Contains(t, ds[0].Msg, "isn't a symbol table: the reader refused it")
			assert.Contains(t, ds[0].Msg, "mason symbols --help")
		})
	}
}

func TestParseCallsAListNotAJSONObject(t *testing.T) {
	_, ds := Parse("t.json", []byte(`[1,2]`))
	require.Len(t, ds, 1)
	assert.Equal(t, "isn't a symbol table: it isn't a JSON object", ds[0].Msg)
}

func TestParseTakesATableForAnyLanguage(t *testing.T) {
	c := table(
		`{"name": "MAX", "kind": "macro", "signature": "#define MAX(a, b)", "source_hash": "h1", "callers": []}`,
		`{"name": "main", "kind": "function", "signature": "int main(int argc, char **argv)", "source_hash": "h2", "callers": ["MAX"]}`,
	)
	c = strings.Replace(c, `"go"`, `"c"`, 1)
	tbl, ds := Parse("t.c.json", []byte(c))
	require.Empty(t, ds)
	assert.Equal(t, "c", tbl.Language)
	assert.Len(t, tbl.Symbols, 2)
}

func TestParseReportsEachOtherProblem(t *testing.T) {
	cases := map[string]struct{ text, want string }{
		"no language": {
			strings.Replace(table(symF), "  \"language\": \"go\",\n", "", 1),
			"the table has no language"},
		"empty language": {
			strings.Replace(table(symF), `"language": "go"`, `"language": ""`, 1),
			"the table has no language"},
		"language not text": {
			strings.Replace(table(symF), `"language": "go"`, `"language": 3`, 1),
			"language must be text"},
		"no symbols field": {
			`{"format": "loremason-symbols/1", "language": "go"}`,
			"the table has no symbols list"},
		"misspelled top-level field": {
			strings.Replace(table(symF), `"language"`, `"langauge"`, 1),
			"did you mean `language`?"},
		"source_hash not text": {
			table(strings.Replace(symF, `"sha256:aa11"`, `7`, 1)),
			"has a source_hash that isn't text"},
		"symbols not a list": {
			`{"format": "loremason-symbols/1", "language": "go", "symbols": 3}`,
			"symbols must be a list"},
		"symbol not a mapping": {
			table(symF, `"x"`),
			"symbols[1] isn't a mapping of fields"},
		"callers not a list": {
			table(strings.Replace(symF, `["example.com/p.G"]`, `"x"`, 1)),
			"has callers that aren't a list"},
		"empty caller": {
			table(strings.Replace(symF, `["example.com/p.G"]`, `[""]`, 1)),
			"has a caller that isn't a name: callers[0]"},
		"unknown top-level field": {
			strings.Replace(table(symF), `"language"`, `"lang": 1, "language"`, 1),
			"the table has a field the format doesn't have: lang"},
		"misspelled field": {
			table(strings.Replace(symF, `"source_hash"`, `"source_hsh"`, 1)),
			"did you mean `source_hash`?"},
		"name twice": {
			table(symF, symF),
			"is in the table twice (also at line 5)"},
		"field twice": {
			table(strings.Replace(symF, `"kind": "func"`, `"kind": "func", "kind": "x"`, 1)),
			"kind"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			tbl, ds := Parse("t.json", []byte(c.text))
			assert.Nil(t, tbl)
			require.NotEmpty(t, ds)
			found := false
			for _, d := range ds {
				found = found || strings.Contains(d.Msg, c.want)
			}
			assert.True(t, found, "want %q in %v", c.want, ds)
		})
	}

	t.Run("unknown field with no hint", func(t *testing.T) {
		tbl, ds := Parse("t.json", []byte(table(strings.Replace(symF, `"source_hash"`, `"sig": "x", "source_hash"`, 1))))
		assert.Nil(t, tbl)
		require.Len(t, ds, 1)
		assert.Contains(t, ds[0].Msg, "has a field the format doesn't have: sig")
		assert.NotContains(t, ds[0].Msg, "did you mean")
	})
}

// ---- Write ----

func TestWriteGivesATableParseReads(t *testing.T) {
	t.Run("matches the layout byte for byte", func(t *testing.T) {
		tbl := Table{Language: "go", Symbols: []Symbol{
			{Name: "example.com/p.F", Kind: "func", Signature: "func F(x int) error", SourceHash: "sha256:aa11", Callers: []string{"example.com/p.G"}},
			{Name: "example.com/p.G", Kind: "func", Signature: "func G()", SourceHash: "sha256:bb22"},
		}}
		var buf bytes.Buffer
		require.NoError(t, tbl.Write(&buf))
		assert.Equal(t, table(symF, symG), buf.String())
	})

	t.Run("round trips awkward text", func(t *testing.T) {
		tbl := Table{Language: "go", Symbols: []Symbol{{
			Name: "example.com/p.F<&/>\U0001F600", Kind: "func",
			Signature: "func F(\n\tx int,\n) error", SourceHash: "sha256:cc33",
		}}}
		var buf bytes.Buffer
		require.NoError(t, tbl.Write(&buf))
		out := buf.String()
		got, ds := Parse("t.json", []byte(out))
		require.Empty(t, ds)
		assert.Equal(t, &tbl, got)
		assert.Contains(t, out, `"callers": []`)
		assert.Contains(t, out, "<&/>\U0001F600")
		assert.NotContains(t, out, `\/`)
		assert.NotContains(t, out, `\u003c`)
		assert.NotContains(t, out, `\ud83d`)
	})

	t.Run("an empty list", func(t *testing.T) {
		var buf bytes.Buffer
		require.NoError(t, (&Table{Language: "go"}).Write(&buf))
		assert.Contains(t, buf.String(), `"symbols": []`)
		got, ds := Parse("t.json", buf.Bytes())
		require.Empty(t, ds)
		assert.Equal(t, "go", got.Language)
	})
}

func TestOneLineJoinsLinesAndReplacesWhatAReaderRefuses(t *testing.T) {
	assert.Equal(t, "a b c d e", OneLine("  a\r\n\n\tb \nc\u007fd\ufffee\uffff\n"))
}
