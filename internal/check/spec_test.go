package check

import (
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/testws"
)

// A record in force warns when every decision its `mentions` lead to is
// superseded, and only then.
func TestOutdatedLinksWarn(t *testing.T) {
	dec := func(id, status string) string { return rec(id, "D", "status: "+status) }
	req := func(status, mentions string) string {
		return rec("req_r1r1r1", "R", "statement: Reads files", "status: "+status, "mentions: "+mentions)
	}
	two := func(a, b string) map[string]string {
		return map[string]string{
			"decision/dec_a1a1a1.md": dec("dec_a1a1a1", a),
			"decision/dec_b2b2b2.md": dec("dec_b2b2b2", b),
		}
	}
	with := func(m map[string]string, path, record string) map[string]string {
		m[path] = record
		return m
	}
	one := func(status string) map[string]string {
		return map[string]string{"decision/dec_a1a1a1.md": dec("dec_a1a1a1", status)}
	}
	const tail = "; point it at what is in force now"
	cases := []struct {
		name    string
		records map[string]string
		want    string
	}{
		{"requirement, two superseded",
			with(two("superseded", "superseded"), "requirement/req_r1r1r1.md", req("accepted", "[dec_a1a1a1, dec_b2b2b2]")),
			"graph/requirement/req_r1r1r1.md:6: warning: every decision that `mentions` leads to is superseded: dec_a1a1a1, dec_b2b2b2" + tail},
		{"task, two superseded",
			with(two("superseded", "superseded"), "task/task_t1t1t1.md",
				rec("task_t1t1t1", "T", "status: accepted", "mentions: [dec_a1a1a1, dec_b2b2b2]")),
			"graph/task/task_t1t1t1.md:5: warning: every decision that `mentions` leads to is superseded: dec_a1a1a1, dec_b2b2b2" + tail},
		{"one superseded, one accepted",
			with(two("superseded", "accepted"), "requirement/req_r1r1r1.md", req("accepted", "[dec_a1a1a1, dec_b2b2b2]")), ""},
		{"only a finding", map[string]string{
			"finding/fnd_f1f1f1.md":     rec("fnd_f1f1f1", "F"),
			"requirement/req_r1r1r1.md": req("accepted", "[fnd_f1f1f1]"),
		}, ""},
		{"only rejected", with(one("rejected"), "requirement/req_r1r1r1.md", req("accepted", "[dec_a1a1a1]")), ""},
		{"only deprecated", with(one("deprecated"), "requirement/req_r1r1r1.md", req("accepted", "[dec_a1a1a1]")), ""},
		{"superseded and rejected",
			with(two("superseded", "rejected"), "requirement/req_r1r1r1.md", req("accepted", "[dec_a1a1a1, dec_b2b2b2]")), ""},
		{"superseded requirement, only superseded mentions",
			with(one("superseded"), "requirement/req_r1r1r1.md", req("superseded", "[dec_a1a1a1]")), ""},
		{"a superseded decision and a finding", with(with(one("superseded"), "finding/fnd_f1f1f1.md", rec("fnd_f1f1f1", "F")), "requirement/req_r1r1r1.md", req("accepted", "[dec_a1a1a1, fnd_f1f1f1]")), "graph/requirement/req_r1r1r1.md:6: warning: every decision that `mentions` leads to is superseded: dec_a1a1a1" + tail},
		{"only a superseded requirement", map[string]string{"requirement/req_s2s2s2.md": rec("req_s2s2s2", "S", "statement: Old", "status: superseded"), "requirement/req_r1r1r1.md": req("accepted", "[req_s2s2s2]")}, ""},
		{"a mention of a question's option and nothing else", map[string]string{
			"question/q_q1q1q1.md":      rec("q_q1q1q1", "Q", "question: What?", "options: [{id: o1, title: One}]"),
			"requirement/req_r1r1r1.md": req("accepted", "[q_q1q1q1/o1]"),
		}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { wantWarning(t, c.name, warnings(t, c.records), c.want) })
	}

	// A dangling mention is an error elsewhere; it doesn't stop the rest counting.
	records := with(one("superseded"), "requirement/req_r1r1r1.md", req("accepted", "[dec_zzzzzz, dec_a1a1a1]"))
	_, got := run(t, testws.New(t, records).Root)
	if !strings.Contains(got, "is superseded: dec_a1a1a1"+tail) {
		t.Errorf("dangling mention: want the warning for dec_a1a1a1 in:\n%s", got)
	}
	if strings.Contains(got, "superseded: dec_zzzzzz") {
		t.Errorf("dangling mention: the missing record was counted:\n%s", got)
	}
}

