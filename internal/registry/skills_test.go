package registry

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The marketplace, .claude-plugin/marketplace.json, lists the plugins, each
// with a source folder holding .claude-plugin/plugin.json under the same
// name, skills/<name>/SKILL.md and agents/<name>.md. The core plugin is the
// one named as the marketplace is (loremason); every other plugin is a pack.

// shippedPlugin is one plugin's name, folder and the skills and agents it
// ships, and whether it is the core.
type shippedPlugin struct {
	name   string
	dir    string
	core   bool
	skills []string
	agents []string
}

// readMarketplace reads the marketplace under root and the plugins it lists.
// It returns one problem per entry whose source folder has no plugin.json
// naming it, and per plugin folder the marketplace doesn't list.
func readMarketplace(t *testing.T, root string) ([]shippedPlugin, []string) {
	t.Helper()
	path := filepath.Join(root, ".claude-plugin", "marketplace.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Name    string `json:"name"`
		Plugins []struct {
			Name   string `json:"name"`
			Source string `json:"source"`
		} `json:"plugins"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, []string{fmt.Sprintf("%s: %v", path, err)}
	}
	var plugins []shippedPlugin
	var problems []string
	listed := map[string]bool{}
	for _, entry := range m.Plugins {
		dir := filepath.Join(root, filepath.FromSlash(entry.Source))
		listed[dir] = true
		manifest := filepath.Join(dir, ".claude-plugin", "plugin.json")
		raw, err := os.ReadFile(manifest)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: the %s plugin's source %s has no .claude-plugin/plugin.json", path, entry.Name, entry.Source))
			continue
		}
		var pj struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(raw, &pj); err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", manifest, err))
			continue
		}
		if pj.Name != entry.Name {
			problems = append(problems, fmt.Sprintf("%s lists the plugin %s at %s, whose plugin.json names it %q", path, entry.Name, entry.Source, pj.Name))
			continue
		}
		p := shippedPlugin{name: entry.Name, dir: dir, core: entry.Name == m.Name}
		skills, _ := filepath.Glob(filepath.Join(dir, "skills", "*", "SKILL.md"))
		for _, s := range skills {
			p.skills = append(p.skills, filepath.Base(filepath.Dir(s)))
		}
		agents, _ := filepath.Glob(filepath.Join(dir, "agents", "*.md"))
		for _, a := range agents {
			p.agents = append(p.agents, strings.TrimSuffix(filepath.Base(a), ".md"))
		}
		plugins = append(plugins, p)
	}
	if !slices.ContainsFunc(plugins, func(p shippedPlugin) bool { return p.core }) {
		problems = append(problems, fmt.Sprintf("%s lists no plugin named %s, the core", path, m.Name))
	}
	manifests, _ := filepath.Glob(filepath.Join(root, "plugins", "*", ".claude-plugin", "plugin.json"))
	for _, manifest := range manifests {
		if dir := filepath.Dir(filepath.Dir(manifest)); !listed[dir] {
			rel, _ := filepath.Rel(root, dir)
			problems = append(problems, fmt.Sprintf("%s doesn't list the plugin in %s", path, filepath.ToSlash(rel)))
		}
	}
	return plugins, problems
}

// loadPlugins is readMarketplace for a tree whose marketplace must be sound.
func loadPlugins(t *testing.T, root string) []shippedPlugin {
	t.Helper()
	plugins, problems := readMarketplace(t, root)
	if len(problems) > 0 {
		t.Fatal(strings.Join(problems, "\n"))
	}
	return plugins
}

func findPlugin(plugins []shippedPlugin, name string) (shippedPlugin, bool) {
	for _, p := range plugins {
		if p.name == name {
			return p, true
		}
	}
	return shippedPlugin{}, false
}

// prefixed is <plugin>:<name>, after an optional slash (a slash command), in
// backticks or not. refs filters its matches.
var prefixed = regexp.MustCompile(`/?([a-z][a-z0-9-]*):([a-z][a-z0-9-]*)`)

// bareName is a name followed, past any closing backtick or emphasis, by
// " agent". bareAgents filters its matches.
var bareName = regexp.MustCompile("([a-z][a-z0-9-]*)[`*_]* agent")

// ref is one <plugin>:<name> found in a text, and whether the text names it
// as an agent (" agent" follows it).
type ref struct {
	owner, name string
	asAgent     bool
}

// isWordByte reports whether b can continue a name, a path or a host, so a
// match next to it is part of something longer.
func isWordByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || strings.IndexByte("_-.:/@", b) >= 0
}

