package registry

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// backticked is a name in backticks.
var backticked = regexp.MustCompile("`([a-z][a-z0-9-]*)`")

// readmeRowProblems checks the README's table of plugins: each plugin has a
// row starting with its name in backticks, whose "the skill(s)" part names
// exactly the skills it ships and whose "the agent(s)" part exactly its
// agents. It returns one line per problem.
func readmeRowProblems(readme string, plugins []shippedPlugin) []string {
	var problems []string
	lines := strings.Split(readme, "\n")
	for _, p := range plugins {
		i := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "| `"+p.name+"`") })
		if i < 0 {
			problems = append(problems, fmt.Sprintf("the README's table of plugins has no row for %s", p.name))
			continue
		}
		cells := strings.Split(lines[i], "|")
		if len(cells) < 3 {
			problems = append(problems, fmt.Sprintf("the README's row for %s has no cell for what it brings", p.name))
			continue
		}
		var skills, agents []string
		for _, part := range strings.Split(cells[2], ";") {
			part = strings.TrimSpace(part)
			var names []string
			for _, m := range backticked.FindAllStringSubmatch(part, -1) {
				names = append(names, m[1])
			}
			switch {
			case strings.HasPrefix(part, "the skill"):
				skills = append(skills, names...)
			case strings.HasPrefix(part, "the agent"):
				agents = append(agents, names...)
			}
		}
		problems = append(problems, listProblems(p.name, "skills", skills, p.skills)...)
		problems = append(problems, listProblems(p.name, "agents", agents, p.agents)...)
	}
	return problems
}

// listProblems compares the names a README row lists with those a plugin
// ships.
func listProblems(plugin, kind string, listed, shipped []string) []string {
	var problems []string
	for _, n := range shipped {
		if !slices.Contains(listed, n) {
			problems = append(problems, fmt.Sprintf("the README's row for %s doesn't list its %s %s", plugin, kind, n))
		}
	}
	for _, n := range listed {
		if !slices.Contains(shipped, n) {
			problems = append(problems, fmt.Sprintf("the README's row for %s lists %s %s, which it doesn't ship", plugin, kind, n))
		}
	}
	return problems
}

// TestReadmeListsEachPluginsSkillsAndAgents checks the real README against the
// real plugins.
func TestReadmeListsEachPluginsSkillsAndAgents(t *testing.T) {
	root := filepath.Join("..", "..")
	raw, err := os.ReadFile(filepath.Join(root, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, problem := range readmeRowProblems(string(raw), loadPlugins(t, root)) {
		t.Error(problem)
	}
}

func TestReadmeRowRule(t *testing.T) {
	plugins := []shippedPlugin{
		{name: "loremason", core: true, skills: []string{"new-task", "record-decision"}, agents: []string{"reviewer"}},
		{name: "sparky", skills: []string{"review-design"}},
	}
	for _, tc := range []struct {
		name, readme string
		want         []string
	}{
		{
			name:   "every row matches",
			readme: "| `loremason` (the core) | the skills `new-task` and `record-decision`; the agent `reviewer`; the hook |\n| `sparky` | the skill `review-design` |\n",
		},
		{
			name:   "a skill left out and one too many",
			readme: "| `loremason` | the skills `new-task` and `record-finding`; the agent `reviewer` |\n| `sparky` | the skill `review-design` |\n",
			want:   []string{"doesn't list its skills record-decision", "lists skills record-finding, which it doesn't ship"},
		},
		{
			name:   "no row",
			readme: "| `loremason` | the skills `new-task` and `record-decision`; the agent `reviewer` |\n",
			want:   []string{"no row for sparky"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			problems := readmeRowProblems(tc.readme, plugins)
			if len(problems) != len(tc.want) {
				t.Fatalf("problems = %q, want %d", problems, len(tc.want))
			}
			for i, w := range tc.want {
				if !strings.Contains(problems[i], w) {
					t.Errorf("problem %d = %q, want it to contain %q", i, problems[i], w)
				}
			}
		})
	}
}

// TestDraftTaskNamesRecordDecision checks that the core ships record-decision
// and that foreman's draft-task and group-findings name it. It proves the skill
// is named, not how the prose routes decisions through it. group-findings also
// reads mason show's link headings, which cmd/mason's TestShowEndsWithTheLinkLists
// pins down; this checks it still names them.
func TestDraftTaskNamesRecordDecision(t *testing.T) {
	root := filepath.Join("..", "..")
	plugins := loadPlugins(t, root)
	i := slices.IndexFunc(plugins, func(p shippedPlugin) bool { return p.core })
	if i < 0 {
		t.Fatal("the marketplace marks no plugin as the core")
	}
	core := plugins[i]
	if !slices.Contains(core.skills, "record-decision") {
		t.Fatalf("the core ships the skills %q, want record-decision among them", core.skills)
	}
	foreman, ok := findPlugin(plugins, "foreman")
	if !ok {
		t.Fatal("the marketplace lists no foreman plugin")
	}
	for _, skill := range []string{"draft-task", "group-findings"} {
		raw, err := os.ReadFile(filepath.Join(foreman.dir, "skills", skill, "SKILL.md"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), "`loremason:record-decision`") {
			t.Errorf("%s doesn't name `loremason:record-decision` for the decisions it proposes", skill)
		}
		if skill == "group-findings" && !strings.Contains(string(raw), "/^links (in|out):$/") {
			t.Error("group-findings no longer matches mason show's `links in:` and `links out:` headings")
		}
	}
}

// TestCaptureIdeaIsCoreAndNamed checks that the core ships capture-idea, that
// it names no pack (so it works with the core alone), and that the
// conventions' Idea bullet links to it. It proves the skill is named, not how
// its prose runs. TestReadmeSkillsTableHasEachSkill covers its README row.
func TestCaptureIdeaIsCoreAndNamed(t *testing.T) {
	root := filepath.Join("..", "..")
	plugins := loadPlugins(t, root)
	i := slices.IndexFunc(plugins, func(p shippedPlugin) bool { return p.core })
	if i < 0 {
		t.Fatal("the marketplace marks no plugin as the core")
	}
	core := plugins[i]
	if !slices.Contains(core.skills, "capture-idea") {
		t.Fatalf("the core ships the skills %q, want capture-idea among them", core.skills)
	}
	raw, err := os.ReadFile(filepath.Join(core.dir, "skills", "capture-idea", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range refs(string(raw)) {
		if r.owner != core.name {
			t.Errorf("capture-idea names %s:%s, from a pack; it must work with the core alone", r.owner, r.name)
		}
	}
	conventions, err := os.ReadFile(filepath.Join(root, "docs", "conventions.md"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(conventions), "\n")
	j := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "- **Idea:**") })
	if j < 0 {
		t.Fatal("the conventions have no Idea bullet")
	}
	if !strings.Contains(lines[j], "with the [`capture-idea`](../plugins/core/skills/capture-idea/SKILL.md) skill") {
		t.Error("the conventions' Idea bullet doesn't name the capture-idea skill as the way to record an idea")
	}
}

// skillsTableProblems checks the README's skills table: each shipped skill has
// a row starting with `<plugin>:<skill>` in backticks, and each row names a
// shipped skill. It returns one line per problem.
func skillsTableProblems(readme string, plugins []shippedPlugin) []string {
	var problems []string
	lines := strings.Split(readme, "\n")
	start := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "| Skill |") })
	if start < 0 {
		return []string{"the README has no skills table"}
	}
	var rows []string
	for _, l := range lines[start+2:] {
		if !strings.HasPrefix(l, "|") {
			break
		}
		cells := strings.Split(l, "|")
		rows = append(rows, strings.Trim(strings.TrimSpace(cells[1]), "`"))
	}
	var shipped []string
	for _, p := range plugins {
		for _, s := range p.skills {
			shipped = append(shipped, p.name+":"+s)
		}
	}
	for _, s := range shipped {
		if !slices.Contains(rows, s) {
			problems = append(problems, fmt.Sprintf("the README's skills table has no row for %s", s))
		}
	}
	for _, r := range rows {
		if !slices.Contains(shipped, r) {
			problems = append(problems, fmt.Sprintf("the README's skills table has a row for %s, which no plugin ships", r))
		}
	}
	return problems
}

