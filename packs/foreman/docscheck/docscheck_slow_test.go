//go:build slow

package docscheck_test

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/slowtest"
	"github.com/andycondon/loremason/packs/foreman/docscheck"
	"github.com/andycondon/loremason/packs/foreman/toolset"
	sh "github.com/andycondon/loremason/packs/foreman/toolset/shell"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// checkStyle runs Style, with the real Vale, on a repo that holds the pages,
// and returns the lines it warns with, each cut before its message.
func checkStyle(t *testing.T, pages map[string]string) []string {
	t.Helper()
	slowtest.Vale(t)
	top, rules := t.TempDir(), t.TempDir()
	require.NoError(t, os.CopyFS(rules, docscheck.StyleRules()))
	var names []string
	for name, text := range pages {
		require.NoError(t, os.WriteFile(filepath.Join(top, name), []byte(text), 0o600))
		if strings.HasSuffix(name, ".md") {
			names = append(names, name)
		}
	}
	findings, err := docscheck.Style(context.Background(), top, names, rules,
		func(dir string, out io.Writer) toolset.Runner {
			return sh.Runner{Dir: dir, Stdout: out, Stderr: out}
		})
	require.NoError(t, err)
	var lines []string
	for _, f := range findings {
		assert.True(t, f.Warning)
		for line := range strings.SplitSeq(strings.TrimSuffix(f.Text, "\n"), "\n") {
			parts := strings.SplitN(line, ":", 5)
			require.Len(t, parts, 5, line)
			lines = append(lines, parts[0]+":"+parts[1]+" "+parts[3])
		}
	}
	return lines
}

func sentence(words int) string {
	return strings.Repeat("word ", words-1) + "word.\n"
}

func TestASentenceOfMoreThan35WordsIsReported(t *testing.T) {
	got := checkStyle(t, map[string]string{
		"long.md":  "# Title\n\n" + sentence(36),
		"short.md": "# Title\n\n" + sentence(35),
		"code.md":  "# Title\n\n```\n" + sentence(36) + "```\n",
	})
	assert.Equal(t, []string{"long.md:3 foreman.SentenceLength"}, got)
}

func TestAWordWithACommaAnAccentOrAnAmpersandCountsOnce(t *testing.T) {
	for _, word := range []string{"2,000 ", "naïve ", "R&D "} {
		got := checkStyle(t, map[string]string{
			"short.md": "# Title\n\n" + strings.Repeat(word, 34) + "end.\n",
			"long.md":  "# Title\n\n" + strings.Repeat(word, 35) + "end.\n",
		})
		assert.Equal(t, []string{"long.md:3 foreman.SentenceLength"}, got, word)
	}
}

func TestAnAcronymNeverSpelledOutIsReported(t *testing.T) {
	got := checkStyle(t, map[string]string{
		"bare.md":   "# Title\n\nRead the PRD first.\n",
		"late.md":   "Read the PRD first.\n\nIt is a product requirements document (PRD).\n",
		"before.md": "A product requirements document (PRD) comes first. Read the PRD.\n",
		"after.md":  "A PRD (product requirements document) comes first. Read the PRD.\n",
		"known.md":  "Call the API at its URL.\n",
		"code.md":   "Set `PRD` here.\n\n```\nPRD\n```\n",
	})
	assert.ElementsMatch(t, []string{"bare.md:3 foreman.Acronyms", "late.md:1 foreman.Acronyms"}, got)
}

func TestAWordInCapitalsIsNoAcronym(t *testing.T) {
	got := checkStyle(t, map[string]string{
		"note.md":     "# Title\n\n> [!NOTE]\n> Read this first.\n",
		"tip.md":      "# Title\n\n> [!TIP]\n> Read this first.\n",
		"emphasis.md": "You MUST NOT skip it.\n",
		"marker.md":   "TODO: write this.\n",
	})
	assert.Empty(t, got)
}

func TestAnAmpersandIsPartOfASpelledOutName(t *testing.T) {
	got := checkStyle(t, map[string]string{
		"after.md":  "NASA (National Aeronautics & Space Administration) runs it. Ask NASA.\n",
		"before.md": "The Research & Development Group (RDG) runs it. Ask the RDG.\n",
		"pair.md":   "Research & Development (RAD) runs it. Ask RAD.\n",
	})
	assert.Empty(t, got)
}

func TestABracketThatPointsElsewhereDoesNotSpellAnAcronymOut(t *testing.T) {
	got := checkStyle(t, map[string]string{
		"see.md":     "Read the PRD (see the link below) first.\n",
		"capital.md": "Read the PRD (See the link below) first.\n",
		"eg.md":      "Read the PRD (e.g. the one here) first.\n",
		"ie.md":      "Read the PRD (i.e. the one here) first.\n",
	})
	assert.ElementsMatch(t, []string{
		"see.md:1 foreman.Acronyms", "capital.md:1 foreman.Acronyms",
		"eg.md:1 foreman.Acronyms", "ie.md:1 foreman.Acronyms",
	}, got)
}

