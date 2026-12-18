package pluginlint

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/andycondon/loremason/internal/diag"
	"github.com/andycondon/loremason/internal/suggest"
)

// ProfilePath is where a linted repo keeps its lint profile, relative to its root.
const ProfilePath = ".mason-lint.yaml"

// RefusalKind is why a lint profile is refused.
type RefusalKind uint8

const (
	// RefusedYAML is a profile that isn't YAML a profile can hold.
	RefusedYAML RefusalKind = iota + 1
	// RefusedVersion is a profile that doesn't start with version: 1.
	RefusedVersion
	// RefusedSchema is a profile that doesn't match the profile format's JSON Schema.
	RefusedSchema
	// RefusedUnlistedPlugin is a group or naming rule that names a plugin marketplace.json doesn't list.
	RefusedUnlistedPlugin
	// RefusedPluginInTwoGroups is one plugin listed in more than one group.
	RefusedPluginInTwoGroups
	// RefusedTwoRestGroups is more than one group defined as rest.
	RefusedTwoRestGroups
	// RefusedUndefinedGroup is a naming rule that names a group the profile doesn't define.
	RefusedUndefinedGroup
	// RefusedUnknownItem is a naming rule's single-item source that names a plugin marketplace.json lists that ships neither a skill nor an agent of that name.
	RefusedUnknownItem
	// RefusedScanEntry is a scan entry that leaves the repo or isn't a valid glob.
	RefusedScanEntry
	// RefusedTableFile is a tables entry whose file is outside the repo.
	RefusedTableFile
)

// Refusal is one reason a lint profile is refused, at a line of it.
type Refusal struct {
	diag.Pos // the profile's path, relative to the linted repo's root, and the line
	Kind     RefusalKind
	Rule     int      // the naming rule it is about, numbered from 1 in the file's order; 0 when none
	Item     Ref      // the single-item source it is about; the zero Ref when none
	Group    string   // the group it is about, such as the one listing an unlisted plugin, or the undefined one a rule names; "" when none
	Plugin   string   // the plugin it is about: an unlisted one, one listed in two groups, or a single-item source's; "" when none
	Groups   []string // the groups listing one plugin, or defined as rest, in the file's order; nil when none
	Msg      string
}

// String is "<path>:<line>: <message>".
func (r Refusal) String() string { return fmt.Sprintf("%s:%d: %s", r.Path, r.Line, r.Msg) }

// refusalAt is a refusal of kind k at line of the profile.
func refusalAt(k RefusalKind, line int, format string, args ...any) Refusal {
	return Refusal{Pos: diag.Pos{Path: ProfilePath, Line: line}, Kind: k, Msg: fmt.Sprintf(format, args...)}
}

// ErrNoProfile is the error for a repo with no lint profile at ProfilePath.
var ErrNoProfile = errors.New("found no " + ProfilePath)

// ProfileError refuses a lint profile: every reason found, ordered by line.
type ProfileError struct{ Refusals []Refusal }

// Error is each refusal's String, one per line.
func (e *ProfileError) Error() string {
	lines := make([]string, len(e.Refusals))
	for i, r := range e.Refusals {
		lines[i] = r.String()
	}
	return strings.Join(lines, "\n")
}

// sortRefusals orders refusals by line, then message.
func sortRefusals(rs []Refusal) {
	slices.SortStableFunc(rs, func(a, b Refusal) int {
		return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(a.Msg, b.Msg))
	})
}

// ItemKinds is which kinds of a target group's items a naming rule forbids naming.
type ItemKinds struct {
	Skills bool // may_not_name lists skills
	Agents bool // may_not_name lists agents
}

// TableKind is what the first cell of each row of a profile's table names.
type TableKind uint8

