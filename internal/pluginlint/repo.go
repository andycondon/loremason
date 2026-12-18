// Package pluginlint reads the Claude Code plugins a repo ships, from its
// plugin marketplace, into a table of its plugins, skills and agents, for
// mason lint. It knows nothing of any repo it lints: a rule specific to one
// repo comes from that repo, never from this code.
package pluginlint

// Repo is a linted repo's plugin marketplace and what it ships, as Load reads it.
type Repo struct {
	Marketplace Marketplace
	// Plugins are the plugins the repo ships: one for each marketplace entry
	// whose source is a folder holding .claude-plugin/plugin.json, in the
	// marketplace's order.
	Plugins []*Plugin
}

// Marketplace is the repo's .claude-plugin/marketplace.json.
type Marketplace struct {
	Path    string  // MarketplacePath
	Entries []Entry // its plugins array, in order
}

// Entry is one element of the marketplace's plugins array.
type Entry struct {
	Name     string    // its name
	Source   Source    // its source
	Line     int       // the line of marketplace.json the entry starts on
	Manifest *Manifest // the plugin.json in the folder Source names; nil when Source names no folder or the folder holds none
}

// Source is where an entry says its plugin is.
type Source struct {
	Written string // as marketplace.json gives it: the string, or an object's JSON, compacted; "" when the entry has no source
	Dir     string // the folder it names, relative to the repo's root, cleaned, with forward slashes ("." for the root); "" when it names none
}

// IsPath reports whether the source names a folder in the repo: a string
// starting with ./ that, cleaned, stays inside the repo.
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

// Item is one skill or agent a plugin ships.
type Item struct {
	Name string // the skill's folder name, or the agent's file name without .md
	Path string // its SKILL.md or agent file, relative to the repo's root
}
