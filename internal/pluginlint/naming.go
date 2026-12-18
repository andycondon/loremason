package pluginlint

import (
	"fmt"
	"slices"
	"strings"

	"github.com/andycondon/loremason/internal/diag"
)

// CodeForbiddenReference is the check that reports a reference a naming rule of the profile forbids.
const CodeForbiddenReference Code = "forbidden-reference"

// held is one reference a shipped skill or agent holds that names a shipped
// skill or agent, and what it names.
type held struct {
	diag.Pos          // the file, relative to the repo's root, and the line of the reference
	Shown    string   // the reference as a message shows it: a code span in backticks, or agent: <value>
	Names    Resolved // what it names; for an agent: field, the agent alone (Skill is nil)
}

// heldRefs is each reference it, a shipped skill or agent, holds that names a
// shipped skill or agent: its agent: field first, when that is written
// <plugin>:<name> and names a shipped agent, then each code span of its frontmatter description: and its body
// that resolves (Resolved.Resolves), in order.
func heldRefs(r *Repo, it *Item) []held {
	var out []held
	if it.AgentField != nil {
		if ref, ok := cutRef(it.AgentField.Value); ok {
			res := r.Resolve(ref)
			res.Skill = nil
			if res.Agent != nil {
				out = append(out, held{Pos: it.AgentField.Pos, Shown: "agent: " + it.AgentField.Value, Names: res})
			}
		}
	}
	for _, s := range it.Spans {
		if res := r.Resolve(s.Ref); res.Resolves() {
			out = append(out, held{Pos: s.Pos, Shown: "`" + s.Text + "`", Names: res})
		}
	}
	return out
}

// forbiddenReferences reports each reference a shipped skill or agent holds
// (heldRefs) that names a skill or agent of another plugin which a naming rule
// of the profile forbids it to name: the rule's source covers the item
// (RuleSource.Covers), its target group holds the named item's plugin, and its
// may_not_name lists the kind named. A reference to the item's own plugin is
// never reported. A span naming both a skill and an agent is reported when
// the rule forbids either. It reports each reference once, at its line, naming
// every rule that forbids it; with no profile, or no rules, nothing.
func forbiddenReferences(in Input) []Problem {
	if in.Profile == nil || len(in.Profile.Rules) == 0 {
		return nil
	}
	var out []Problem
	judge := func(p *Plugin, it *Item) {
		for _, h := range heldRefs(in.Repo, it) {
			if h.Names.Plugin.Name == p.Name {
				continue
			}
			var rules []Rule
			var skill, agent bool
			for _, rule := range in.Profile.Rules {
				if rule.Target == nil || !rule.Source.Covers(p, it) || !rule.Target.Has(h.Names.Plugin.Name) {
					continue
				}
				s := rule.MayNotName.Skills && h.Names.Skill != nil
				a := rule.MayNotName.Agents && h.Names.Agent != nil
				if !s && !a {
					continue
				}
				rules = append(rules, rule)
				skill, agent = skill || s, agent || a
			}
			if len(rules) == 0 {
				continue
			}
			var kind, name string
			switch {
			case skill && agent:
				kind, name = "skill and agent", h.Names.Skill.Name
			case skill:
				kind, name = "skill", h.Names.Skill.Name
			default:
				kind, name = "agent", h.Names.Agent.Name
			}
			var places, sources []string
			for _, rule := range rules {
				source := rule.Source.Written
				if rule.Source.Group != nil {
					source = "the group " + rule.Source.Group.Name
				}
				if len(rules) == 1 {
					places = append(places, fmt.Sprintf("rule %d of %s (line %d)", rule.Number, ProfilePath, rule.Line))
				} else {
					places = append(places, fmt.Sprintf("%d (line %d)", rule.Number, rule.Line))
				}
				if !slices.Contains(sources, source) {
					sources = append(sources, source)
				}
			}
			which, verb := places[0], "forbids"
			if len(rules) > 1 {
				verb = "forbid"
				which = "rules " + strings.Join(places[:len(places)-1], ", ") + " and " + places[len(places)-1] + " of " + ProfilePath
			}
			out = append(out, problemAt(h.Path, h.Line,
				"%s names the %s %s of the plugin %s, in the group %s, which %s %s %s to name",
				h.Shown, kind, name, h.Names.Plugin.Name, rules[0].Target.Name, which, verb, strings.Join(sources, " and ")))
		}
	}
	for _, p := range in.Repo.Plugins {
		for i := range p.Skills {
			judge(p, &p.Skills[i])
		}
		for i := range p.Agents {
			judge(p, &p.Agents[i])
		}
	}
	return out
}
