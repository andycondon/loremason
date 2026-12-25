package mdsymbols_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/symbols"
	"github.com/andycondon/loremason/packs/foreman/docscheck"
	"github.com/andycondon/loremason/packs/foreman/mdsymbols"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// listed returns each symbol of the pages as "name | kind | signature".
func listed(pages ...docscheck.Page) []string {
	var out []string
	for _, s := range mdsymbols.Build(pages).Symbols {
		out = append(out, s.Name+" | "+s.Kind+" | "+s.Signature)
	}
	return out
}

func page(name string, lines ...string) docscheck.Page {
	return docscheck.Page{Name: name, Text: strings.Join(lines, "\n") + "\n"}
}

func TestBuildListsEachHeadingWithItsPage(t *testing.T) {
	assert.Equal(t, []string{
		"docs/a.md#the-plan | heading | # The *Plan*",
		"docs/a.md#run-mason-sync--go | heading | ## Run `mason sync` &amp; [go](x.md)",
		"docs/a.md# | heading | #",
		"docs/a.md#set-up-the_box | heading | ## Set up the_box",
		"b.md#caf\u00e9-2-no-stars- | heading | ## Caf\u00e9 2: <b>no</b> \\*stars\\* ![pic](p.png)",
	}, listed(
		page("docs/a.md", "# The *Plan*", "text", "## Run `mason sync` &amp; [go](x.md)", "#", "Set up", "the_box", "---"),
		page("b.md", "> ## Caf\u00e9 2: <b>no</b> \\*stars\\* ![pic](p.png) ##"),
	))
}

func TestBuildLeavesOutALineThatOnlyLooksLikeAHeading(t *testing.T) {
	assert.Equal(t, []string{"a.md#real | heading | # Real"}, listed(page("a.md",
		"---", "title: x", "---", "# Real", "```sh", "# a comment", "```", "", "    # indented", "#hashtag")))
}

func TestHeadingsWithTheSameTextGetDifferentNames(t *testing.T) {
	assert.Equal(t, []string{
		"a.md#use | heading | # Use",
		"a.md#use-1 | heading | # Use",
		"a.md#use-1-1 | heading | # Use-1",
		"a.md#use-2 | heading | # Use",
	}, listed(page("a.md", "# Use", "# Use", "# Use-1", "# Use")))
}

func TestBuildListsWhatAnAgentOrASkillDeclares(t *testing.T) {
	for _, c := range []struct {
		kind string
		page docscheck.Page
		want []string
	}{
		{"an agent", page("p/agents/r.md",
			"---", "paths: docs", "description: Reviews a change.", "model: opus", "disallowedTools: Write",
			"tools: Read, Bash", "name: reviewer", "---", "# Review"),
			[]string{
				"p/agents/r.md | agent | name: reviewer; tools: Read, Bash; disallowedTools: Write; description: Reviews a change.; paths: docs",
				"p/agents/r.md#review | heading | # Review",
			}},
		{"a skill", page("skills/promote/SKILL.md",
			"---", "name: promote-task", "allowed-tools: Read", "description: Promotes.", "when_to_use: |", "  When asked.", "  Only then.",
			"disable-model-invocation: true", "user-invocable: false", "---", "# Promote"),
			[]string{
				"skills/promote/SKILL.md | skill | name: promote-task; allowed-tools: Read; description: Promotes.; " +
					"when_to_use: When asked. Only then.; disable-model-invocation: true; user-invocable: false",
				"skills/promote/SKILL.md#promote | heading | # Promote",
			}},
	} {
		t.Run(c.kind, func(t *testing.T) { assert.Equal(t, c.want, listed(c.page)) })
	}
}

func TestASkillWithNoNameTakesItsFoldersName(t *testing.T) {
	assert.Equal(t, []string{"skills/promote/SKILL.md | skill | name: promote; description: Promotes."},
		listed(page("skills/promote/SKILL.md", "---", "description: Promotes.", "---")))
}

func TestBuildListsAnAgentThatListsNoTools(t *testing.T) {
	assert.Equal(t, []string{"agents/a.md | agent | name: a; description: Does it."},
		listed(page("agents/a.md", "---", "name: a", "description: Does it.", "tools:", "---")))
}

func TestToolsGivenAsAList(t *testing.T) {
	assert.Equal(t, []string{"agents/a.md | agent | name: a; tools: Read, Bash"},
		listed(page("agents/a.md", "---", "name: a", "tools:", "  - Read", "  - Bash", "---")))
}

