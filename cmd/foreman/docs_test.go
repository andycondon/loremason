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
// also replaces docsPages with one that lists no page: git refuses docsRepo's
// made-up .git.
func fakeShell(t *testing.T) *[]string {
	t.Helper()
	var dirs []string
	real, realPages := docsShell, docsPages
	t.Cleanup(func() { docsShell, docsPages = real, realPages })
	docsPages = func(string) ([]string, error) { return nil, nil }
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

func TestDocsCheckFailsWhenMmdcIsntInstalled(t *testing.T) {
	fakeShell(t) // its shell finds no program
	docsPages = func(string) ([]string, error) { return []string{"page.md"}, nil }
	top := docsRepo(t, warnLinter)
	page := "# A page\n\n```mermaid\ngraph TD\n  A-->B\n```\n"
	require.NoError(t, os.WriteFile(filepath.Join(top, "page.md"), []byte(page), 0o644))
	t.Chdir(top)

	code, stdout, stderr := foreman("docs", "check")

	assert.Equal(t, 1, code)
	assert.Empty(t, stderr)
	assert.Contains(t, stdout, "diagrams: failed\n")
	assert.Contains(t, stdout, "mmdc")
}

func TestDocsCheckFailsWhenAListedPageCantBeRead(t *testing.T) {
	fakeShell(t)
	docsPages = func(string) ([]string, error) { return []string{"gone.md"}, nil }
	t.Chdir(docsRepo(t, warnLinter))

	code, stdout, stderr := foreman("docs", "check")

	assert.Equal(t, 1, code)
	assert.Empty(t, stderr)
	assert.Contains(t, stdout, "diagrams: failed\n")
	assert.Contains(t, stdout, "gone.md")
}

func TestDocsCheckWarnsWhenTheStyleRulesCantBeChecked(t *testing.T) {
	fakeShell(t)
	docsPages = func(string) ([]string, error) { return nil, errors.New("git can't list the pages") }

	t.Chdir(docsRepo(t, warnLinter))
	code, stdout, stderr := foreman("docs", "check")
	assert.Equal(t, 1, code) // the diagrams couldn't be checked either
	assert.Empty(t, stderr)
	assert.Contains(t, stdout, "diagrams: failed\n")
	assert.Contains(t, stdout, "page.md:9: line too long\n")
	assert.Contains(t, stdout, "style: warning\n")
	assert.Contains(t, stdout, "git can't list the pages")

	t.Chdir(docsRepo(t, faultyLinter))
	code, stdout, stderr = foreman("docs", "check")
	assert.Equal(t, 1, code)
	assert.Empty(t, stderr)
	assert.Contains(t, stdout, "page.md:3: broken link\n")
	assert.Contains(t, stdout, "git can't list the pages")
}

func TestAnInterruptedStyleCheckIsNoWarning(t *testing.T) {
	fakeShell(t)
	docsPages = func(string) ([]string, error) { return nil, errors.New("signal: interrupt") }
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	f, err := checkStyle(ctx, t.TempDir())
	require.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, f)
}

func TestAnInterruptedDiagramCheckIsNoFinding(t *testing.T) {
	fakeShell(t)
	docsPages = func(string) ([]string, error) { return nil, errors.New("signal: interrupt") }
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	f, err := checkDiagrams(ctx, t.TempDir())
	require.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, f)
}

func TestDocsRefusesAnythingButCheck(t *testing.T) {
	code, _, stderr := foreman("docs", "lint")
	assert.Equal(t, 2, code)
	assert.Contains(t, stderr, "give check")
}