const (
	// TableOfPlugins is lists: plugins: a shipped plugin by name; the row's other cells name its skills and agents by bare name, in code spans.
	TableOfPlugins TableKind = iota + 1
	// TableOfSkills is lists: skills: a skill written <plugin>:<name>.
	TableOfSkills
	// TableOfAgents is lists: agents: an agent written <plugin>:<name>.
	TableOfAgents
)

// Table is one Markdown table a profile maps to what is shipped.
type Table struct {
	File   string    // the Markdown file it is in, relative to the repo's root
	Header string    // the text of its first header cell, which tells it from the file's other tables
	Lists  TableKind // what each row names
	Line   int       // the line of the profile its entry starts on
}

// Profile is a linted repo's lint profile, read from ProfilePath at its root
// and checked against what the repo ships. LoadProfile makes it.
type Profile struct {
	Scan       []ScanEntry // the paths and globs of Markdown files it names to scan, relative to the repo's root, as written, in the file's order
	NotPlugins []string    // the code-span prefixes it lists as naming no plugin
	Groups     []*Group    // its groups, in the file's order
	Rules      []Rule      // its naming rules, in the file's order
	Tables     []Table     // the Markdown tables it maps to what is shipped, in the file's order
}

// ScanEntry is one path or glob of a profile's scan list, as written, and its line.
type ScanEntry struct {
	Path string
	Line int
}

// Rule is one of a profile's naming rules: the skills and agents of Source
// may not name the kinds of item MayNotName gives of the plugins in Target.
type Rule struct {
	Number     int // its place among the profile's rules, from 1
	Line       int // the line of the profile its entry starts on
	Source     RuleSource
	Target     *Group // always a group
	MayNotName ItemKinds
}

// RuleSource is what a naming rule applies to: a group, or one skill or agent.
type RuleSource struct {
	Written string   // as the profile writes it: a group's name, or <plugin>:<name>
	Group   *Group   // the group, when the source is one; nil otherwise
	Item    Resolved // when the source is <plugin>:<name>: its plugin, and its skill, its agent or both; the zero Resolved otherwise
}

// Covers reports whether the rule's source holds it, a skill or an agent of
// the shipped plugin p: any skill or agent of p when the source is a group
// holding p, and, when the source is a single <plugin>:<name>, the skill and
// the agent of p with that name, so a source naming both a skill and an agent
// covers both. A single item is matched by plugin name and item name, so it
// doesn't matter which load of the repo p and it came from.
func (s RuleSource) Covers(p *Plugin, it *Item) bool {
	if s.Group != nil {
		return s.Group.Has(p.Name)
	}
	if it == nil || s.Item.Plugin == nil || s.Item.Plugin.Name != p.Name {
		return false
	}
	return (s.Item.Skill != nil && s.Item.Skill.Name == it.Name) || (s.Item.Agent != nil && s.Item.Agent.Name == it.Name)
}

// Group is one of a profile's named groups of plugins. Its name means nothing to mason lint.
type Group struct {
	Name    string
	Line    int       // the line of the profile its name is on
	Rest    bool      // defined as rest: every shipped plugin no other group lists
	Plugins []*Plugin // the shipped plugins in it: those it lists that the repo ships, in its order, or, for rest, every shipped plugin no other group lists, in the marketplace's order
}

// Group returns the profile's group named name, or nil.
func (p *Profile) Group(name string) *Group {
	for _, g := range p.Groups {
		if g.Name == name {
			return g
		}
	}
	return nil
}

// Has reports whether the group holds the shipped plugin named name.
func (g *Group) Has(name string) bool {
	for _, p := range g.Plugins {
		if p.Name == name {
			return true
		}
	}
	return false
}

