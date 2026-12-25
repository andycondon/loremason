package docscheck_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"testing"

	"github.com/andycondon/loremason/packs/foreman/docscheck"
	"github.com/andycondon/loremason/packs/foreman/toolset"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	findVale toolset.Command = "command -v 'vale'"
	runVale  toolset.Command = "vale --config='/rules/vale.ini' --no-global --output=line --sort --"
)

func style(t *testing.T, s *shell, pages ...string) []docscheck.Finding {
	t.Helper()
	f, err := docscheck.Style(context.Background(), "/repo", pages, "/rules", s.make)
	require.NoError(t, err)
	return f
}

func warning(text string) []docscheck.Finding {
	return []docscheck.Finding{{From: "style", Warning: true, Text: text}}
}

func TestWhatValePrintsIsAStyleWarningThoughItPasses(t *testing.T) {
	line := "a.md:1:1:foreman.SentenceLength:Sentence of more than 35 words.\n"
	s := &shell{results: map[toolset.Command]result{runVale + " 'a.md'": {output: line}}}
	assert.Equal(t, warning(line), style(t, s, "a.md"))
	assert.Equal(t, []run{{"/repo", findVale}, {"/repo", runVale + " 'a.md'"}}, s.ran)
}

func TestValePrintingNothingFindsNothing(t *testing.T) {
	assert.Empty(t, style(t, &shell{}, "a.md"))
}

func TestPageNamesReachShQuoted(t *testing.T) {
	s := &shell{}
	style(t, s, "a b.md", "it's.md")
	require.Len(t, s.ran, 2)
	assert.Equal(t, runVale+` 'a b.md' 'it'\''s.md'`, s.ran[1].command)
}

func TestValeFailingToRunIsAStyleWarning(t *testing.T) {
	s := &shell{results: map[toolset.Command]result{runVale + " 'a.md'": {"E100 bad config\n", errExit}}}
	assert.Equal(t, warning("E100 bad config\n"), style(t, s, "a.md"))
}

func TestValeFailingSilentlyIsReportedByItsError(t *testing.T) {
	s := &shell{results: map[toolset.Command]result{runVale + " 'a.md'": {err: errExit}}}
	assert.Equal(t, warning(errExit.Error()+"\n"), style(t, s, "a.md"))
}

func TestAMissingValeIsOneWarningAndIsNotRun(t *testing.T) {
	s := &shell{results: map[toolset.Command]result{findVale: {err: errExit}}}
	assert.Equal(t, warning("vale isn't installed, so the style rules weren't checked"), style(t, s, "a.md"))
	assert.Equal(t, []run{{"/repo", findVale}}, s.ran)
}

func TestStyleRulesThatCantBeCheckedAreAWarningSayingWhy(t *testing.T) {
	f := docscheck.StyleNotChecked(errors.New("git: not a repository\nfatal"))
	require.Len(t, f, 1)
	assert.Equal(t, "style", f[0].From)
	assert.True(t, f[0].Warning)
	assert.Contains(t, f[0].Text, "git: not a repository\nfatal")
}

func TestNoPagesRunsNothing(t *testing.T) {
	s := &shell{}
	assert.Empty(t, style(t, s))
	assert.Empty(t, s.ran)
}

func TestManyPagesAreCheckedInBatchesAndGiveOneFinding(t *testing.T) {
	var pages []string
	for i := range 401 {
		pages = append(pages, fmt.Sprintf("p%03d.md", i))
	}
	batch := func(p []string) toolset.Command {
		return runVale + toolset.Command(" '"+strings.Join(p, "' '")+"'")
	}
	s := &shell{results: map[toolset.Command]result{
		batch(pages[:200]): {output: "first\n"},
		batch(pages[400:]): {output: "last\n"},
	}}
	assert.Equal(t, warning("first\nlast\n"), style(t, s, pages...))
	require.Len(t, s.ran, 4)
	assert.Equal(t, batch(pages[200:400]), s.ran[2].command)
}

func TestACancelledContextChecksNoStyle(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s := &shell{}
	f, err := docscheck.Style(ctx, "/repo", []string{"a.md"}, "/rules", s.make)
	require.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, f)
	assert.Empty(t, s.ran)
}

func TestAStyleCheckCutShortGivesNoFinding(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := &shell{cancel: cancel}
	f, err := docscheck.Style(ctx, "/repo", []string{"a.md"}, "/rules", s.make)
	require.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, f)
}

func TestTheStyleRulesHoldTheirConfigAtTheRoot(t *testing.T) {
	for _, name := range []string{"vale.ini", "styles/foreman/SentenceLength.yml", "styles/foreman/Acronyms.yml"} {
		_, err := fs.Stat(docscheck.StyleRules(), name)
		assert.NoError(t, err, name)
	}
}
