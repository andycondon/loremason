package mdsymbols_test

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/symbols"
	"github.com/andycondon/loremason/packs/foreman/docscheck"
	"github.com/andycondon/loremason/packs/foreman/mdsymbols"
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

func check(t *testing.T, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("symbols:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestHeadingsOfAPage(t *testing.T) {
	check(t, listed(
		page("docs/a.md", "# The *Plan*", "text", "## Run `mason sync` &amp; [go](x.md)", "#", "Set up", "the_box", "---"),
		page("b.md", "> ## Caf\u00e9 2: <b>no</b> \\*stars\\* ![pic](p.png) ##"),
	),
		"docs/a.md#the-plan | heading | # The *Plan*",
		"docs/a.md#run-mason-sync--go | heading | ## Run `mason sync` &amp; [go](x.md)",
		"docs/a.md# | heading | #",
		"docs/a.md#set-up-the_box | heading | ## Set up the_box",
		"b.md#caf\u00e9-2-no-stars- | heading | ## Caf\u00e9 2: <b>no</b> \\*stars\\* ![pic](p.png)",
	)
}

func TestALineThatOnlyLooksLikeAHeading(t *testing.T) {
	check(t, listed(page("a.md",
		"---", "title: x", "---", "# Real", "```sh", "# a comment", "```", "", "    # indented", "#hashtag")),
		"a.md#real | heading | # Real",
	)
}

func TestHeadingsWithTheSameTextGetDifferentNames(t *testing.T) {
	check(t, listed(page("a.md", "# Use", "# Use", "# Use-1", "# Use")),
		"a.md#use | heading | # Use",
		"a.md#use-1 | heading | # Use",
		"a.md#use-1-1 | heading | # Use-1",
		"a.md#use-2 | heading | # Use",
	)
}

func TestWhatAnAgentOrASkillDeclares(t *testing.T) {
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
			"---", "allowed-tools: Read", "description: Promotes.", "when_to_use: |", "  When asked.", "  Only then.",
			"disable-model-invocation: true", "user-invocable: false", "---", "# Promote"),
			[]string{
				"skills/promote/SKILL.md | skill | name: promote; allowed-tools: Read; description: Promotes.; " +
					"when_to_use: When asked. Only then.; disable-model-invocation: true; user-invocable: false",
				"skills/promote/SKILL.md#promote | heading | # Promote",
			}},
	} {
		t.Run(c.kind, func(t *testing.T) { check(t, listed(c.page), c.want...) })
	}
}

func TestAnAgentThatListsNoTools(t *testing.T) {
	check(t, listed(page("agents/a.md", "---", "name: a", "description: Does it.", "tools:", "---")),
		"agents/a.md | agent | name: a; description: Does it.")
}

func TestToolsGivenAsAList(t *testing.T) {
	check(t, listed(page("agents/a.md", "---", "name: a", "tools:", "  - Read", "  - Bash", "---")),
		"agents/a.md | agent | name: a; tools: Read, Bash")
}

func TestFrontMatterThatIsNotValidYAML(t *testing.T) {
	check(t, listed(page("agents/a.md",
		"---", "name: a", "description: Drafts: a plan.", "tools: Read, Edit", "skills:", "  - x: y", "---")),
		"agents/a.md | agent | name: a; tools: Read, Edit; description: Drafts: a plan.")
}

func TestPagesThatAreNeitherAgentNorSkill(t *testing.T) {
	check(t, listed(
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
	if before[0] != after[0] || before[1] == after[1] || before[2] != after[2] {
		t.Errorf("hashes before %v, after %v; want only the second to change", before, after)
	}
}

func TestTheTableParses(t *testing.T) {
	var b bytes.Buffer
	table := mdsymbols.Build([]docscheck.Page{
		page("agents/a.md", "---", "name: a", "---", "# A \x7f \"quoted\"", "#"),
		page("skills/s/SKILL.md", "---", "---", "## B"),
		page("SKILL.md", "---", "---"),
	})
	if err := table.Write(&b); err != nil {
		t.Fatal(err)
	}
	got, ds := symbols.Parse("t.json", b.Bytes())
	if len(ds) != 0 {
		t.Fatalf("diagnostics: %v", ds)
	}
	if got.Language != "markdown" || len(got.Symbols) != len(table.Symbols) {
		t.Errorf("got %s with %d symbols, want markdown with %d", got.Language, len(got.Symbols), len(table.Symbols))
	}
}
