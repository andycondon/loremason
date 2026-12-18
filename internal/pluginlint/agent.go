package pluginlint

import (
	"strings"

	"github.com/andycondon/loremason/internal/suggest"
)

// CodeUnknownAgent is the check that reports a skill whose agent: names no shipped agent.
const CodeUnknownAgent Code = "unknown-agent"

// unknownAgents reports each shipped skill whose frontmatter agent: is written
// <plugin>:<name> and names no agent a shipped plugin ships, at the line of the
// value, suggesting a near shipped agent. A value with no colon is
// bareAgents' to report.
func unknownAgents(in Input) []Problem {
	all := agentRefs(in.Repo)
	var out []Problem
	for _, p := range in.Repo.Plugins {
		for _, s := range p.Skills {
			f := s.AgentField
			if f == nil {
				continue
			}
			ref, ok := cutRef(f.Value)
			if !ok {
				continue
			}
			hint := suggest.Hint(suggest.Near(f.Value, all))
			switch res := in.Repo.Resolve(ref); {
			case res.Plugin == nil:
				out = append(out, problemAt(f.Path, f.Line, "agent: %s names the plugin %s, which the repo doesn't ship%s", f.Value, ref.Plugin, hint))
			case res.Agent == nil:
				out = append(out, problemAt(f.Path, f.Line, "agent: %s names no agent the %s plugin ships%s", f.Value, ref.Plugin, hint))
			}
		}
	}
	return out
}

// CodeBareAgent is the check that reports a skill whose agent: is a bare agent name.
const CodeBareAgent Code = "bare-agent"

// bareAgents reports each shipped skill whose frontmatter agent: has no
// plugin prefix (no colon), at the line of the value, suggesting the first
// shipped agent of that name, in the marketplace's order, written with its
// plugin's prefix.
func bareAgents(in Input) []Problem {
	var out []Problem
	for _, p := range in.Repo.Plugins {
		for _, s := range p.Skills {
			f := s.AgentField
			if f == nil || strings.Contains(f.Value, ":") {
				continue
			}
			hint := ""
			for _, q := range in.Repo.Plugins {
				if q.Agent(f.Value) != nil {
					hint = suggest.Hint(Ref{Plugin: q.Name, Name: f.Value}.String())
					break
				}
			}
			out = append(out, problemAt(f.Path, f.Line, "agent: %s is a bare agent name, with no plugin prefix; write it as <plugin>:%s%s", f.Value, f.Value, hint))
		}
	}
	return out
}

// agentRefs is every agent the repo ships, written <plugin>:<name>, in the
// marketplace's order.
func agentRefs(r *Repo) []string {
	var out []string
	for _, p := range r.Plugins {
		for _, a := range p.Agents {
			out = append(out, Ref{Plugin: p.Name, Name: a.Name}.String())
		}
	}
	return out
}
