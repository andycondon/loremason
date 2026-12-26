//go:build slow

package docscheck_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/slowtest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// checkStyle runs Vale with foreman's style rules on the pages and returns the
// lines it prints, each cut before its message.
func checkStyle(t *testing.T, pages map[string]string) []string {
	t.Helper()
	slowtest.Vale(t)
	config, err := filepath.Abs(filepath.Join("style", "vale.ini"))
	require.NoError(t, err)
	cmd := exec.Command("vale", "--config="+config, "--no-global", "--output=line")
	cmd.Dir = t.TempDir()
	for name, text := range pages {
		require.NoError(t, os.WriteFile(filepath.Join(cmd.Dir, name), []byte(text), 0o600))
		cmd.Args = append(cmd.Args, name)
	}
	out, err := cmd.Output()
	if len(out) == 0 {
		require.NoError(t, err)
		return nil
	}
	assert.Error(t, err, "Vale has to fail for a linter's finding to be reported")
	var lines []string
	for line := range strings.SplitSeq(strings.TrimSpace(string(out)), "\n") {
		parts := strings.SplitN(line, ":", 5)
		require.Len(t, parts, 5, line)
		lines = append(lines, parts[0]+":"+parts[1]+" "+parts[3])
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
