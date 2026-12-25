package claims_test

import (
	"context"
	"errors"
	"maps"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/packs/foreman/claims"
	"github.com/andycondon/loremason/packs/foreman/jssymbols"
	"github.com/andycondon/loremason/packs/foreman/toolset"
)

const (
	dueGo = "package a\n\nfunc Run() {\n\tone()\n\ttwo()\n}\n\nfunc Stop() {}\n"
	dueMd = "# Top\n\n## Saving\n\nIt saves.\n"
)

// dueRepo is a repo with a page that says "It works." and these files.
func dueRepo(files map[string]string) map[string]string {
	all := map[string]string{"docs/page.md": "# Page\n\nIt works.\n"}
	maps.Copy(all, files)
	return all
}

func saveClaims(t *testing.T, files map[string]string, places ...claims.Place) claims.Saved {
	t.Helper()
	s, err := prove(t, files, claim(places...))
	require.NoError(t, err)
	return s
}

func dueJS(t *testing.T, files map[string]string, readJS claims.ReadJavaScript, saved ...claims.Saved) ([]claims.Doubtful, error) {
	t.Helper()
	repo := fstest.MapFS{}
	for name, text := range files {
		repo[name] = &fstest.MapFile{Data: []byte(text)}
	}
	shipped, err := toolset.Shipped()
	require.NoError(t, err)
	return claims.Due(t.Context(), saved, repo, shipped, readJS)
}

// due finds the doubtful claims in a repo of the given files. A JavaScript file
// read is a failure.
func due(t *testing.T, files map[string]string, saved ...claims.Saved) []claims.Doubtful {
	t.Helper()
	got, err := dueJS(t, files, func(context.Context, []jssymbols.Source) ([]jssymbols.File, error) {
		t.Error("JavaScript was read")
		return nil, nil
	}, saved...)
	require.NoError(t, err)
	return got
}

// why is the reasons of the one claim that is listed.
func why(t *testing.T, got []claims.Doubtful) []string {
	t.Helper()
	require.Len(t, got, 1)
	assert.Equal(t, "docs/page.md", got[0].Page)
	assert.Equal(t, "It works.", got[0].Claim.Text)
	return got[0].Why
}

func TestDueListsNothingWhenNothingHasChanged(t *testing.T) {
	files := dueRepo(map[string]string{"a.go": dueGo, "b.md": dueMd, "run.sh": "a\nb\n", "w.txt": "w\n"})
	saved := saveClaims(t, files,
		lines("a.go", 4, 5), lines("a.go", 1, 3), lines("a.go", 7, 8), lines("b.md", 5, 5), lines("run.sh", 2, 2),
		claims.Place{File: "w.txt", Whole: true})
	assert.Empty(t, due(t, files, saved))
}

func TestDueListsAClaimWhoseProofHasChangedOrGone(t *testing.T) {
	const (
		changed = "the lines have changed or gone"
		renamed = "the name around the lines has changed"
	)
	for name, tc := range map[string]struct {
		place claims.Place
		file  string
		now   map[string]string // the files that differ; an empty text deletes
		want  string
	}{
		"a line edited":                {lines("a.go", 4, 5), "a.go", map[string]string{"a.go": "package a\n\nfunc Run() {\n\tone()\n\tthree()\n}\n"}, changed},
		"the lines removed":            {lines("a.go", 4, 5), "a.go", map[string]string{"a.go": "package a\n\nfunc Run() {\n}\n"}, changed},
		"the file deleted":             {lines("a.go", 4, 5), "a.go", map[string]string{"a.go": ""}, "the file isn't there"},
		"the function renamed":         {lines("a.go", 4, 5), "a.go", map[string]string{"a.go": "package a\n\nfunc Go() {\n\tone()\n\ttwo()\n}\n"}, renamed},
		"the heading reworded":         {lines("b.md", 5, 5), "b.md", map[string]string{"b.md": "# Top\n\n## Keeping\n\nIt saves.\n"}, renamed},
		"a line added to a whole file": {claims.Place{File: "a.go", Whole: true}, "a.go", map[string]string{"a.go": dueGo + "\n"}, "the file has changed"},
		"the lines moved unchanged to another file": {lines("a.go", 4, 5), "a.go", map[string]string{
			"a.go": "package a\n",
			"c.go": dueGo,
		}, changed},
	} {
		t.Run(name, func(t *testing.T) {
			files := dueRepo(map[string]string{"a.go": dueGo, "b.md": dueMd})
			saved := saveClaims(t, files, tc.place)
			for file, text := range tc.now {
				if text == "" {
					delete(files, file)
					continue
				}
				files[file] = text
			}
			assert.Equal(t, []string{tc.file + ": " + tc.want}, why(t, due(t, files, saved)))
		})
	}
}

