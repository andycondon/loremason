package repoprofile_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/andycondon/loremason/packs/foreman/repoprofile"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---- Parse ----

func TestParseReadsTheLinters(t *testing.T) {
	p, err := repoprofile.Parse([]byte(`docs:
  linters:
    - name: spelling
      run: spell docs/*.md
    - name: style
      run: style . | tee out
      warn_only: true
`))
	require.NoError(t, err)
	assert.Equal(t, repoprofile.Profile{Docs: repoprofile.Docs{Linters: []repoprofile.Linter{
		{Name: "spelling", Run: "spell docs/*.md"},
		{Name: "style", Run: "style . | tee out", WarnOnly: true},
	}}}, p)
}

func TestParseTakesASectionWithNoLinters(t *testing.T) {
	for _, in := range []string{"docs: {}\n", "docs:\n  linters: []\n"} {
		p, err := repoprofile.Parse([]byte(in))
		require.NoError(t, err, in)
		assert.Empty(t, p.Docs.Linters, in)
	}
}

func TestParseReadsTheProgramsAndTheTextToPassOver(t *testing.T) {
	p, err := repoprofile.Parse([]byte(`docs:
  programs:
    - name: mason
      run: go run ./cmd/mason
    - name: tool
      run: ./tool.sh
  pass_over:
    - mason new --colour
    - docs/*.md
`))
	require.NoError(t, err)
	assert.Equal(t, repoprofile.Profile{Docs: repoprofile.Docs{
		Programs: []repoprofile.Program{
			{Name: "mason", Run: "go run ./cmd/mason"},
			{Name: "tool", Run: "./tool.sh"},
		},
		PassOver: []string{"mason new --colour", "docs/*.md"},
	}}, p)
}

func TestParseTakesASectionWithNoProgramsOrTextToPassOver(t *testing.T) {
	for _, in := range []string{"docs: {}\n", "docs:\n  programs: []\n  pass_over: []\n"} {
		p, err := repoprofile.Parse([]byte(in))
		require.NoError(t, err, in)
		assert.Empty(t, p.Docs.Programs, in)
		assert.Empty(t, p.Docs.PassOver, in)
	}
}