// followedByAgent reports whether rest starts, past any closing backticks or
// emphasis, with the word "agent".
func followedByAgent(rest string) bool {
	rest = strings.TrimLeft(rest, "`*_")
	after, ok := strings.CutPrefix(rest, " agent")
	return ok && (after == "" || !(after[0] >= 'a' && after[0] <= 'z'))
}

// refs returns every <plugin>:<name> in text that stands on its own: not part
// of a longer word, host or path (as in `loremason:docs/conventions.md`).
func refs(text string) []ref {
	var found []ref
	for _, m := range prefixed.FindAllStringSubmatchIndex(text, -1) {
		start, end := m[0], m[1]
		if start > 0 && isWordByte(text[start-1]) {
			continue
		}
		rest := text[end:]
		if rest != "" && (isWordByte(rest[0]) && rest[0] != '.' && rest[0] != ':' || rest[0] == '/') {
			continue
		}
		if len(rest) > 1 && rest[0] == '.' && isWordByte(rest[1]) && rest[1] != '.' {
			continue // a file name: loremason:README.md
		}
		found = append(found, ref{owner: text[m[2]:m[3]], name: text[m[4]:m[5]], asAgent: followedByAgent(rest)})
	}
	return found
}

// bareAgents returns the names in text written as an agent with no plugin
// prefix: a backticked name followed by " agent", or any name a plugin ships
// as an agent followed by " agent".
func bareAgents(text string, plugins []shippedPlugin) []string {
	var found []string
	for _, m := range bareName.FindAllStringSubmatchIndex(text, -1) {
		start, end := m[2], m[3]
		if start > 0 && isWordByte(text[start-1]) {
			continue // a prefixed reference, which refs checks
		}
		name := text[start:end]
		backticked := start > 0 && text[start-1] == '`' || end < len(text) && text[end] == '`'
		shipped := slices.ContainsFunc(plugins, func(p shippedPlugin) bool { return slices.Contains(p.agents, name) })
		if backticked || shipped {
			found = append(found, name)
		}
	}
	return found
}

// splitFrontmatter returns a skill's or agent's frontmatter (the lines between
// the first two `---` lines) and the body after it.
func splitFrontmatter(t *testing.T, path, text string) (front, body string) {
	t.Helper()
	rest, ok := strings.CutPrefix(text, "---\n")
	if !ok {
		t.Fatalf("%s has no frontmatter", path)
	}
	front, body, ok = strings.Cut(rest, "\n---\n")
	if !ok {
		front, ok = strings.CutSuffix(rest, "\n---")
		if !ok {
			t.Fatalf("%s has no end to its frontmatter", path)
		}
	}
	return front, body
}

