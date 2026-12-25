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
