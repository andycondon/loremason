// Package pluginlint reads the Claude Code plugins a repo ships, from its
// plugin marketplace, into a table of its plugins, skills and agents, for
// mason lint. It knows nothing of any repo it lints: a rule specific to one
// repo comes from that repo, never from this code. Lint runs mason lint's
// checks over the table; each is declared one of two kinds, in lint.go.
// LoadProfile reads the linted repo's own rules for mason lint from its lint
// profile, .mason-lint.yaml at its root, and refuses one it can't use before
// any check runs. Load also reads the references each shipped skill and agent
// holds: a skill's frontmatter agent: field, and the code spans of its frontmatter
// description: and its body (markdown.go); ReadScan reads those of the Markdown files the profile names
// to scan. ReadTables finds the Markdown tables the profile maps to what is
// shipped (markdown.go reads them).
package pluginlint

import (
	"strings"

	"github.com/andycondon/loremason/internal/diag"
	"github.com/andycondon/loremason/internal/record"
)

// Repo is a linted repo's plugin marketplace and what it ships, as Load reads it.
type Repo struct {
	Marketplace Marketplace
	// Folders is every plugin folder in the repo, sorted: each folder that
	// holds .claude-plugin/plugin.json, relative to the root ("." for the root
	// itself), found anywhere outside hidden folders (those whose name starts
	// with a dot, such as .git), listed or not.
	Folders []string
	// Plugins are the plugins the repo ships: one for each marketplace entry
	// whose source is a folder holding .claude-plugin/plugin.json, in the
	// marketplace's order.
	Plugins []*Plugin
}

// Marketplace is the repo's .claude-plugin/marketplace.json.
type Marketplace struct {
	Path       string  // MarketplacePath
	PluginRoot string  // its metadata.pluginRoot, the folder a source without ./ is under; "" when unset
	Entries    []Entry // its plugins array, in order
}

// Entry is one element of the marketplace's plugins array.
type Entry struct {
	Name     string    // its name
	Source   Source    // its source
	Line     int       // the line of marketplace.json the entry starts on
	Folder   string    // Source.Dir with its symlinks followed, as the folder is named in Repo.Folders; "" when Source names no folder, or a link on its way is absolute, leaves the repo or loops, which isn't followed
	Manifest *Manifest // the plugin.json in the folder Folder names; nil when Folder is "" or the folder holds none
}

// Source is where an entry says its plugin is.
type Source struct {
	Written string // as marketplace.json gives it: the string, or an object's JSON, compacted; "" when the entry has no source
	Dir     string // the folder it names, relative to the repo's root, cleaned, with forward slashes ("." for the root); "" when it names none
}

// IsPath reports whether the source names a folder in the repo: a string
// starting with ./, or another relative string under the marketplace's
// PluginRoot, that has no .. segment and, cleaned, stays inside the repo. Another source, such as
// a remote one, ships nothing this repo holds.
func (s Source) IsPath() bool { return s.Dir != "" }

// Manifest is a plugin folder's .claude-plugin/plugin.json.
type Manifest struct {
	Path string // relative to the repo's root
	Name string // its name field; "" when it has none
}

// Plugin is one plugin the repo ships: its folder, and the skills and agents in it.
type Plugin struct {
	Name   string // the marketplace entry's name, the prefix references use
	Dir    string // its folder, as the entry's Source.Dir
	Skills []Item // one per skills/<name>/SKILL.md, sorted by name
	Agents []Item // one per agents/<name>.md, sorted by name
}

// Field is a structured field's text, as YAML reads it, and where it is.
type Field struct {
	diag.Pos // the file, relative to the repo's root, and the line of the value
	Value    string
}