// TestReadmeSkillsTableHasEachSkill checks the real README's skills table
// against the real plugins.
func TestReadmeSkillsTableHasEachSkill(t *testing.T) {
	root := filepath.Join("..", "..")
	raw, err := os.ReadFile(filepath.Join(root, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, problem := range skillsTableProblems(string(raw), loadPlugins(t, root)) {
		t.Error(problem)
	}
}

func TestSkillsTableRule(t *testing.T) {
	plugins := []shippedPlugin{
		{name: "loremason", core: true, skills: []string{"new-task", "capture-idea"}},
		{name: "sparky", skills: []string{"review-design"}},
	}
	head := "| Skill | Ask for example | Writes |\n|---|---|---|\n"
	for _, tc := range []struct {
		name, readme string
		want         []string
	}{
		{
			name:   "every skill has a row",
			readme: head + "| `loremason:new-task` | x | y |\n| `sparky:review-design` | x | y |\n| `loremason:capture-idea` | x | y |\n\nAfter.\n| `loremason:gone` | not in the table |\n",
		},
		{
			name:   "a skill with no row and a row with no skill",
			readme: head + "| `loremason:new-task` | x | y |\n| `sparky:review-design` | x | y |\n| `loremason:capture-ideas` | x | y |\n",
			want:   []string{"no row for loremason:capture-idea", "row for loremason:capture-ideas, which no plugin ships"},
		},
		{
			name:   "no table",
			readme: "| Plugin | Brings |\n",
			want:   []string{"no skills table"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			problems := skillsTableProblems(tc.readme, plugins)
			if len(problems) != len(tc.want) {
				t.Fatalf("problems = %q, want %d", problems, len(tc.want))
			}
			for i, w := range tc.want {
				if !strings.Contains(problems[i], w) {
					t.Errorf("problem %d = %q, want it to contain %q", i, problems[i], w)
				}
			}
		})
	}
}

// TestGateDocsNameTheCodeModelRefusals checks that the README's command-table
// row for mason gate and the implementation doc's gate row each name the
// refusal for a code model that isn't accepted and for one whose task was
// revised since.
func TestGateDocsNameTheCodeModelRefusals(t *testing.T) {
	root := filepath.Join("..", "..")
	for _, rel := range []string{"README.md", filepath.Join("docs", "context-graph", "03-implementation.md")} {
		raw, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(string(raw), "\n")
		i := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "| `mason gate ") })
		if i < 0 {
			t.Errorf("%s has no row for mason gate", rel)
			continue
		}
		for _, want := range []string{"code model isn't accepted", "revised since"} {
			if !strings.Contains(lines[i], want) {
				t.Errorf("%s's mason gate row doesn't say %q", rel, want)
			}
		}
	}
}