func TestDueListsAClaimWhenOneProofOfSeveralHasChanged(t *testing.T) {
	files := dueRepo(map[string]string{"a.go": dueGo, "b.md": dueMd})
	saved := saveClaims(t, files, lines("a.go", 4, 5), lines("b.md", 5, 5))
	files["b.md"] = "# Top\n\n## Saving\n\nIt keeps.\n"
	assert.Equal(t, []string{"b.md: the lines have changed or gone"}, why(t, due(t, files, saved)))
}

func TestDueListsAClaimWhoseSentenceIsNoLongerOnThePage(t *testing.T) {
	const gone = "the sentence is no longer on the page"
	for name, tc := range map[string]struct{ page, want string }{
		"reworded":           {"It runs.\n", gone},
		"removed":            {"# Page\n", gone},
		"words added before": {"In a hook, It works.\n", gone},
		"words added after":  {"It works twice.\n", gone},
		"page deleted":       {"", "page docs/page.md: the file isn't there"},
	} {
		t.Run(name, func(t *testing.T) {
			files := dueRepo(map[string]string{"a.txt": "a\n"})
			saved := saveClaims(t, files, lines("a.txt", 1, 1))
			// Without its full stop, words can be added after it.
			saved.Claims[0].Text = "It works"
			files["docs/page.md"] = tc.page
			if tc.page == "" {
				delete(files, "docs/page.md")
			}
			got := due(t, files, saved)
			require.Len(t, got, 1)
			assert.Equal(t, []string{tc.want}, got[0].Why)
		})
	}
}

func TestDueFindsASentenceOnlyWhereItStandsOnItsOwn(t *testing.T) {
	const (
		runs   = "mason sync runs"
		hook   = "The hook runs `mason sync`"
		pushed = "Nothing is **pushed**"
		exits0 = "It exits 0"
		code   = "exits `0`"
	)
	for name, tc := range map[string]struct {
		text, page string
		listed     bool
	}{
		"words before it":             {runs, "In a hook, mason sync runs\n", true},
		"words after it":              {runs, "mason sync runs twice\n", true},
		"a comma after it":            {runs, "mason sync runs, then stops.\n", true},
		"part of a word":              {runs, "mason sync runsx\n", true},
		"words after code":            {hook, "- The hook runs `mason sync` only on main.\n", true},
		"more after words after code": {hook, "- The hook runs `mason sync` only on main, then stops.\n", true},
		"words after bold":            {pushed, "- Nothing is **pushed** unless forced\n", true},
		"a bracket after it":          {exits0, "- It exits 0 (1 when a claim is listed)\n", true},
		"words after code in a cell":  {code, "| `due` | exits `0` or `1` |\n", true},
		"a decimal after it":          {"It takes 1", "It takes 1.5 seconds.\n", true},
		"one place is enough":         {runs, "mason sync runs twice.\n\nmason sync runs.\n", false},
		"a table row":                 {runs, "| mason sync runs | x |\n", false},
		"a list item":                 {runs, "- mason sync runs\n", false},
		"wrapped anew":                {runs, "mason\nsync\r\nruns\n", false},
		"words on the lines around":   {runs, "a hook\nmason sync runs\ntwice\n", false},
		"a sentence before it ends.":  {runs, "Done. mason sync runs.\n", false},
		"ends in code":                {hook, "- The hook runs `mason sync`\n", false},
		"ends in bold":                {pushed, "- Nothing is **pushed**\n", false},
		"ends in a digit":             {exits0, "| It exits 0 | x |\n", false},
		"ends in code in a cell":      {code, "| `due` | exits `0` |\n", false},
		"bold marks not saved":        {runs, "- **mason sync runs**\n", false},
		"a line break tag after it":   {runs, "| mason sync runs<br>twice |\n", false},
		"a full stop inside bold":     {"**It works.**", "**It works.** It is fast.\n", false},
	} {
		t.Run(name, func(t *testing.T) {
			saved := claims.Saved{Page: "p.md", Claims: []claims.Claim{{Text: tc.text}}}
			got := due(t, map[string]string{"p.md": tc.page}, saved)
			assert.Equal(t, tc.listed, len(got) == 1, "%v", got)
		})
	}
}