// pluginRefProblems checks every skill and agent of every plugin and returns
// one line per problem, each naming the file's path and the reference. A
// skill's agent: line must name a shipped agent with its plugin's prefix. In
// the rest of the file, every <plugin>:<name> under a plugin's name must name
// a skill or agent of it, and any <prefix>:<name> agent a shipped agent. A
// body (not the description) names no agent by its bare name.
func pluginRefProblems(t *testing.T, plugins []shippedPlugin) []string {
	t.Helper()
	var problems []string
	for _, p := range plugins {
		var files []string
		for _, skill := range p.skills {
			files = append(files, filepath.Join(p.dir, "skills", skill, "SKILL.md"))
		}
		for _, agent := range p.agents {
			files = append(files, filepath.Join(p.dir, "agents", agent+".md"))
		}
		for _, path := range files {
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			front, body := splitFrontmatter(t, path, string(raw))
			var kept []string
			for _, line := range strings.Split(front, "\n") {
				value, isAgent := strings.CutPrefix(line, "agent:")
				if !isAgent {
					kept = append(kept, line)
					continue
				}
				agent := unquote(strings.TrimSpace(value))
				owner, name, found := strings.Cut(agent, ":")
				if !found {
					problems = append(problems, fmt.Sprintf("%s: agent: %q is a bare agent name; it doesn't resolve in a plugin skill, so the fork runs a general agent. Use agent: <plugin>:%s", path, agent, agent))
				} else {
					problems = append(problems, agentProblems(plugins, p, path, owner, name)...)
				}
			}
			for _, r := range refs(strings.Join(kept, "\n") + "\n" + body) {
				target, known := findPlugin(plugins, r.owner)
				switch {
				case r.asAgent, known && slices.Contains(target.agents, r.name):
					problems = append(problems, agentProblems(plugins, p, path, r.owner, r.name)...)
				case !known, slices.Contains(target.skills, r.name):
				default:
					problems = append(problems, fmt.Sprintf("%s names %s:%s, which is neither a skill nor an agent of the %s plugin", path, r.owner, r.name, r.owner))
				}
			}
			for _, name := range bareAgents(body, plugins) {
				problems = append(problems, fmt.Sprintf("%s names the %s agent by its bare name; name it as <plugin>:%s", path, name, name))
			}
		}
	}
	return problems
}

// agentProblems checks one reference, from a file of plugin from at path, to
// owner's agent name: the agent exists, and the core names no pack's agent
// and a pack no other pack's.
func agentProblems(plugins []shippedPlugin, from shippedPlugin, path, owner, name string) []string {
	ref := owner + ":" + name
	target, ok := findPlugin(plugins, owner)
	if !ok || !slices.Contains(target.agents, name) {
		return []string{fmt.Sprintf("%s names the agent %s, which no plugin ships", path, ref)}
	}
	switch {
	case target.name == from.name, target.core:
		return nil
	case from.core:
		return []string{fmt.Sprintf("%s is in the core and names the agent %s, which only the %s pack ships", path, ref, owner)}
	default:
		return []string{fmt.Sprintf("%s is in the %s pack and names the agent %s, which only the %s pack ships", path, from.name, ref, owner)}
	}
}

// docRefProblems runs the stale-prefix rule over the given files: every
// <plugin>:<name> under a plugin's name names a skill or an agent of that
// plugin, and every <prefix>:<name> agent a shipped agent.
func docRefProblems(t *testing.T, plugins []shippedPlugin, files []string) []string {
	t.Helper()
	var problems []string
	for _, path := range files {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range refs(string(raw)) {
			target, known := findPlugin(plugins, r.owner)
			if !known && !r.asAgent {
				continue
			}
			if known && (slices.Contains(target.skills, r.name) || slices.Contains(target.agents, r.name)) {
				continue
			}
			problems = append(problems, fmt.Sprintf("%s names %s:%s, which is neither a skill nor an agent of the %s plugin", path, r.owner, r.name, r.owner))
		}
	}
	return problems
}