// Item is one skill or agent a plugin ships, and the references it holds.
type Item struct {
	Name string // the skill's folder name, or the agent's file name without .md
	Path string // its SKILL.md or agent file, relative to the repo's root
	// AgentField is a skill's frontmatter agent: value, when it is one line
	// of non-empty text; nil for an agent, and for a skill without one.
	AgentField *Field
	// FieldsErr says why a skill's or agent's frontmatter couldn't be read as
	// YAML, at a line of its file; its description is then unread, and for a
	// skill only its agent: field is read, into AgentField. nil when it could,
	// and when the file has no frontmatter.
	FieldsErr *record.Error
	// AgentUnread is where the skill's agent: field is, when it isn't one
	// line of text (a list, a map, a number, several lines), or when FieldsErr
	// is set and the field itself isn't YAML, so what it names is unknown; nil
	// otherwise.
	AgentUnread *diag.Pos
	// Spans are the references read from the code spans of its frontmatter
	// description: and then of its body, the text after its frontmatter, in
	// order.
	Spans []Span
}

// Plugin returns the shipped plugin named name, the first when two share it, or nil.
func (r *Repo) Plugin(name string) *Plugin {
	for _, p := range r.Plugins {
		if p.Name == name {
			return p
		}
	}
	return nil
}

// Skill returns the plugin's skill named name, or nil.
func (p *Plugin) Skill(name string) *Item {
	for i := range p.Skills {
		if p.Skills[i].Name == name {
			return &p.Skills[i]
		}
	}
	return nil
}

// Agent returns the plugin's agent named name, or nil.
func (p *Plugin) Agent(name string) *Item {
	for i := range p.Agents {
		if p.Agents[i].Name == name {
			return &p.Agents[i]
		}
	}
	return nil
}

// Ref is a reference to a skill or an agent, written <plugin>:<name>.
type Ref struct {
	Plugin string // the prefix: a plugin's name as the marketplace lists it, when it names a shipped plugin
	Name   string // the skill's or agent's name
}

func (r Ref) String() string { return r.Plugin + ":" + r.Name }

// cutRef reads s, written <plugin>:<name>, as a Ref, splitting it at its
// first colon; ok is false when s has no colon. It checks no shape: which code
// span is a reference is spanRef's to say.
func cutRef(s string) (ref Ref, ok bool) {
	plugin, name, ok := strings.Cut(s, ":")
	return Ref{Plugin: plugin, Name: name}, ok
}

// Span is a reference read from a Markdown code span whose whole text has a
// reference's shape (see spanRef).
type Span struct {
	diag.Pos        // the file, relative to the repo's root, and the line the span starts on
	Ref      Ref    // its prefix, as Ref.Plugin, and its name; the prefix may name no shipped plugin
	Text     string // the span's whole text, its line endings made spaces, such as /tool:run-task <arg>
}

// Doc is a Markdown text mason lint reads code-span references from, and the
// references it holds.
type Doc struct {
	Path  string // relative to the repo's root
	Spans []Span // in order
}

// Resolved is what a Ref names among what a repo ships.
type Resolved struct {
	Plugin *Plugin // nil when the Ref's plugin is no shipped plugin
	Skill  *Item   // nil when the plugin ships no skill of the Ref's name
	Agent  *Item   // nil when the plugin ships no agent of the Ref's name
}

// Resolves reports whether the reference names a shipped skill or agent.
func (r Resolved) Resolves() bool { return r.Skill != nil || r.Agent != nil }

// Resolve looks ref up in what the repo ships.
func (r *Repo) Resolve(ref Ref) Resolved {
	p := r.Plugin(ref.Plugin)
	if p == nil {
		return Resolved{}
	}
	return Resolved{Plugin: p, Skill: p.Skill(ref.Name), Agent: p.Agent(ref.Name)}
}

// UnreadFields returns each shipped skill, then agent, of a plugin whose
// frontmatter couldn't be read as YAML (Item.FieldsErr), in the marketplace's
// order.
func (r *Repo) UnreadFields() []*Item {
	var out []*Item
	for _, p := range r.Plugins {
		for i := range p.Skills {
			if p.Skills[i].FieldsErr != nil {
				out = append(out, &p.Skills[i])
			}
		}
		for i := range p.Agents {
			if p.Agents[i].FieldsErr != nil {
				out = append(out, &p.Agents[i])
			}
		}
	}
	return out
}
