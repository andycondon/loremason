package pluginlint

import (
	"slices"
	"strings"
	"testing"
)

// ---- unknownAgents ----
// ---- bareAgents ----

func TestAgentChecks(t *testing.T) {
	files := shipping([]string{"alpha", "beta"}, map[string]string{
		"alpha/agents/helper.md":      "---\nname: helper\nagent: nowhere\n---\n",
		"alpha/skills/one/SKILL.md":   "---\nname: one\nagent: alpha:helper\n---\n",
		"alpha/skills/two/SKILL.md":   "---\nname: two\nagent: alpha:ghost\n---\n",
		"alpha/skills/three/SKILL.md": "---\nname: three\nagent: gamma:helper\n---\n",
		"alpha/skills/four/SKILL.md":  "---\nname: four\nagent: \"alpha:helper\"\n---\n",
		"alpha/skills/five/SKILL.md":  "---\nname: five\ncontext: fork\nagent: helper\n---\n",
		"alpha/skills/six/SKILL.md":   "---\nname: six\nagent: 'helper'\n---\n",
		"alpha/skills/seven/SKILL.md": "---\nname: seven\nagent: alpha:one\n---\n",
		"alpha/skills/nine/SKILL.md":  "---\nname: nine\ndescription: a: b\nagent: ghost\n---\n",
		"beta/skills/x/SKILL.md":      "---\nname: x\nagent: alpha:helper\n---\n",
	})
	got := places(Lint(Input{Repo: load(t, files)}))
	want := []string{
		"alpha/skills/five/SKILL.md:4 bare-agent",
		"alpha/skills/nine/SKILL.md:4 bare-agent",
		"alpha/skills/seven/SKILL.md:3 unknown-agent",
		"alpha/skills/six/SKILL.md:3 bare-agent",
		"alpha/skills/three/SKILL.md:3 unknown-agent",
		"alpha/skills/two/SKILL.md:3 unknown-agent",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestAgentCheckMessages(t *testing.T) {
	tests := []struct {
		agent  string
		want   string
		prefix bool
	}{
		{"alpha:ghost", "agent: alpha:ghost names no agent the alpha plugin ships", false},
		{"alpha:helpr", "agent: alpha:helpr names no agent the alpha plugin ships; did you mean `alpha:helper`?", false},
		{"gamma:helper", "agent: gamma:helper names the plugin gamma, which the repo doesn't ship", true},
		{"helper", "agent: helper is a bare agent name, with no plugin prefix; write it as <plugin>:helper; did you mean `alpha:helper`?", false},
		{"nobody", "agent: nobody is a bare agent name, with no plugin prefix; write it as <plugin>:nobody", false},
	}
	for _, tt := range tests {
		t.Run(tt.agent, func(t *testing.T) {
			files := shipping([]string{"alpha"}, map[string]string{
				"alpha/agents/helper.md":  "x",
				"alpha/skills/s/SKILL.md": "---\nname: s\nagent: " + tt.agent + "\n---\n",
			})
			ps := Lint(Input{Repo: load(t, files)})
			if len(ps) != 1 {
				t.Fatalf("got %v, want one problem", ps)
			}
			if (tt.prefix && !strings.HasPrefix(ps[0].Msg, tt.want)) || (!tt.prefix && ps[0].Msg != tt.want) {
				t.Errorf("Msg = %q, want %q", ps[0].Msg, tt.want)
			}
			if tt.agent == "alpha:ghost" {
				const s = "alpha/skills/s/SKILL.md:3: unknown-agent: agent: alpha:ghost names no agent the alpha plugin ships"
				if ps[0].String() != s {
					t.Errorf("String = %q, want %q", ps[0].String(), s)
				}
			}
		})
	}
}
