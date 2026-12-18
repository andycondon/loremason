package pluginlint

import (
	"reflect"
	"testing"

	"github.com/andycondon/loremason/internal/diag"
	"github.com/andycondon/loremason/internal/record"
)

// ---- readItem ----

func TestReadItem(t *testing.T) {
	const s = "alpha/skills/"
	files := map[string]string{
		s + "one/SKILL.md":       "---\nname: one\ndescription: Uses `alpha:ghost`.\nagent: alpha:helper\n---\nUse `alpha:two`.\n\n```\n`alpha:fenced`\n```\n",
		s + "two/SKILL.md":       "Use `alpha:one`.\n",
		s + "three/SKILL.md":     "---\nname: three\ndescription: a: b\nagent: alpha:helper\n---\nUse `alpha:one`.\n",
		s + "four/SKILL.md":      "---\nname: four\nagent: \"alpha:helper\"\n---\n",
		s + "five/SKILL.md":      "---\nname: five\nagent: [a, b]\n---\n",
		s + "six/SKILL.md":       "---\nname: six\nagent:\n---\n",
		s + "seven/SKILL.md":     "---\n---\nUse `alpha:one`.\n",
		s + "eight/SKILL.md":     "\ufeff---\nname: eight\nagent: alpha:helper\n---\n`alpha:one`\n",
		s + "nine/SKILL.md":      "---\nname: nine\ndescription: a: b\nagent: [alpha\n---\n",
		s + "ten/SKILL.md":       "---\nname: ten\ndescription: a: b\nagent:\n  alpha:helper\n---\n",
		s + "eleven/SKILL.md":    "---\nname: eleven\ndescription: a: b\nagent: >-\n  alpha:helper\n---\n",
		"alpha/agents/helper.md": "---\nname: helper\ndescription: a: b\nagent: nowhere\n---\nAsk `alpha:one`.\n",
	}
	r := load(t, shipping([]string{"alpha"}, files))
	p := r.Plugin("alpha")
	span := func(path string, line int, name, text string) []Span {
		return []Span{{Pos: diag.Pos{Path: path, Line: line}, Ref: Ref{Plugin: "alpha", Name: name}, Text: text}}
	}
	field := func(n string, line int) *Field {
		return &Field{Pos: diag.Pos{Path: s + n + "/SKILL.md", Line: line}, Value: "alpha:helper"}
	}
	if f := p.Skill("nine"); f == nil || f.AgentField != nil || f.AgentUnread == nil || f.AgentUnread.Line != 4 {
		t.Errorf("nine: AgentUnread = %+v, want line 4 and no AgentField", p.Skill("nine"))
	}
	for name, line := range map[string]int{"five": 3, "nine": 4} {
		if f := p.Skill(name); f == nil || f.AgentField != nil || f.AgentUnread == nil || f.AgentUnread.Line != line {
			t.Errorf("%s: AgentUnread = %+v, want line %d and no AgentField", name, p.Skill(name), line)
		}
	}
	for _, c := range []struct {
		name  string
		agent bool
		field *Field
		err   *record.Error
		spans []Span
	}{
		{"one", false, field("one", 4), nil, append(span(s+"one/SKILL.md", 3, "ghost", "alpha:ghost"), span(s+"one/SKILL.md", 6, "two", "alpha:two")...)},
		{"two", false, nil, nil, span(s+"two/SKILL.md", 1, "one", "alpha:one")},
		{"three", false, field("three", 4), &record.Error{Line: 3, Msg: "the header isn't valid YAML: mapping values are not allowed in this context"}, span(s+"three/SKILL.md", 6, "one", "alpha:one")},
		{"four", false, field("four", 3), nil, nil},
		{"five", false, nil, nil, nil},
		{"six", false, nil, nil, nil},
		{"ten", false, &Field{Pos: diag.Pos{Path: s + "ten/SKILL.md", Line: 5}, Value: "alpha:helper"}, &record.Error{Line: 3, Msg: "the header isn't valid YAML: mapping values are not allowed in this context"}, nil},
		{"eleven", false, &Field{Pos: diag.Pos{Path: s + "eleven/SKILL.md", Line: 4}, Value: "alpha:helper"}, &record.Error{Line: 3, Msg: "the header isn't valid YAML: mapping values are not allowed in this context"}, nil},
		{"seven", false, nil, nil, span(s+"seven/SKILL.md", 3, "one", "alpha:one")},
		{"eight", false, field("eight", 3), nil, span(s+"eight/SKILL.md", 5, "one", "alpha:one")},
		{"helper", true, nil, &record.Error{Line: 3, Msg: "the header isn't valid YAML: mapping values are not allowed in this context"}, span("alpha/agents/helper.md", 6, "one", "alpha:one")},
	} {
		it := p.Skill(c.name)
		if c.agent {
			it = p.Agent(c.name)
		}
		if it == nil {
			t.Fatalf("%s: not loaded", c.name)
		}
		if !reflect.DeepEqual(it.AgentField, c.field) {
			t.Errorf("%s: AgentField = %+v, want %+v", c.name, it.AgentField, c.field)
		}
		if !reflect.DeepEqual(it.FieldsErr, c.err) {
			t.Errorf("%s: FieldsErr = %v, want %v", c.name, it.FieldsErr, c.err)
		}
		if !reflect.DeepEqual(it.Spans, c.spans) {
			t.Errorf("%s: Spans = %+v, want %+v", c.name, it.Spans, c.spans)
		}
	}
}

func TestReadItemDescriptionSpans(t *testing.T) {
	const bad = "---\nname: x\ndescription: Uses `alpha:other`: a thing\n---\nbody\n"
	files := map[string]string{
		"alpha/skills/block/SKILL.md": "---\nname: block\ndescription: |\n  Literal text\n  more\n  with `alpha:other` on line six.\n---\nbody\n",
		"alpha/skills/bad/SKILL.md":   bad,
		"alpha/agents/bad.md":         bad,
		"alpha/skills/other/SKILL.md": "body",
	}
	p := load(t, shipping([]string{"alpha"}, files)).Plugin("alpha")
	if got := p.Skill("block").Spans; len(got) != 1 || got[0].Pos.Line != 3 {
		t.Errorf("block description spans = %+v, want one on line 3, the description: key", got)
	}
	for name, it := range map[string]*Item{"skill": p.Skill("bad"), "agent": p.Agent("bad")} {
		if it.FieldsErr == nil || len(it.Spans) != 0 {
			t.Errorf("%s with an unparseable header: FieldsErr = %v, Spans = %+v, want an error and no spans", name, it.FieldsErr, it.Spans)
		}
	}
}