func TestParseRefuses(t *testing.T) {
	for name, c := range map[string]struct{ in, want string }{
		"an empty file":               {"", "`docs` is missing"},
		"no docs section":             {"{}\n", "`docs` is missing"},
		"a blank docs section":        {"docs:\n", "`docs` is missing"},
		"an unknown top key":          {"docs: {}\ncode: {}\n", "line 2: the profile has no key code"},
		"an unknown docs key":         {"docs:\n  rules: []\n", "line 2: the profile has no key rules"},
		"an unknown linter key":       {"docs:\n  linters:\n    - {name: a, run: b, when: c}\n", "line 3: the profile has no key when"},
		"two unknown keys":            {"docs:\n  rules: []\ncode: {}\n", "line 2: the profile has no key rules\nline 3: the profile has no key code"},
		"a second document":           {"docs: {}\n---\ndocs: {}\n", "second"},
		"a linter with no name":       {"docs:\n  linters:\n    - {run: b}\n", "docs.linters[0].name"},
		"a linter with no run":        {"docs:\n  linters:\n    - {name: a, run: b}\n    - {name: c, run: ' '}\n", "docs.linters[1].run"},
		"two linters of one name":     {"docs:\n  linters:\n    - {name: a, run: b}\n    - {name: a, run: c}\n", "docs.linters[1].name"},
		"an unknown program key":      {"docs:\n  programs:\n    - {name: a, run: b, when: c}\n", "line 3: the profile has no key when"},
		"a program with no name":      {"docs:\n  programs:\n    - {run: b}\n", "docs.programs[0].name is missing"},
		"a program with a blank name": {"docs:\n  programs:\n    - {name: ' ', run: b}\n", "docs.programs[0].name is missing"},
		"a program with no run":       {"docs:\n  programs:\n    - {name: a, run: b}\n    - {name: c}\n", "docs.programs[1].run is missing"},
		"a program with a blank run":  {"docs:\n  programs:\n    - {name: a, run: ' '}\n", "docs.programs[0].run is missing"},
		"two programs of one name":    {"docs:\n  programs:\n    - {name: a, run: b}\n    - {name: a, run: c}\n", "docs.programs[1].name: two programs are named a"},
		"a blank text to pass over":   {"docs:\n  pass_over: [a, ' ']\n", "docs.pass_over[1] is blank"},
		"an unknown area key":         {"docs:\n  areas:\n    - {kind: runbook, paths: [a], when: c}\n", "line 3: the profile has no key when"},
		"an area with no kind":        {"docs:\n  areas:\n    - {paths: [a]}\n", "docs.areas[0].kind is missing; give one of readme, guide, internals, runbook, reference"},
		"an area of another kind":     {"docs:\n  areas:\n    - {kind: runbok, paths: [a]}\n", `docs.areas[0].kind is "runbok"; give one of readme, guide, internals, runbook, reference`},
		"an area with no paths":       {"docs:\n  areas:\n    - {kind: runbook}\n", "docs.areas[0].paths is missing"},
		"an area with empty paths":    {"docs:\n  areas:\n    - {kind: runbook, paths: []}\n", "docs.areas[0].paths is missing"},
		"a blank path":                {"docs:\n  areas:\n    - {kind: runbook, paths: [a, ' ']}\n", "docs.areas[0].paths[1] is blank"},
		"a limit of zero":             {"docs:\n  areas:\n    - {kind: runbook, paths: [a], max_words: 0}\n", "docs.areas[0].max_words"},
		"a limit below zero":          {"docs:\n  areas:\n    - {kind: readme, paths: [a]}\n    - {kind: runbook, paths: [b], max_words: -5}\n", "docs.areas[1].max_words"},
		"a limit with a fraction":     {"docs:\n  areas:\n    - {kind: runbook, paths: [a], max_words: 2.5}\n", "docs.areas[0].max_words is 2.5"},
		"an absolute path":            {"docs:\n  areas:\n    - {kind: runbook, paths: [/a]}\n", "docs.areas[0].paths[0]"},
		"a path that leads out":       {"docs:\n  areas:\n    - {kind: runbook, paths: [a/../..]}\n", "docs.areas[0].paths[0]"},
		"a path above the top":        {"docs:\n  areas:\n    - {kind: runbook, paths: [../a]}\n", "docs.areas[0].paths[0]"},
		"a path twice in one area":    {"docs:\n  areas:\n    - {kind: runbook, paths: [a/b, ./a/b]}\n", "docs.areas[0].paths[1]: a/b is listed twice"},
		"a path in two areas":         {"docs:\n  areas:\n    - {kind: runbook, paths: [a]}\n    - {kind: readme, paths: [a/]}\n", "docs.areas[1].paths[0]: a is listed twice"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := repoprofile.Parse([]byte(c.in))
			require.ErrorContains(t, err, c.want)
			// The people who edit a profile don't know the Go types it is read into.
			assert.NotContains(t, err.Error(), "repoprofile")
			assert.NotContains(t, err.Error(), "unmarshal")
		})
	}
}

func TestParseKeepsAFaultThatIsNoUnknownKey(t *testing.T) {
	_, err := repoprofile.Parse([]byte("docs:\n  linters: yes\ncode: {}\n"))
	require.ErrorContains(t, err, "line 2: cannot unmarshal")
	assert.ErrorContains(t, err, "line 3: the profile has no key code")
}

func TestParseReadsTheAreas(t *testing.T) {
	p, err := repoprofile.Parse([]byte(`docs:
  areas:
    - kind: runbook
      paths: [docs/runbooks/, ./ops.md]
    - kind: readme
      paths: [.]
    - kind: guide
      paths: [docs/guide]
    - kind: internals
      paths: [docs/internals]
    - kind: reference
      paths: [docs/reference]
`))
	require.NoError(t, err)
	assert.Equal(t, []repoprofile.Area{
		{Kind: repoprofile.Runbook, Paths: []string{"docs/runbooks", "ops.md"}},
		{Kind: "readme", Paths: []string{"."}},
		{Kind: "guide", Paths: []string{"docs/guide"}},
		{Kind: "internals", Paths: []string{"docs/internals"}},
		{Kind: "reference", Paths: []string{"docs/reference"}},
	}, p.Docs.Areas)
}