func TestDueDoesNotListLinesThatOnlyMoved(t *testing.T) {
	for name, now := range map[string]string{
		"code added above them in the function and above the function": "package a\n\nvar x = 1\n\nfunc Run() {\n\tzero()\n\tone()\n\ttwo()\n}\n\nfunc Stop() {}\n",
		"the function moved in the file":                               "package a\n\nfunc Stop() {}\n\nfunc Run() {\n\tone()\n\ttwo()\n}\n",
		"the lines also under another name earlier in the file":        "package a\n\nfunc Copy() {\n\tone()\n\ttwo()\n}\n\n" + dueGo[len("package a\n\n"):],
	} {
		t.Run(name, func(t *testing.T) {
			files := dueRepo(map[string]string{"a.go": dueGo})
			saved := saveClaims(t, files, lines("a.go", 4, 5))
			files["a.go"] = now
			assert.Empty(t, due(t, files, saved))
		})
	}
}

func TestDueListsAClaimWhenOneOfSeveralIdenticalPlacesHasChanged(t *testing.T) {
	const fewer = "these lines stood in several places under that name and there are fewer now"
	for name, tc := range map[string]struct {
		file, before, after string
		line                int
	}{
		"a line of a YAML file": {"c.yaml", "a:\n  on: true\nb:\n  on: true\n", "a:\n  on: false\nb:\n  on: true\n", 2},
		"a line of a Go function": {
			"a.go",
			"package a\n\nfunc Run() {\n\tone()\n\tone()\n}\n",
			"package a\n\nfunc Run() {\n\tone()\n\ttwo()\n}\n",
			5,
		},
	} {
		t.Run(name, func(t *testing.T) {
			files := dueRepo(map[string]string{tc.file: tc.before})
			saved := saveClaims(t, files, lines(tc.file, tc.line, tc.line))
			files[tc.file] = tc.after
			assert.Equal(t, []string{tc.file + ": " + fewer}, why(t, due(t, files, saved)))
		})
	}
}

func TestDueDoesNotListIdenticalPlacesThatAreAllStillThere(t *testing.T) {
	const before = "package a\n\nfunc Run() {\n\tone()\n\tone()\n}\n\nfunc Stop() {\n\tone()\n}\n"
	for name, now := range map[string]string{
		"nothing changed":     before,
		"both moved down":     "package a\n\nfunc Run() {\n\tzero()\n\tone()\n\tone()\n}\n\nfunc Stop() {\n\tone()\n}\n",
		"a third one added":   "package a\n\nfunc Run() {\n\tone()\n\tone()\n\tone()\n}\n\nfunc Stop() {\n\tone()\n}\n",
		"another name edited": "package a\n\nfunc Run() {\n\tone()\n\tone()\n}\n\nfunc Stop() {\n\ttwo()\n}\n",
	} {
		t.Run(name, func(t *testing.T) {
			files := dueRepo(map[string]string{"a.go": before})
			saved := saveClaims(t, files, lines("a.go", 4, 4))
			files["a.go"] = now
			assert.Empty(t, due(t, files, saved))
		})
	}
}

func TestDueReadsJavaScriptOnce(t *testing.T) {
	var calls [][]jssymbols.Source
	readJS := func(_ context.Context, sources []jssymbols.Source) ([]jssymbols.File, error) {
		calls = append(calls, sources)
		return []jssymbols.File{
			{Name: "a.js", Decls: []jssymbols.Decl{{Name: "other", First: 1, Last: 3}}},
			{Name: "b.js", Decls: []jssymbols.Decl{{Name: "b", First: 1, Last: 3}}},
		}, nil
	}
	saved := func(page, file, name, text string) claims.Saved {
		return claims.Saved{Page: page, Claims: []claims.Claim{{Text: "It works.", Proofs: []claims.Proof{{File: file, Name: name, Lines: text}}}}}
	}
	files := map[string]string{
		"p.md": "It works.\n", "q.md": "It works.\n",
		"a.js": "function other() {\n  go()\n}\n",
		"b.js": "function b() {\n  stop()\n}\n",
		"c.js": "x\n",
	}
	got, err := dueJS(t, files, readJS,
		saved("p.md", "a.js", "a", "  go()"),
		saved("q.md", "b.js", "b", "  stop()"),
		saved("q.md", "c.js", "", "gone"))
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, "p.md", got[0].Page)
	assert.Equal(t, []string{"a.js: the name around the lines has changed"}, got[0].Why)
	assert.Equal(t, []string{"c.js: the lines have changed or gone"}, got[1].Why)
	assert.Equal(t, [][]jssymbols.Source{{{Name: "a.js", Text: files["a.js"]}, {Name: "b.js", Text: files["b.js"]}}}, calls)

	assert.Len(t, due(t, files, saved("q.md", "c.js", "", "gone")), 1, "no lines left, so no JavaScript is read")

	broken := errors.New("no compiler")
	_, err = dueJS(t, files, func(context.Context, []jssymbols.Source) ([]jssymbols.File, error) { return nil, broken },
		saved("p.md", "a.js", "a", "  go()"))
	require.ErrorIs(t, err, broken)
}
