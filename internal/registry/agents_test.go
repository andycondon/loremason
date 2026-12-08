package registry

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The agents name the task sections they read as `## Name`. This test keeps
// those names in agreement with the task type's sections in schema/types.yaml.
var agentSectionName = regexp.MustCompile("`## ([^`]+)`")

// TestAgentsNameTheTaskSections fails if an agent names a section the task
// type doesn't have, or doesn't name the sections a task is specified by.
func TestAgentsNameTheTaskSections(t *testing.T) {
	sections := typ(t, "task").Sections
	for _, name := range []string{"implementer", "planner"} {
		t.Run(name, func(t *testing.T) {
			body, err := os.ReadFile(filepath.Join("..", "..", "agents", name+".md"))
			if err != nil {
				t.Fatal(err)
			}
			var named []string
			for _, m := range agentSectionName.FindAllStringSubmatch(string(body), -1) {
				section := strings.TrimSpace(m[1])
				named = append(named, section)
				if !slices.ContainsFunc(sections, func(s string) bool {
					return strings.EqualFold(strings.TrimSpace(s), section)
				}) {
					t.Errorf("agents/%s.md names %q, which the task type doesn't have (task sections: %s)", name, section, strings.Join(sections, ", "))
				}
			}
			if len(named) == 0 {
				t.Fatalf("agents/%s.md names no task sections", name)
			}
			for _, required := range []string{"Intent", "Scope", "Acceptance criteria"} {
				if !slices.ContainsFunc(named, func(s string) bool { return strings.EqualFold(s, required) }) {
					t.Errorf("agents/%s.md doesn't name the task's %q section", name, required)
				}
			}
		})
	}

	// The template writes Notes, but the task type doesn't require it.
	allowed := append([]string{"Notes"}, typ(t, "task").Sections...)
	for _, file := range []string{
		"agents/task-drafter.md",
		"agents/task-reviewer.md",
		"skills/new-task/SKILL.md",
		"skills/draft-task/SKILL.md",
		"skills/review-task/SKILL.md",
	} {
		t.Run(file, func(t *testing.T) {
			body, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(file)))
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range agentSectionName.FindAllStringSubmatch(string(body), -1) {
				section := strings.TrimSpace(m[1])
				if !slices.ContainsFunc(allowed, func(s string) bool {
					return strings.EqualFold(strings.TrimSpace(s), section)
				}) {
					t.Errorf("%s names %q, which the task type doesn't have (task sections: %s, plus Notes)", file, section, strings.Join(typ(t, "task").Sections, ", "))
				}
			}
		})
	}
}

// The part type's Ratings guide line is the one rule for the label on each
// Ratings value. The two agents that apply it state its label sentences
// word for word. This test checks that each agent contains the guide line's
// label sentences word for word; it can't catch a contradicting sentence
// added elsewhere.
func TestPartAgentsStateTheRatingsLabelRule(t *testing.T) {
	guide := typ(t, "part").Body
	start := strings.Index(guide, "The label is what the sheet prints")
	end := strings.Index(guide, "A note follows in brackets")
	if start < 0 || end < start {
		t.Fatal("the part type's Ratings guide line has no label sentences")
	}
	rule := strings.TrimSpace(guide[start:end])
	for _, name := range []string{"part-intake", "part-spot-check"} {
		t.Run(name, func(t *testing.T) {
			body, err := os.ReadFile(filepath.Join("..", "..", "agents", name+".md"))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(body), rule) {
				t.Errorf("agents/%s.md doesn't state the Ratings guide line's label sentences word for word:\n%s", name, rule)
			}
		})
	}
}