func TestAPageNameWithASpaceAndAQuoteIsChecked(t *testing.T) {
	got := checkStyle(t, map[string]string{"it's a page.md": sentence(36)})
	assert.Equal(t, []string{"it's a page.md:1 foreman.SentenceLength"}, got)
}

func TestOnlyForemansRulesRun(t *testing.T) {
	got := checkStyle(t, map[string]string{
		".vale.ini": "StylesPath = nowhere\n",
		"page.md":   sentence(36),
	})
	assert.Equal(t, []string{"page.md:1 foreman.SentenceLength"}, got)
}

// Both checks share one test so that mmdc is installed once.
func TestDiagramsWithTheRealMmdc(t *testing.T) {
	slowtest.Mermaid(t)
	check := func() string {
		t.Helper()
		pages := []docscheck.Page{page("a.md", "graph TD\n  A-->B\n", "graph TD\n  A[oops-->B\n",
			"sequenceDiagram\n  A->>B: hi\n")}
		findings, err := docscheck.Diagrams(context.Background(), t.TempDir(), pages,
			func(dir string, out io.Writer) toolset.Runner {
				return sh.Runner{Dir: dir, Stdout: out, Stderr: out}
			})
		require.NoError(t, err)
		require.Len(t, findings, 1)
		assert.False(t, findings[0].Warning)
		return findings[0].Text
	}

	text := check()
	assert.Contains(t, text, "a.md:5: diagram 2 doesn't render\n")
	assert.Contains(t, text, "Parse error")
	assert.Equal(t, 1, strings.Count(text, "doesn't render"), text)
	assert.NotContains(t, text, "    at ")
	assert.NotContains(t, text, "Parser.parse")

	t.Setenv("PUPPETEER_EXECUTABLE_PATH", filepath.Join(t.TempDir(), "no-browser"))
	text = check()
	assert.Contains(t, text, "the diagrams weren't checked: ")
	assert.NotContains(t, text, "doesn't render")
}

// checkLinks runs Links, with the real lychee, on a repo that holds the files,
// its Markdown files the pages, and returns the lines it reports, each cut
// before what is wrong with the link.
func checkLinks(t *testing.T, files map[string]string) []string {
	t.Helper()
	slowtest.Lychee(t)
	// A bracket in the top level's name is read as itself too.
	top := filepath.Join(t.TempDir(), "repo [1]")
	var pages []string
	for name, text := range files {
		path := filepath.Join(top, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
		require.NoError(t, os.WriteFile(path, []byte(text), 0o600))
		if strings.HasSuffix(name, ".md") {
			pages = append(pages, name)
		}
	}
	findings, err := docscheck.Links(context.Background(), top, pages,
		func(dir string, out io.Writer) toolset.Runner {
			return sh.Runner{Dir: dir, Stdout: out, Stderr: out}
		})
	require.NoError(t, err)
	var lines []string
	for _, f := range findings {
		assert.False(t, f.Warning)
		for line := range strings.SplitSeq(strings.TrimSuffix(f.Text, "\n"), "\n") {
			parts := strings.SplitN(line, ": ", 3)
			require.Len(t, parts, 3, line)
			lines = append(lines, parts[0]+" "+parts[1])
		}
	}
	return lines
}

func TestLinkOnAPageWithAGlobInItsNameIsReported(t *testing.T) {
	got := checkLinks(t, map[string]string{
		"a page's [1].md": "# Title\n\n[x](gone.md) [y](#title)\n",
	})
	assert.Equal(t, []string{"a page's [1].md:3 gone.md"}, got)
}

func TestLinkIsFoundWhateverTheRepoTellsLycheeToPassOver(t *testing.T) {
	got := checkLinks(t, map[string]string{
		"page.md":       "[x](gone.md)\n",
		"lychee.toml":   "exclude_path = [\"page.md\"]\nexclude = [\"gone\"]\n",
		".lycheeignore": "gone\n",
	})
	assert.Equal(t, []string{"page.md:1 gone.md"}, got)
}

func TestLinkFromTheTopLevelIsFollowedFromThere(t *testing.T) {
	got := checkLinks(t, map[string]string{
		"docs/x.md":   "# Here\n",
		"sub/page.md": "[x](/docs/x.md#here)\n[y](/docs/x.md#no%20where)\n[z](/x.md)\n",
	})
	assert.Equal(t, []string{"sub/page.md:2 docs/x.md#no where", "sub/page.md:3 x.md"}, got)
}

func TestLinkInACodeBlockIsNotRead(t *testing.T) {
	got := checkLinks(t, map[string]string{
		"page.md": "```\n[x](gone.md)\n```\n\nAnd `[y](gone.md)`.\n",
	})
	assert.Empty(t, got)
}