func TestParseReadsTheWordLimits(t *testing.T) {
	p, err := repoprofile.Parse([]byte(`docs:
  areas:
    - kind: internals
      paths: [docs/design]
      max_words: 3000
    - kind: readme
      paths: [a]
      max_words:
    - kind: guide
      paths: [b]
      max_words: 1
    - kind: reference
      paths: [c]
`))
	require.NoError(t, err)
	require.Len(t, p.Docs.Areas, 4)
	assert.Equal(t, new(3000), p.Docs.Areas[0].MaxWords)
	assert.Nil(t, p.Docs.Areas[1].MaxWords)
	assert.Equal(t, new(1), p.Docs.Areas[2].MaxWords)
	assert.Nil(t, p.Docs.Areas[3].MaxWords)
}

func TestParseReadsAWholeWordLimitWrittenWithAPoint(t *testing.T) {
	p, err := repoprofile.Parse([]byte("docs:\n  areas:\n    - {kind: guide, paths: [a], max_words: 3000.0}\n"))
	require.NoError(t, err)
	require.Len(t, p.Docs.Areas, 1)
	assert.Equal(t, new(3000), p.Docs.Areas[0].MaxWords)
}

// ---- WordLimit ----

func TestWordLimit(t *testing.T) {
	wide := repoprofile.Area{Kind: "reference", Paths: []string{"."}, MaxWords: new(100)}
	docs := repoprofile.Area{Kind: "guide", Paths: []string{"docs"}, MaxWords: new(200)}
	unset := repoprofile.Area{Kind: "readme", Paths: []string{"docs/unset"}}
	page := repoprofile.Area{Kind: "readme", Paths: []string{"docs/long.md"}, MaxWords: new(9000)}
	for _, areas := range [][]repoprofile.Area{{wide, docs, unset, page}, {page, unset, docs, wide}} {
		d := repoprofile.Docs{Areas: areas}
		for name, want := range map[string]int{
			"other.md":         100,
			"docs/a.md":        200,
			"docs/unset/a.md":  1000,
			"docs/long.md":     9000,
			"docs-old/long.md": 100,
		} {
			assert.Equal(t, want, d.WordLimit(name), name)
		}
	}
	assert.Equal(t, 2500, repoprofile.Docs{Areas: []repoprofile.Area{docs}}.WordLimit("other.md"))
	assert.Equal(t, 2500, repoprofile.Docs{}.WordLimit("a.md"))
}

func TestWordLimitOfAKind(t *testing.T) {
	for kind, want := range map[repoprofile.Kind]int{"readme": 1000, "guide": 600, "internals": 1000, "reference": 1500, repoprofile.Runbook: 2500} {
		d := repoprofile.Docs{Areas: []repoprofile.Area{{Kind: kind, Paths: []string{"docs"}}}}
		assert.Equal(t, want, d.WordLimit("docs/a.md"), kind)
	}
}

// ---- KindOf ----

func TestKindOf(t *testing.T) {
	runbooks := repoprofile.Area{Kind: repoprofile.Runbook, Paths: []string{"docs/runbooks", "ops.md"}}
	readmes := repoprofile.Area{Kind: "readme", Paths: []string{"docs/runbooks/README.md"}}
	rest := repoprofile.Area{Kind: "reference", Paths: []string{"."}}
	short := repoprofile.Area{Kind: "guide", Paths: []string{"a"}}
	for _, areas := range [][]repoprofile.Area{{runbooks, readmes, rest, short}, {short, rest, readmes, runbooks}} {
		d := repoprofile.Docs{Areas: areas}
		for page, want := range map[string]repoprofile.Kind{
			"docs/runbooks/a.md":      repoprofile.Runbook,
			"docs/runbooks/b/c/d.md":  repoprofile.Runbook,
			"ops.md":                  repoprofile.Runbook,
			"docs/runbooks/README.md": "readme",
			"docs/runbooks-old/a.md":  "reference",
			"a/b.md":                  "guide",
		} {
			assert.Equal(t, want, d.KindOf(page), page)
		}
	}
	d := repoprofile.Docs{Areas: []repoprofile.Area{runbooks}}
	assert.Empty(t, d.KindOf("docs/runbooks-old/a.md"))
	assert.Empty(t, repoprofile.Docs{}.KindOf("a.md"))
}

