package pluginlint

import (
	"slices"

	"github.com/andycondon/loremason/internal/suggest"
)

// spanDocs is every text mason lint reads code-span references from: each
// shipped plugin's skills, then its agents, in the marketplace's order, each
// as the references of its description and body; then the files the profile names to scan
// (Input.Scanned).
func spanDocs(in Input) []Doc {
	var out []Doc
	for _, p := range in.Repo.Plugins {
		for _, it := range p.Skills {
			out = append(out, Doc{Path: it.Path, Spans: it.Spans})
		}
		for _, it := range p.Agents {
			out = append(out, Doc{Path: it.Path, Spans: it.Spans})
		}
	}
	out = append(out, in.Scanned...)
	return out
}

// CodeUnknownReference is the check that reports a code span naming a shipped plugin with no skill or agent of that name.
const CodeUnknownReference Code = "unknown-reference"

// unknownReferences reports each code-span reference whose prefix is a shipped
// plugin that ships neither a skill nor an agent of its name, at the span's
// line, suggesting a near item of that plugin.
func unknownReferences(in Input) []Problem {
	var out []Problem
	for _, d := range spanDocs(in) {
		for _, s := range d.Spans {
			p := in.Repo.Plugin(s.Ref.Plugin)
			if p == nil || in.Repo.Resolve(s.Ref).Resolves() {
				continue
			}
			out = append(out, problemAt(s.Path, s.Line, "`%s` names neither a skill nor an agent the %s plugin ships%s",
				s.Text, s.Ref.Plugin, suggest.Hint(suggest.Near(s.Ref.String(), itemRefs(p)))))
		}
	}
	return out
}

// CodeUnknownPrefix is the check that reports a code span whose prefix is no shipped plugin.
const CodeUnknownPrefix Code = "unknown-prefix"

// unknownPrefixes reports each code-span reference whose prefix is no shipped
// plugin and isn't one the profile lists under not_plugins (none without a
// profile), at the span's line, suggesting a near shipped plugin.
func unknownPrefixes(in Input) []Problem {
	var names []string
	for _, p := range in.Repo.Plugins {
		names = append(names, p.Name)
	}
	var out []Problem
	for _, d := range spanDocs(in) {
		for _, s := range d.Spans {
			if in.Repo.Plugin(s.Ref.Plugin) != nil || listedNotPlugin(in, s.Ref.Plugin) {
				continue
			}
			out = append(out, problemAt(s.Path, s.Line, "`%s` has the prefix %s, which is no plugin the repo ships and isn't listed under not_plugins in %s%s",
				s.Text, s.Ref.Plugin, ProfilePath, suggest.Hint(suggest.Near(s.Ref.Plugin, names))))
		}
	}
	return out
}

// listedNotPlugin reports whether the profile lists name under not_plugins (never without a profile).
func listedNotPlugin(in Input, name string) bool {
	return in.Profile != nil && slices.Contains(in.Profile.NotPlugins, name)
}

// itemRefs is each skill, then each agent, of p, written <plugin>:<name>.
func itemRefs(p *Plugin) []string {
	var out []string
	for _, it := range p.Skills {
		out = append(out, Ref{Plugin: p.Name, Name: it.Name}.String())
	}
	for _, it := range p.Agents {
		out = append(out, Ref{Plugin: p.Name, Name: it.Name}.String())
	}
	return out
}