func TestFrontMatterThatIsNotValidYAML(t *testing.T) {
	// The unquoted ": " in this description makes the front matter invalid.
	const invalid = "description: Drafts: a plan."
	for _, c := range []struct {
		name  string
		lines []string
		want  string
	}{
		{"a field a signature doesn't list", []string{"name: a", invalid, "tools: Read, Edit", "skills:", "  - x: y"},
			"name: a; tools: Read, Edit; description: Drafts: a plan."},
		{"a list, a continued value and a quoted name",
			[]string{`name: "a"`, invalid, "  Then stops.", "tools:", "  - Read", "  - 'Bash'"},
			"name: a; tools: Read, Bash; description: Drafts: a plan. Then stops."},
		{"an unindented list and a continued item",
			[]string{"name: a", invalid, "tools:", "- Read", "# a comment: here", "- Bash(git", "  log)", "skills:", "- x"},
			"name: a; tools: Read, Bash(git log); description: Drafts: a plan."},
		{"a block scalar's mark",
			[]string{"name: a", "description: >2-", "  Drafts.", "", "  - a plan", "when_to_use: Now: or never."},
			"name: a; description: Drafts. - a plan; when_to_use: Now: or never."},
		{"text under a field, and quoted words",
			[]string{"name: 'a'", invalid, "when_to_use:", "  When", "  asked.", `paths: "a" or "b"`},
			`name: a; description: Drafts: a plan.; when_to_use: When asked.; paths: "a" or "b"`},
	} {
		t.Run(c.name, func(t *testing.T) {
			lines := append(append([]string{"---"}, c.lines...), "---")
			assert.Equal(t, []string{"agents/a.md | agent | " + c.want}, listed(page("agents/a.md", lines...)))
		})
	}
}

func TestPagesThatAreNeitherAgentNorSkill(t *testing.T) {
	assert.Empty(t, listed(
		page("agents/notes.md", "---", "title: x", "---"),
		page("docs/a.md", "---", "name: a", "---"),
		page("skills/s/SKILL.md", "no front matter"),
	))
}

func TestAChangeToASectionChangesOnlyItsHash(t *testing.T) {
	hashes := func(second string) []string {
		var out []string
		for _, s := range mdsymbols.Build([]docscheck.Page{
			page("a.md", "# One", "x", "## Two", second, "## Three", "z"),
		}).Symbols {
			out = append(out, s.SourceHash)
		}
		return out
	}
	before, after := hashes("y"), hashes("changed")
	require.Len(t, before, 3)
	require.Len(t, after, 3)
	assert.Equal(t, before[0], after[0])
	assert.NotEqual(t, before[1], after[1])
	assert.Equal(t, before[2], after[2])
}

func TestTheTableParses(t *testing.T) {
	var b bytes.Buffer
	table := mdsymbols.Build([]docscheck.Page{
		page("agents/a.md", "---", "name: a", "---", "# A \x7f \ufffe \"quoted\"", "#"),
		page("skills/s/SKILL.md", "---", "---", "## B"),
		page("SKILL.md", "---", "---"),
	})
	require.NoError(t, table.Write(&b))
	got, ds := symbols.Parse("t.json", b.Bytes())
	require.Empty(t, ds)
	assert.Equal(t, "markdown", got.Language)
	assert.Len(t, got.Symbols, len(table.Symbols))
}

func TestSpansGiveEachHeadingItsSectionWithItsSubsections(t *testing.T) {
	spans := mdsymbols.Spans(page("a.md",
		"before",        // 1
		"# Top",         // 2
		"## The *plan*", // 3
		"text",          // 4
		"### Step",      // 5
		"more",          // 6
		"## Next",       // 7
		"# Last",        // 8
		"end",           // 9
	).Text)
	assert.Equal(t, []symbols.Span{
		{Name: "# Top", First: 2, Last: 7},
		{Name: "## The *plan*", First: 3, Last: 6},
		{Name: "### Step", First: 5, Last: 6},
		{Name: "## Next", First: 7, Last: 7},
		{Name: "# Last", First: 8, Last: 9},
	}, spans)
	assert.Equal(t, "## The *plan*", symbols.Around(spans, 4, 4))
}

func TestSpansCountLinesFromTheTopOfThePage(t *testing.T) {
	for _, c := range []struct {
		what string
		page docscheck.Page
		want []symbols.Span
	}{
		{"front matter", page("a.md", "---", "title: x", "---", "intro", "# Real", "text"),
			[]symbols.Span{{Name: "# Real", First: 5, Last: 6}}},
		{"an underlined heading", page("a.md", "intro", "", "The", "plan", "===", "text"),
			[]symbols.Span{{Name: "# The plan", First: 3, Last: 6}}},
		{"a # line in a code fence", page("a.md", "# Real", "```sh", "# a comment", "```"),
			[]symbols.Span{{Name: "# Real", First: 1, Last: 4}}},
	} {
		t.Run(c.what, func(t *testing.T) { assert.Equal(t, c.want, mdsymbols.Spans(c.page.Text)) })
	}
}