// docFiles returns README.md, CLAUDE.md and every .md file under docs/ in
// root.
func docFiles(t *testing.T, root string) []string {
	t.Helper()
	files := []string{filepath.Join(root, "README.md"), filepath.Join(root, "CLAUDE.md")}
	err := filepath.WalkDir(filepath.Join(root, "docs"), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(path, ".md") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// TestShippedPluginsReferenceRealAgents runs the marketplace check and the
// reference rules over the real plugins, and the stale-prefix rule over the
// README, CLAUDE.md and docs.
func TestShippedPluginsReferenceRealAgents(t *testing.T) {
	root := filepath.Join("..", "..")
	plugins, problems := readMarketplace(t, root)
	for _, problem := range problems {
		t.Error(problem)
	}
	if len(plugins) < 2 {
		t.Fatalf("the marketplace lists %d plugins, want the core and its packs", len(plugins))
	}
	forks := 0
	for _, p := range plugins {
		for _, s := range p.skills {
			if _, ok := frontmatterAgent(t, filepath.Join(p.dir, "skills", s, "SKILL.md")); ok {
				forks++
			}
		}
	}
	if forks == 0 {
		t.Fatal("no skill has an agent: line, so the fork check checked nothing")
	}
	for _, problem := range pluginRefProblems(t, plugins) {
		t.Error(problem)
	}
	for _, problem := range docRefProblems(t, plugins, docFiles(t, root)) {
		t.Error(problem)
	}
}

// fakeTree writes a marketplace and its plugins under a temp root: core is the
// loremason plugin, with the agent reviewer; foreman has the agent planner
// and sparky the agent checker. files maps "<folder>/<skill>" to a SKILL.md's
// text, and "<folder>/agents/<name>" to an agent's.
func fakeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	write := func(rel, text string) {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".claude-plugin/marketplace.json", `{"name": "loremason", "plugins": [
		{"name": "loremason", "source": "./plugins/core"},
		{"name": "foreman", "source": "./plugins/foreman"},
		{"name": "sparky", "source": "./plugins/sparky"}]}`)
	for folder, plugin := range map[string]struct{ name, agent string }{
		"core":    {"loremason", "reviewer"},
		"foreman": {"foreman", "planner"},
		"sparky":  {"sparky", "checker"},
	} {
		write("plugins/"+folder+"/.claude-plugin/plugin.json", `{"name": "`+plugin.name+`"}`)
		write("plugins/"+folder+"/agents/"+plugin.agent+".md", "---\nname: "+plugin.agent+"\n---\n")
	}
	for rel, text := range files {
		folder, rest, _ := strings.Cut(rel, "/")
		if agent, ok := strings.CutPrefix(rest, "agents/"); ok {
			write("plugins/"+folder+"/agents/"+agent+".md", text)
			continue
		}
		write("plugins/"+folder+"/skills/"+rest+"/SKILL.md", text)
	}
	return root
}

func forking(agent string) string {
	return "---\nname: x\ncontext: fork\nagent: " + agent + "\n---\n\nBody.\n"
}

func saying(body string) string {
	return "---\nname: x\n---\n\n" + body + "\n"
}

func TestSkillReferenceRules(t *testing.T) {
	for _, tc := range []struct {
		name  string
		files map[string]string
		want  []string // each must appear in one problem line; none means no problems
	}{
		{
			name:  "an agent no plugin ships",
			files: map[string]string{"foreman/draft": forking("foreman:drafter")},
			want:  []string{"plugins/foreman/skills/draft/SKILL.md", "foreman:drafter", "no plugin ships"},
		},
		{
			name:  "an agent no plugin ships, named in the body",
			files: map[string]string{"core/intake": saying("Start the `loremason:intake` agent.")},
			want:  []string{"plugins/core/skills/intake/SKILL.md", "loremason:intake", "no plugin ships"},
		},
		{
			name:  "an agent under a prefix no plugin has",
			files: map[string]string{"core/build": saying("Start the `wright:builder` agent.")},
			want:  []string{"plugins/core/skills/build/SKILL.md", "wright:builder", "no plugin ships"},
		},
		{
			name:  "a core skill names a pack's agent",
			files: map[string]string{"core/plan": forking("foreman:planner")},
			want:  []string{"plugins/core/skills/plan/SKILL.md", "foreman:planner", "in the core"},
		},
		{
			name:  "a core skill names a pack's agent in the body",
			files: map[string]string{"core/plan": saying("Start the `foreman:planner` agent.")},
			want:  []string{"plugins/core/skills/plan/SKILL.md", "foreman:planner", "in the core"},
		},
		{
			name:  "a core skill names a pack's agent without backticks",
			files: map[string]string{"core/plan": saying("Start the foreman:planner agent.")},
			want:  []string{"plugins/core/skills/plan/SKILL.md", "foreman:planner", "in the core"},
		},
		{
			name:  "a core agent names a pack's agent",
			files: map[string]string{"core/agents/helper": saying("Hand off to the `foreman:planner` agent.")},
			want:  []string{"plugins/core/agents/helper.md", "foreman:planner", "in the core"},
		},
		{
			name:  "one pack's skill names another pack's agent",
			files: map[string]string{"sparky/lens": saying("Start the `foreman:planner` agent.")},
			want:  []string{"plugins/sparky/skills/lens/SKILL.md", "foreman:planner", "sparky pack"},
		},
		{
			name:  "a bare agent name on the agent: line",
			files: map[string]string{"foreman/draft": forking("planner")},
			want:  []string{"plugins/foreman/skills/draft/SKILL.md", `"planner"`, "bare agent name"},
		},
		{
			name:  "a quoted agent: value is read as YAML reads it",
			files: map[string]string{"foreman/draft": forking(`"foreman:drafter"`)},
			want:  []string{"plugins/foreman/skills/draft/SKILL.md", "foreman:drafter", "no plugin ships"},
		},
		{
			name:  "a bare agent name in the body",
			files: map[string]string{"sparky/lens": saying("Start the `reviewer` agent.")},
			want:  []string{"plugins/sparky/skills/lens/SKILL.md", "reviewer agent", "bare name"},
		},
		{
			name:  "a shipped agent's bare name without backticks",
			files: map[string]string{"sparky/lens": saying("Start the reviewer agent.")},
			want:  []string{"plugins/sparky/skills/lens/SKILL.md", "reviewer agent", "bare name"},
		},
		{
			name:  "a bare agent name in bold",
			files: map[string]string{"foreman/draft": saying("Start the **`planner`** agent.")},
			want:  []string{"plugins/foreman/skills/draft/SKILL.md", "planner agent", "bare name"},
		},
		{
			name:  "a bare agent name in an agent's body",
			files: map[string]string{"foreman/agents/helper": saying("Then the `planner` agent.")},
			want:  []string{"plugins/foreman/agents/helper.md", "planner agent", "bare name"},
		},
		{
			name:  "a stale prefix",
			files: map[string]string{"core/new": saying("Use `loremason:draft` instead."), "foreman/draft": saying("")},
			want:  []string{"plugins/core/skills/new/SKILL.md", "loremason:draft", "neither a skill nor an agent"},
		},
		{
			name:  "a stale prefix without backticks",
			files: map[string]string{"core/new": saying("Use loremason:draft instead."), "foreman/draft": saying("")},
			want:  []string{"plugins/core/skills/new/SKILL.md", "loremason:draft", "neither a skill nor an agent"},
		},
		{
			name: "what a plugin may name",
			files: map[string]string{
				"core/new":              "---\nname: new\ndescription: Has the reviewer agent check it.\n---\n\nUse `foreman:draft`, from the foreman plugin. Start the `loremason:reviewer` agent, then loremason:reviewer again. Read loremason:docs/x.md and loremason:README.md, at https://example.com/a:b, or git@github.com:andy/loremason. Ask the intake agent; no agent.\n",
				"foreman/draft":         forking("foreman:planner") + "Then the `loremason:reviewer` agent, and `/foreman:draft <x>`.\n",
				"sparky/lens":           forking("'loremason:reviewer'") + "And the **`sparky:checker`** agent.\n",
				"foreman/agents/helper": saying("Hand off to the foreman:planner agent; see `/foreman:draft`."),
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			problems := pluginRefProblems(t, loadPlugins(t, fakeTree(t, tc.files)))
			if len(tc.want) == 0 {
				for _, p := range problems {
					t.Errorf("unexpected problem: %s", p)
				}
				return
			}
			if len(problems) != 1 {
				t.Fatalf("got %d problems, want 1:\n%s", len(problems), strings.Join(problems, "\n"))
			}
			for _, w := range tc.want {
				if !strings.Contains(filepath.ToSlash(problems[0]), w) {
					t.Errorf("problem %q doesn't contain %q", problems[0], w)
				}
			}
		})
	}
}

func TestDocStalePrefixRule(t *testing.T) {
	root := fakeTree(t, map[string]string{"foreman/draft": saying("")})
	doc := filepath.Join(root, "README.md")
	text := "Run `/foreman:draft <x>`, then the `loremason:reviewer` agent.\n" +
		"The old `loremason:draft` and `/loremason:planner <task>` are gone.\n" +
		"→ loremason:implementer checks it, and the wright:builder agent builds it.\n" +
		"`loremason:docs/x.md` is a path, as is loremason:docs/y.md; see https://example.com/x:y.\n"
	if err := os.WriteFile(doc, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	problems := docRefProblems(t, loadPlugins(t, root), []string{doc})
	want := []string{"loremason:draft", "loremason:planner", "loremason:implementer", "wright:builder"}
	if len(problems) != len(want) {
		t.Fatalf("problems = %q, want one each for %q", problems, want)
	}
	for i, w := range want {
		if !strings.Contains(problems[i], w) {
			t.Errorf("problem %d = %q, want it to name %s", i, problems[i], w)
		}
	}
}

func TestMarketplaceRule(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(t *testing.T, root string)
		want string
	}{
		{
			name: "invalid JSON",
			edit: func(t *testing.T, root string) { writeMarketplace(t, root, `{"name": `) },
			want: "marketplace.json: unexpected end of JSON input",
		},
		{
			name: "a source with no plugin",
			edit: func(t *testing.T, root string) {
				writeMarketplace(t, root, `{"name": "loremason", "plugins": [{"name": "loremason", "source": "./plugins/core"}, {"name": "foreman", "source": "./plugins/foremen"}, {"name": "sparky", "source": "./plugins/sparky"}]}`)
			},
			want: "the foreman plugin's source ./plugins/foremen has no .claude-plugin/plugin.json",
		},
		{
			name: "a source whose plugin.json names another plugin",
			edit: func(t *testing.T, root string) {
				writeMarketplace(t, root, `{"name": "loremason", "plugins": [{"name": "loremason", "source": "./plugins/core"}, {"name": "foreman", "source": "./plugins/sparky"}]}`)
			},
			want: `lists the plugin foreman at ./plugins/sparky, whose plugin.json names it "sparky"`,
		},
		{
			name: "a plugin folder the marketplace doesn't list",
			edit: func(t *testing.T, root string) {
				writeMarketplace(t, root, `{"name": "loremason", "plugins": [{"name": "loremason", "source": "./plugins/core"}, {"name": "foreman", "source": "./plugins/foreman"}]}`)
			},
			want: "doesn't list the plugin in plugins/sparky",
		},
		{
			name: "no core",
			edit: func(t *testing.T, root string) {
				writeMarketplace(t, root, `{"name": "lore", "plugins": [{"name": "loremason", "source": "./plugins/core"}, {"name": "foreman", "source": "./plugins/foreman"}, {"name": "sparky", "source": "./plugins/sparky"}]}`)
			},
			want: "lists no plugin named lore, the core",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := fakeTree(t, nil)
			if _, problems := readMarketplace(t, root); len(problems) > 0 {
				t.Fatalf("the fake tree has problems before the edit: %q", problems)
			}
			tc.edit(t, root)
			_, problems := readMarketplace(t, root)
			if !slices.ContainsFunc(problems, func(p string) bool { return strings.Contains(p, tc.want) }) {
				t.Errorf("problems = %q, want one containing %q", problems, tc.want)
			}
		})
	}
}

func writeMarketplace(t *testing.T, root, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, ".claude-plugin", "marketplace.json"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// unquote returns a YAML scalar's value: s without one pair of matching
// double or single quotes around it.
func unquote(s string) string {
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		return s[1 : len(s)-1]
	}
	return s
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
			return unquote(strings.TrimSpace(value)), true
		}
	}
	return "", false
}
