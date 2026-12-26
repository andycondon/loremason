package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/andycondon/loremason/packs/foreman/toolset"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	faultyLinter = "  - name: links\n    run: lint-links\n"
	warnLinter   = "  - name: style\n    run: lint-style\n    warn_only: true\n"
)

// fakeLinter is what a command line prints before it fails.
type fakeLinter struct {
	output io.Writer
}

func (f fakeLinter) Run(_ context.Context, command toolset.Command) error {
	text := map[toolset.Command]string{
		"lint-links": "page.md:3: broken link\n",
		"lint-style": "page.md:9: line too long\n",
	}[command]
	if _, err := io.WriteString(f.output, text); err != nil {
		return err
	}
	return errors.New("exit status 1")
}

// fakeShell replaces docsShell and returns the folders linters were run in. It
// also replaces docsPages and docsFiles with ones that list nothing: git refuses
// docsRepo's made-up .git.
func fakeShell(t *testing.T) *[]string {
	t.Helper()
	var dirs []string
	real, realPages, realFiles := docsShell, docsPages, docsFiles
	t.Cleanup(func() { docsShell, docsPages, docsFiles = real, realPages, realFiles })
	docsPages = func(string) ([]string, error) { return nil, nil }
	docsFiles = func(string) ([]string, error) { return nil, nil }
	docsShell = func(dir string, output io.Writer) toolset.Runner {
		dirs = append(dirs, dir)
		return fakeLinter{output: output}
	}
	return &dirs
}

// docsRepo makes a checkout in no workspace whose docs section lists linters,
// and returns its top level, with no symlinks in it, as the command finds it.
func docsRepo(t *testing.T, linters string) string {
	t.Helper()
	top, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	require.NoError(t, os.Mkdir(filepath.Join(top, ".git"), 0o755))
	profile := "docs:\n  linters:\n" + linters
	require.NoError(t, os.WriteFile(filepath.Join(top, ".loremason.yaml"), []byte(profile), 0o644))
	return top
}

func TestDocsCheckIsTheSameFromAFolderBelowTheTop(t *testing.T) {
	dirs := fakeShell(t)
	top := docsRepo(t, faultyLinter)
	below := filepath.Join(top, "docs", "guides")
	require.NoError(t, os.MkdirAll(below, 0o755))

	t.Chdir(top)
	topCode, topOut, topErr := foreman("docs", "check")
	t.Chdir(below)
	code, out, stderr := foreman("docs", "check")

	assert.Equal(t, 1, topCode)
	assert.Equal(t, topCode, code)
	assert.Equal(t, topOut, out)
	assert.Equal(t, topErr, stderr)
	assert.Equal(t, []string{top, top}, *dirs)
}

func TestDocsCheckPrintsWhatTheLintersFind(t *testing.T) {
	fakeShell(t)
	golden, err := filepath.Abs(filepath.Join("testdata", "docs-check", "output.txt"))
	require.NoError(t, err)
	t.Chdir(docsRepo(t, faultyLinter+warnLinter))

	code, stdout, stderr := foreman("docs", "check")
	assert.Equal(t, 1, code)
	assert.Empty(t, stderr)
	if *update {
		require.NoError(t, os.MkdirAll(filepath.Dir(golden), 0o755))
		require.NoError(t, os.WriteFile(golden, []byte(stdout), 0o644))
	}
	want, err := os.ReadFile(golden)
	require.NoError(t, err)
	assert.Equal(t, string(want), stdout)

	t.Chdir(docsRepo(t, warnLinter))
	code, _, stderr = foreman("docs", "check")
	assert.Equal(t, 0, code)
	assert.Empty(t, stderr)
}

func TestDocsCheckFailsWhenAListedPageCantBeRead(t *testing.T) {
	fakeShell(t)
	docsPages = func(string) ([]string, error) { return []string{"gone.md"}, nil }
	t.Chdir(docsRepo(t, warnLinter))

	code, stdout, stderr := foreman("docs", "check")

	assert.Equal(t, 1, code)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "gone.md")
}

// fakeProgram prints the help of a made-up program, run as run-tool, and fails
// on any other command.
type fakeProgram struct {
	output io.Writer
}

func (f fakeProgram) Run(_ context.Context, command toolset.Command) error {
	help, ok := map[toolset.Command]string{
		"run-tool --help":       "Usage: tool [command]\n\nCommands:\n  build  Build it\n",
		"run-tool build --help": "Usage: tool build\n\nFlags:\n  --all  Build all\n",
	}[command]
	if !ok {
		return errors.New("exit status 1")
	}
	_, err := io.WriteString(f.output, help)
	return err
}

const toolProfile = "docs:\n  programs:\n  - name: tool\n    run: run-tool\n"