// A record whose type declares requires_link warns when it has no link by the
// edge that leads to a record in force under a scope_has record in force, its
// work can still change, and a scope it is part of has a member in force of
// the scope_has type.
func TestRequiredLinksWarn(t *testing.T) {
	ini := rec("ini_a1a1a1", "Search", "slug: search", "status: active", "purpose: Find things", "goals: []")
	prd := func(id, status string) string {
		return rec(id, "The PRD", "status: "+status, "part_of: [ini_a1a1a1]")
	}
	req := func(status string) string {
		return rec("req_r1r1r1", "Finds things", "statement: Finds things", "status: "+status, "part_of: [prd_b2b2b2]")
	}
	task := func(lines ...string) string { return rec("task_t1t1t1", "Do it", lines...) }
	defaults := []string{"status: accepted", "progress: todo", "part_of: [ini_a1a1a1]", "implements: []"}
	base := func() map[string]string {
		return map[string]string{
			"initiative/ini_a1a1a1.md":  ini,
			"prd/prd_b2b2b2.md":         prd("prd_b2b2b2", "accepted"),
			"requirement/req_r1r1r1.md": req("accepted"),
			"task/task_t1t1t1.md":       task(defaults...),
		}
	}
	edit := func(f func(m map[string]string)) map[string]string {
		m := base()
		f(m)
		return m
	}
	withTask := func(lines ...string) map[string]string {
		return edit(func(m map[string]string) { m["task/task_t1t1t1.md"] = task(lines...) })
	}
	const msg = "no `implements` link, though "
	warnOne := "graph/task/task_t1t1t1.md:7: warning: " + msg + "ini_a1a1a1 has a prd in force: prd_b2b2b2; add one"
	outOfForce := "graph/task/task_t1t1t1.md:7: warning: no `implements` link leads to a record in force under a prd in force, though ini_a1a1a1 has a prd in force: prd_b2b2b2; add one"
	trackedLines := []string{"status: accepted", "part_of: [ini_a1a1a1]", "implements: []", "tracked_in: [art_a1a1a1]"}
	tracked := edit(func(m map[string]string) {
		m["artifact/art_a1a1a1.md"] = issueArtifact("")
		m["task/task_t1t1t1.md"] = task(trackedLines...)
	})
	cases := []struct {
		name    string
		records map[string]string
		closed  Closed
		want    []string
	}{
		{"accepted PRD, task implements nothing", base(), nil, []string{warnOne}},
		{"implements a requirement", withTask("status: accepted", "progress: todo", "part_of: [ini_a1a1a1]", "implements: [req_r1r1r1]"), nil, nil},
		{"only link is out of force", edit(func(m map[string]string) {
			m["requirement/req_r1r1r1.md"] = req("superseded")
			m["task/task_t1t1t1.md"] = task("status: accepted", "progress: todo", "part_of: [ini_a1a1a1]", "implements: [req_r1r1r1]")
		}), nil, []string{outOfForce}},
		{"only link is to a requirement under no PRD", edit(func(m map[string]string) {
			m["requirement/req_r1r1r1.md"] = rec("req_r1r1r1", "Finds things", "statement: Finds things", "status: proposed", "part_of: [ini_a1a1a1]")
			m["task/task_t1t1t1.md"] = task("status: accepted", "progress: todo", "part_of: [ini_a1a1a1]", "implements: [req_r1r1r1]")
		}), nil, []string{outOfForce}},
		{"only link is to a requirement under a superseded PRD", edit(func(m map[string]string) {
			m["prd/prd_c3c3c3.md"] = prd("prd_c3c3c3", "superseded")
			m["requirement/req_r1r1r1.md"] = rec("req_r1r1r1", "Finds things", "statement: Finds things", "status: proposed", "part_of: [prd_c3c3c3]")
			m["task/task_t1t1t1.md"] = task("status: accepted", "progress: todo", "part_of: [ini_a1a1a1]", "implements: [req_r1r1r1]")
		}), nil, []string{outOfForce}},
		{"one link out of force, one in force", edit(func(m map[string]string) {
			m["requirement/req_r2r2r2.md"] = rec("req_r2r2r2", "Old", "statement: Old", "status: superseded", "part_of: [prd_b2b2b2]")
			m["task/task_t1t1t1.md"] = task("status: accepted", "progress: todo", "part_of: [ini_a1a1a1]", "implements: [req_r2r2r2, req_r1r1r1]")
		}), nil, nil},
		{"proposed PRD", edit(func(m map[string]string) { m["prd/prd_b2b2b2.md"] = prd("prd_b2b2b2", "proposed") }), nil, []string{warnOne}},
		{"superseded PRD", edit(func(m map[string]string) { m["prd/prd_b2b2b2.md"] = prd("prd_b2b2b2", "superseded") }), nil, nil},
		{"no PRD", edit(func(m map[string]string) {
			delete(m, "prd/prd_b2b2b2.md")
			delete(m, "requirement/req_r1r1r1.md")
		}), nil, nil},
		{"part of nothing", withTask("status: accepted", "progress: todo", "part_of: []", "implements: []"), nil, nil},
		{"progress done", withTask("status: accepted", "progress: done", "part_of: [ini_a1a1a1]", "implements: []"), nil, nil},
		{"rejected task", withTask("status: rejected", "progress: todo", "part_of: [ini_a1a1a1]", "implements: []"), nil, nil},
		{"tracked, held as closed", tracked, func(n *graph.Node) bool { return n.ID == "task_t1t1t1" }, nil},
		{"tracked, closed nil", tracked, nil, []string{"graph/task/task_t1t1t1.md:6: warning: " + msg + "ini_a1a1a1 has a prd in force: prd_b2b2b2; add one"}},
		{"two PRDs in force", edit(func(m map[string]string) { m["prd/prd_c3c3c3.md"] = prd("prd_c3c3c3", "proposed") }), nil,
			[]string{"graph/task/task_t1t1t1.md:7: warning: " + msg + "ini_a1a1a1 has prds in force: prd_b2b2b2, prd_c3c3c3; add one"}},
		{"no implements field", withTask("status: accepted", "progress: todo", "part_of: [ini_a1a1a1]"), nil,
			[]string{"graph/task/task_t1t1t1.md:1: warning: " + msg + "ini_a1a1a1 has a prd in force: prd_b2b2b2; add one"}},
		{"two scopes", edit(func(m map[string]string) {
			m["initiative/ini_d4d4d4.md"] = rec("ini_d4d4d4", "Other", "slug: other", "status: active", "purpose: Other things", "goals: []")
			m["prd/prd_e5e5e5.md"] = rec("prd_e5e5e5", "Other PRD", "status: accepted", "part_of: [ini_d4d4d4]")
			m["task/task_t1t1t1.md"] = task("status: accepted", "progress: todo", "part_of: [ini_a1a1a1, ini_d4d4d4]", "implements: []")
		}), nil, []string{"graph/task/task_t1t1t1.md:7: warning: " + msg + "ini_a1a1a1 has a prd in force: prd_b2b2b2; ini_d4d4d4 has a prd in force: prd_e5e5e5; add one"}},
	}
	for _, c := range cases {
		res, _ := run(t, testws.New(t, c.records).Root)
		got := lines(RequiredLinks(res.Graph, c.closed))
		want := ""
		for _, l := range c.want {
			want += l + "\n"
		}
		if got != want {
			t.Errorf("%s:\ngot:\n%s\nwant:\n%s", c.name, got, want)
		}
	}
}