// LoadProfile reads the lint profile at ProfilePath, the root of fsys, and
// checks it against repo, what Load read from the same fsys. It returns
// ErrNoProfile when there is none; a *ProfileError listing every refusal, by
// line, when the profile isn't YAML a profile can hold, doesn't start with
// version: 1, doesn't match the profile format's schema, has a group that
// lists a plugin marketplace.json doesn't list, lists one plugin in two
// groups, defines two groups as rest, or has a naming rule that names a group
// the profile doesn't define, a plugin marketplace.json doesn't list, or, as
// <plugin>:<name>, a listed plugin with neither a skill nor an agent of that
// name, or a scan entry that leaves the repo or isn't a valid glob, or a
// tables entry whose file is outside the repo; and another error when it
// can't be read or is there but isn't a file, such as a folder of that name
// or a symlink that can't be followed.
func LoadProfile(fsys fs.FS, repo *Repo) (*Profile, error) {
	pf, err := readProfile(fsys)
	if err != nil {
		return nil, err
	}
	listed := listedNames(repo)
	p := &Profile{Scan: pf.scan, NotPlugins: pf.notPlugins, Tables: pf.tables}
	var refused []Refusal
	p.Groups, refused = resolveGroups(pf.groups, repo, listed)
	rules, rr := resolveRules(pf.rules, p, repo, listed)
	refused = append(refused, rr...)
	refused = append(refused, scanRefusals(pf.scan)...)
	refused = append(refused, tableRefusals(pf.tables)...)
	p.Rules = rules
	if len(refused) > 0 {
		sortRefusals(refused)
		return nil, &ProfileError{Refusals: refused}
	}
	return p, nil
}

// tableRefusals refuses each tables entry whose file, cleaned with
// path.Clean, isn't a valid fs path: absolute, or leaving the repo.
func tableRefusals(tables []Table) []Refusal {
	var out []Refusal
	for _, t := range tables {
		if !fs.ValidPath(path.Clean(t.File)) {
			out = append(out, refusalAt(RefusedTableFile, t.Line, "the table file %q is outside the repo", t.File))
		}
	}
	return out
}

// scanRefusals refuses each scan entry that, cleaned with path.Clean, isn't a
// valid fs path (absolute, or leaving the repo), and each with a segment other
// than ** that isn't a valid glob.
func scanRefusals(entries []ScanEntry) []Refusal {
	var out []Refusal
	for _, e := range entries {
		if msg := scanEntryProblem(e.Path); msg != "" {
			out = append(out, refusalAt(RefusedScanEntry, e.Line, "the scan entry %q %s", e.Path, msg))
		}
	}
	return out
}

// scanEntryProblem says why a scan entry can't be used, or "" when it can.
func scanEntryProblem(entry string) string {
	clean := path.Clean(entry)
	if !fs.ValidPath(clean) {
		return "is outside the repo"
	}
	for _, seg := range strings.Split(clean, "/") {
		if seg == "**" {
			continue
		}
		if _, err := path.Match(seg, ""); err != nil {
			return "isn't a valid glob"
		}
	}
	return ""
}

// listedNames is the set of plugin names marketplace.json lists.
func listedNames(repo *Repo) map[string]bool {
	listed := map[string]bool{}
	for _, e := range repo.Marketplace.Entries {
		if e.Name != "" {
			listed[e.Name] = true
		}
	}
	return listed
}

// listing is one group's listing of a plugin, at a line.
type listing struct {
	group string
	line  int
}

