package pluginlint

import "testing"

// ---- Repo.Plugin ----

func TestRepoPlugin(t *testing.T) {
	r := load(t, map[string]string{
		".claude-plugin/marketplace.json":  marketplace(entry("alpha", "./alpha")),
		"alpha/.claude-plugin/plugin.json": `{"name": "alpha"}`,
	})
	if p := r.Plugin("alpha"); p == nil || p.Dir != "alpha" {
		t.Errorf("Plugin(alpha) = %+v, want the plugin in alpha", p)
	}
	if p := r.Plugin("beta"); p != nil {
		t.Errorf("Plugin(beta) = %+v, want nil", p)
	}
}

// ---- Ref ----

func TestRefString(t *testing.T) {
	if got := (Ref{"a", "b"}).String(); got != "a:b" {
		t.Errorf("String = %q, want a:b", got)
	}
}

// ---- Repo.Resolve ----

func TestResolve(t *testing.T) {
	r := load(t, map[string]string{
		".claude-plugin/marketplace.json":  marketplace(entry("alpha", "./alpha")),
		"alpha/.claude-plugin/plugin.json": `{"name": "alpha"}`,
		"alpha/skills/draft/SKILL.md":      "x",
		"alpha/agents/checker.md":          "x",
		"alpha/skills/both/SKILL.md":       "x",
		"alpha/agents/both.md":             "x",
	})
	tests := []struct {
		ref                          Ref
		plugin, skill, agent, wanted bool
		skillPath, agentPath         string
	}{
		{Ref{"alpha", "draft"}, true, true, false, true, "alpha/skills/draft/SKILL.md", ""},
		{Ref{"alpha", "checker"}, true, false, true, true, "", "alpha/agents/checker.md"},
		{Ref{"alpha", "both"}, true, true, true, true, "alpha/skills/both/SKILL.md", "alpha/agents/both.md"},
		{Ref{"alpha", "nothing"}, true, false, false, false, "", ""},
		{Ref{"beta", "draft"}, false, false, false, false, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.ref.String(), func(t *testing.T) {
			got := r.Resolve(tt.ref)
			if (got.Plugin != nil) != tt.plugin || (got.Skill != nil) != tt.skill || (got.Agent != nil) != tt.agent {
				t.Fatalf("Resolve = %+v, want plugin %v skill %v agent %v", got, tt.plugin, tt.skill, tt.agent)
			}
			if got.Skill != nil && got.Skill.Path != tt.skillPath {
				t.Errorf("Skill.Path = %q, want %q", got.Skill.Path, tt.skillPath)
			}
			if got.Agent != nil && got.Agent.Path != tt.agentPath {
				t.Errorf("Agent.Path = %q, want %q", got.Agent.Path, tt.agentPath)
			}
			if got.Resolves() != tt.wanted {
				t.Errorf("Resolves = %v, want %v", got.Resolves(), tt.wanted)
			}
		})
	}
}
