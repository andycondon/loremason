package registry

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSkillsForkIntoRealPluginAgents fails if a skill forks into an agent that
// the plugin doesn't ship. A skill's `agent:` names the agent it runs under;
// a bare name doesn't resolve in a plugin skill, so the fork runs a general
// agent without the plugin's rules. The name must be `loremason:<file>`, where
// <file> is a file in agents/.
func TestSkillsForkIntoRealPluginAgents(t *testing.T) {
	skills, err := filepath.Glob(filepath.Join("..", "..", "skills", "*", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if len(skills) == 0 {
		t.Fatal("no skills/*/SKILL.md files found")
	}
	found := 0
	for _, path := range skills {
		agent, ok := frontmatterAgent(t, path)
		if !ok {
			continue
		}
		found++
		t.Run(filepath.Base(filepath.Dir(path)), func(t *testing.T) {
			const prefix = "loremason:"
			if !strings.HasPrefix(agent, prefix) {
				t.Errorf("%s has agent: %q; a bare agent name doesn't resolve in a plugin skill, so the fork runs a general agent. Use agent: %s<name>", path, agent, prefix)
				return
			}
			rest := strings.TrimPrefix(agent, prefix)
			file := filepath.Join("..", "..", "agents", rest+".md")
			if _, err := os.Stat(file); err != nil {
				t.Errorf("%s has agent: %q, but agents/%s.md doesn't exist", path, agent, rest)
			}
		})
	}
	if found == 0 {
		t.Fatal("no skill has an agent: line, so the fork check checked nothing")
	}
}

// frontmatterAgent returns the value of the `agent:` line in a skill's
// frontmatter (the lines between the first two `---` lines), and whether
// there is one.
func frontmatterAgent(t *testing.T, path string) (string, bool) {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(body), "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		t.Fatalf("%s has no frontmatter", path)
	}
	for _, line := range lines[1:] {
		if strings.TrimSpace(line) == "---" {
			break
		}
		if value, ok := strings.CutPrefix(line, "agent:"); ok {
			return strings.TrimSpace(value), true
		}
	}
	return "", false
}