// toolRepo makes a repo with no linters whose profile lists the made-up program
// and ends with more, holding page.md and docs/guide.md, and goes into it.
func toolRepo(t *testing.T, page, more string) {
	t.Helper()
	fakeShell(t)
	docsShell = func(_ string, output io.Writer) toolset.Runner { return fakeProgram{output: output} }
	docsPages = func(string) ([]string, error) { return []string{"page.md"}, nil }
	docsFiles = func(string) ([]string, error) { return []string{"docs/guide.md", "page.md"}, nil }
	top := docsRepo(t, "")
	require.NoError(t, os.WriteFile(filepath.Join(top, ".loremason.yaml"), []byte(toolProfile+more), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(top, "page.md"), []byte(page), 0o644))
	t.Chdir(top)
}

func TestDocsCheckFailsOnANameThatDoesntExist(t *testing.T) {
	for _, row := range []struct{ thing, code, wrong string }{
		{"a file path in the repo that doesn't exist", "docs/gone.md", "`docs/gone.md`"},
		{"a command that the program's --help doesn't show", "tool nope", "`tool nope`"},
		{"a flag that the --help of the command it is given to doesn't show", "tool build --nope", "`tool build --nope`"},
	} {
		t.Run(row.thing, func(t *testing.T) {
			toolRepo(t, "# A page\n\n`"+row.code+"`\n", "")

			code, stdout, stderr := foreman("docs", "check")

			assert.Equal(t, 1, code)
			assert.Empty(t, stderr)
			assert.Contains(t, stdout, "page.md:3: "+row.wrong)
		})
	}
}

func TestDocsCheckPassesWhenEverythingNamedExists(t *testing.T) {
	toolRepo(t, "# A page\n\n`docs/guide.md` and `tool build --all`\n", "")

	code, stdout, stderr := foreman("docs", "check")

	assert.Equal(t, 0, code)
	assert.Empty(t, stderr)
	assert.NotContains(t, stdout, "page.md")
}

func TestDocsCheckPassesOverTextTheProfileLists(t *testing.T) {
	page := "# A page\n\n`docs/gone.md`, `tool nope` and `tool build --nope`\n"
	toolRepo(t, page, "")
	code, stdout, _ := foreman("docs", "check")
	assert.Equal(t, 1, code)
	assert.Contains(t, stdout, "page.md")

	toolRepo(t, page, "  pass_over:\n  - docs/gone.md\n  - tool nope\n  - tool build --nope\n")
	code, stdout, stderr := foreman("docs", "check")

	assert.Equal(t, 0, code)
	assert.Empty(t, stderr)
	assert.NotContains(t, stdout, "page.md")
}

const runbookAreas = "  areas:\n  - kind: runbook\n    paths: [docs/runbooks]\n"

func TestDocsCheckWarnsOfARunbookNobodyFollowed(t *testing.T) {
	for _, row := range []struct {
		scenario, page, text string
		warns                bool
	}{
		{"A runbook that was never followed", "docs/runbooks/restore.md", "# Restore\n", true},
		{"A runbook that was followed", "docs/runbooks/restore.md", "---\nlast_followed: 2026-03-01\n---\n\n# Restore\n", false},
		{"A page that isn't a runbook", "docs/restore.md", "# Restore\n", false},
	} {
		t.Run(row.scenario, func(t *testing.T) {
			toolRepo(t, "# A page\n", runbookAreas+"  - kind: reference\n    paths: [docs/restore.md]\n")
			docsPages = func(string) ([]string, error) { return []string{row.page}, nil }
			require.NoError(t, os.MkdirAll(filepath.Dir(row.page), 0o755))
			require.NoError(t, os.WriteFile(row.page, []byte(row.text), 0o644))

			code, stdout, stderr := foreman("docs", "check")

			assert.Equal(t, 0, code)
			assert.Empty(t, stderr)
			if row.warns {
				assert.Contains(t, stdout, "runbooks: warning\n"+row.page+": ")
			} else {
				assert.NotContains(t, stdout, "runbooks:")
			}
		})
	}
}

func TestDocsCheckWarnsOfAPageOverItsWordLimit(t *testing.T) {
	const areas = "  areas:\n  - kind: reference\n    paths: [page.md]\n    max_words: 5\n"
	for _, row := range []struct {
		scenario, text, want string // want is none when nothing is warned about
	}{
		{"A page over its limit", "# A page\n\none two three\n", "length: warning\npage.md: 6 words, over its limit of 5\n"},
		{"A page at its limit", "# A page\n\none two\n", ""},
	} {
		t.Run(row.scenario, func(t *testing.T) {
			toolRepo(t, row.text, areas)

			code, stdout, stderr := foreman("docs", "check")

			assert.Equal(t, 0, code)
			assert.Empty(t, stderr)
			if row.want != "" {
				assert.Contains(t, stdout, row.want)
			} else {
				assert.NotContains(t, stdout, "length:")
			}
		})
	}
}

func TestDocsRefusesAnythingButCheck(t *testing.T) {
	code, _, stderr := foreman("docs", "lint")
	assert.Equal(t, 2, code)
	assert.Contains(t, stderr, "give check")
}