// resolveGroups makes each group as written into a Group of shipped plugins,
// and refuses an unlisted plugin, a plugin in two groups, and two rest groups.
func resolveGroups(gfs []groupFile, repo *Repo, listed map[string]bool) ([]*Group, []Refusal) {
	var (
		groups  []*Group
		refused []Refusal
		rests   []nameAt
		order   []string
		by      = map[string][]listing{}
	)
	for _, gf := range gfs {
		g := &Group{Name: gf.name, Line: gf.line, Rest: gf.rest}
		groups = append(groups, g)
		if gf.rest {
			rests = append(rests, gf.nameAt)
			continue
		}
		for _, p := range gf.listed {
			if !listed[p.name] {
				r := refusalAt(RefusedUnlistedPlugin, p.line, "the group %s lists the plugin %s, which %s doesn't list", g.Name, p.name, MarketplacePath)
				r.Group, r.Plugin = g.Name, p.name
				refused = append(refused, r)
			}
			if _, seen := by[p.name]; !seen {
				order = append(order, p.name)
			}
			by[p.name] = append(by[p.name], listing{g.Name, p.line})
			if sp := repo.Plugin(p.name); sp != nil && listed[p.name] {
				g.Plugins = append(g.Plugins, sp)
			}
		}
	}
	for _, name := range order {
		ls := by[name]
		if len(ls) < 2 || !listed[name] {
			continue
		}
		names := make([]string, len(ls))
		for i, l := range ls {
			names[i] = l.group
		}
		r := refusalAt(RefusedPluginInTwoGroups, ls[1].line, "the plugin %s is in the groups %s; a plugin may be in only one group", name, strings.Join(names, ", "))
		r.Plugin, r.Groups = name, names
		refused = append(refused, r)
	}
	switch {
	case len(rests) > 1:
		names := make([]string, len(rests))
		for i, r := range rests {
			names[i] = r.name
		}
		r := refusalAt(RefusedTwoRestGroups, rests[1].line, "the groups %s are each defined as rest; only one group may be", strings.Join(names, ", "))
		r.Groups = names
		refused = append(refused, r)
	case len(rests) == 1:
		for _, g := range groups {
			if !g.Rest {
				continue
			}
			for _, p := range repo.Plugins {
				if _, taken := by[p.Name]; !taken {
					g.Plugins = append(g.Plugins, p)
				}
			}
		}
	}
	return groups, refused
}

// resolveRules makes each rule as written into a Rule over p's groups and
// what repo ships, refusing each name that resolves to nothing.
func resolveRules(rfs []ruleFile, p *Profile, repo *Repo, listed map[string]bool) ([]Rule, []Refusal) {
	var (
		rules   []Rule
		refused []Refusal
	)
	for _, rf := range rfs {
		n := rf.number
		r := Rule{Number: n, Line: rf.line, MayNotName: rf.mayNotName, Source: RuleSource{Written: rf.source.name}}
		if ref, ok := cutRef(rf.source.name); ok {
			plugin := ref.Plugin
			switch res := repo.Resolve(ref); {
			case !listed[plugin]:
				f := refusalAt(RefusedUnlistedPlugin, rf.source.line, "rule %d's source %s names the plugin %s, which %s doesn't list", n, ref, plugin, MarketplacePath)
				f.Rule, f.Plugin, f.Item = n, plugin, ref
				refused = append(refused, f)
			case !res.Resolves():
				f := refusalAt(RefusedUnknownItem, rf.source.line, "rule %d's source %s names no skill or agent the plugin %s ships", n, ref, plugin)
				f.Rule, f.Plugin, f.Item = n, plugin, ref
				refused = append(refused, f)
			default:
				r.Source.Item = res
			}
		} else if g := p.Group(rf.source.name); g == nil {
			refused = append(refused, undefinedGroup(n, "source", rf.source, p))
		} else {
			r.Source.Group = g
		}
		if g := p.Group(rf.target.name); g == nil {
			refused = append(refused, undefinedGroup(n, "target", rf.target, p))
		} else {
			r.Target = g
		}
		rules = append(rules, r)
	}
	return rules, refused
}

// undefinedGroup refuses rule n's source or target (role) for naming a group the profile doesn't define, suggesting a near name.
func undefinedGroup(n int, role string, at nameAt, p *Profile) Refusal {
	names := make([]string, len(p.Groups))
	for i, g := range p.Groups {
		names[i] = g.Name
	}
	r := refusalAt(RefusedUndefinedGroup, at.line, "rule %d's %s names the group %s, which the profile doesn't define%s", n, role, at.name, suggest.Hint(suggest.Near(at.name, names)))
	r.Rule, r.Group = n, at.name
	return r
}