// ---- Find ----

const profile = "docs:\n  linters:\n    - {name: top, run: lint}\n"

func write(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
}

// tempDir is t.TempDir with no symlinks in it, as Find gives a top level. A
// macOS temp folder is behind one.
func tempDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	return dir
}

// repo makes a folder with a .git folder and a profile.
func repo(t *testing.T) string {
	t.Helper()
	top := tempDir(t)
	require.NoError(t, os.Mkdir(filepath.Join(top, ".git"), 0o755))
	write(t, filepath.Join(top, ".loremason.yaml"), profile)
	return top
}

func assertFinds(t *testing.T, from, top string) {
	t.Helper()
	got, p, err := repoprofile.Find(from)
	require.NoError(t, err)
	assert.Equal(t, top, got)
	require.Len(t, p.Docs.Linters, 1)
	assert.Equal(t, "top", p.Docs.Linters[0].Name)
}

func TestFindFromTheTop(t *testing.T) {
	top := repo(t)
	assertFinds(t, top, top)
}

func TestFindFromAFolderBelow(t *testing.T) {
	top := repo(t)
	below := filepath.Join(top, "a", "b")
	require.NoError(t, os.MkdirAll(below, 0o755))
	assertFinds(t, below, top)
}

func TestFindThroughASymlinkFromOutside(t *testing.T) {
	top := repo(t)
	below := filepath.Join(top, "a")
	require.NoError(t, os.Mkdir(below, 0o755))
	link := filepath.Join(tempDir(t), "link")
	require.NoError(t, os.Symlink(below, link))
	assertFinds(t, link, top)
}

func TestFindThroughASymlinkInAnotherCheckout(t *testing.T) {
	top := repo(t)
	below := filepath.Join(top, "a")
	require.NoError(t, os.Mkdir(below, 0o755))
	other := repo(t)
	write(t, filepath.Join(other, ".loremason.yaml"), "docs:\n  linters:\n    - {name: other, run: lint}\n")
	link := filepath.Join(other, "link")
	require.NoError(t, os.Symlink(below, link))
	assertFinds(t, link, top)
}

func TestFindFailsFromAFolderThatIsNotThere(t *testing.T) {
	_, _, err := repoprofile.Find(filepath.Join(repo(t), "gone"))
	assert.ErrorIs(t, err, fs.ErrNotExist)
}

func TestFindTakesAGitFileAsTheTop(t *testing.T) {
	top := tempDir(t)
	write(t, filepath.Join(top, ".git"), "gitdir: elsewhere\n")
	write(t, filepath.Join(top, ".loremason.yaml"), profile)
	assertFinds(t, top, top)
}

func TestFindPassesOverAProfileBelowTheTop(t *testing.T) {
	top := repo(t)
	below := filepath.Join(top, "a")
	write(t, filepath.Join(below, ".loremason.yaml"), "docs: {}\n")
	assertFinds(t, below, top)
}

func TestFindFailsOutsideACheckout(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, ".loremason.yaml"), profile)
	_, _, err := repoprofile.Find(dir)
	assert.ErrorContains(t, err, ".git")
}

func TestFindFailsWithNoProfile(t *testing.T) {
	top := tempDir(t)
	require.NoError(t, os.Mkdir(filepath.Join(top, ".git"), 0o755))
	_, _, err := repoprofile.Find(top)
	require.ErrorIs(t, err, fs.ErrNotExist)
	assert.ErrorContains(t, err, filepath.Join(top, ".loremason.yaml"))
}

func TestFindNamesAProfileItCannotParse(t *testing.T) {
	top := repo(t)
	write(t, filepath.Join(top, ".loremason.yaml"), "docs:\n")
	_, _, err := repoprofile.Find(top)
	assert.ErrorContains(t, err, filepath.Join(top, ".loremason.yaml"))
}
