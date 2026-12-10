package graph

import (
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/andycondon/loremason/internal/fingerprint"
	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/schema"
)

func nodeIDs(ns ...*Node) []string {
	var out []string
	for _, n := range ns {
		out = append(out, n.ID)
	}
	return out
}

func TestOutside(t *testing.T) {
	const task1, task2 = "task_x1x1x1", "task_x2x2x2"
	tr := func(id string, extra ...string) string {
		return file(id, append([]string{"tracked_in: [" + promotedIssue + "]"}, extra...)...)
	}
	art := func(extra ...string) string {
		return file(promotedIssue, append([]string{"kind: issue", "url: " + issueURL}, extra...)...)
	}
	tests := []struct {
		name    string
		records []string
		node    string
		ok      bool
		kind    SourceKind
		acked   string // "" for zero
		oldAcks []string
	}{
		{"held file", []string{file("art_2b4cdf", "kind: file", "path: sheets/a.pdf", "sha256: "+goodSum)}, "art_2b4cdf", true, FileSource, checksumFP(goodSum).String(), nil},
		{"malformed sum", []string{file("art_2b4cdf", "kind: file", "path: sheets/a.pdf", "sha256: abc")}, "art_2b4cdf", true, FileSource, "", nil},
		{"artifact with acked_fp", []string{art(`acked_fp: "` + fpA + `"`), tr(task1)}, promotedIssue, true, TrackedSource, fpA, nil},
		{"tracked task gives its artifact's", []string{art(`acked_fp: "` + fpA + `"`), tr(task1)}, task1, true, TrackedSource, fpA, nil},
		{"page artifact", []string{file("art_2b4cdf", "kind: page", "url: https://example.com/")}, "art_2b4cdf", false, 0, "", nil},
		{"tracked artifact without a tracker", []string{art(`acked_fp: "` + fpA + `"`)}, promotedIssue, false, 0, "", nil},
		{"file and tracking: file wins", []string{
			file(promotedIssue, "kind: issue", "url: "+issueURL, "path: sheets/a.pdf", "sha256: "+goodSum), tr(task1)},
			promotedIssue, true, FileSource, checksumFP(goodSum).String(), nil},
		{"issue with a path still has its url", []string{file(promotedIssue, "kind: issue", "url: "+issueURL, "path: sheets/a.pdf")}, promotedIssue, true, FileSource, "", nil},
		{"agreeing old acks", []string{art(), tr(task1, `issue_fp: "`+fpA+`"`), tr(task2, `issue_fp: "`+fpA+`"`)}, promotedIssue, true, TrackedSource, fpA, []string{task1, task2}},
		{"disagreeing old acks", []string{art(), tr(task1, `issue_fp: "`+fpA+`"`), tr(task2, `issue_fp: "`+fpB+`"`)}, promotedIssue, true, TrackedSource, "", []string{task1, task2}},
		{"acked_fp beats old acks", []string{art(`acked_fp: "` + fpB + `"`), tr(task1, `issue_fp: "`+fpA+`"`)}, promotedIssue, true, TrackedSource, fpB, []string{task1}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			o, ok := load(t, tc.records...).Node(tc.node).Outside()
			if ok != tc.ok {
				t.Fatalf("ok = %v, want %v", ok, tc.ok)
			}
			if !ok {
				return
			}
			if o.Kind != tc.kind {
				t.Errorf("Kind = %v, want %v", o.Kind, tc.kind)
			}
			want := fingerprint.FP{}
			if tc.acked != "" {
				want = mustFP(t, tc.acked)
			}
			if o.Acked != want {
				t.Errorf("Acked = %v, want %v", o.Acked, want)
			}
			if tc.name == "issue with a path still has its url" && o.URL != issueURL {
				t.Errorf("URL = %q, want %q", o.URL, issueURL)
			}
			var holders []string
			for _, a := range o.OldAcks {
				holders = append(holders, a.Holder.ID)
			}
			if !slices.Equal(holders, tc.oldAcks) {
				t.Errorf("OldAcks holders = %v, want %v", holders, tc.oldAcks)
			}
		})
	}
}

func TestOutsideObservedAndChanged(t *testing.T) {
	g := load(t, file(promotedIssue, "kind: issue", "url: "+issueURL, `acked_fp: "`+fpA+`"`),
		file("task_x1x1x1", "tracked_in: ["+promotedIssue+"]"))
	art := g.Node(promotedIssue)
	art.observed = mustFP(t, fpB)
	o, _ := art.Outside()
	if o.Observed != art.observed || !o.Changed() {
		t.Errorf("Observed %v, Changed %v", o.Observed, o.Changed())
	}
	art.observed = mustFP(t, fpA)
	if o, _ = art.Outside(); o.Changed() {
		t.Error("Changed with Observed == Acked")
	}
	art.observed = fingerprint.FP{}
	if o, _ = art.Outside(); o.Changed() {
		t.Error("Changed with nothing observed")
	}
}

func TestObserveSetsTheArtifactsNotTheTasks(t *testing.T) {
	g := load(t, file(promotedIssue, "kind: issue", "url: "+issueURL, `acked_fp: "`+fpA+`"`),
		file("task_x1x1x1", "tracked_in: ["+promotedIssue+"]"))
	g.Observe(map[string]fingerprint.FP{issueURL: mustFP(t, fpB)})
	for _, id := range []string{promotedIssue, "task_x1x1x1"} {
		o, ok := g.Node(id).Outside()
		if !ok || o.Observed != mustFP(t, fpB) || !o.Changed() {
			t.Errorf("%s: Outside = %+v, %v", id, o, ok)
		}
	}
	g.Observe(nil)
	if o, _ := g.Node(promotedIssue).Outside(); !o.Observed.IsZero() {
		t.Error("a second Observe didn't replace the first")
	}
}

func TestEdgeWatches(t *testing.T) {
	g := load(t,
		file("art_2b4cdf", "kind: file", "path: sheets/a.pdf", "sha256: "+goodSum),
		file(promotedIssue, "kind: issue", "url: "+issueURL),
		file("task_x1x1x1", "tracked_in: ["+promotedIssue+"]"),
		file("task_x2x2x2"),
		file("task_x3x3x3", "blocked_by: [task_x1x1x1]"),
		file("part_a1a1a1", "datasheets: [art_2b4cdf]"),
		file("plan_a1a1a1", "status: accepted", "derived_from: task_x1x1x1"),
		file("plan_b1b1b1", "status: accepted", "derived_from: task_x2x2x2"),
		file("fnd_a1a1a1", "mentions: [art_2b4cdf]"),
		ev("ev_a1a1a1", "2026-11-22T09:00:00Z", "about: [task_x1x1x1]"),
	)
	for _, tc := range []struct {
		from, name string
		want       bool
	}{
		{"part_a1a1a1", "datasheets", true},
		{"plan_a1a1a1", "derived_from", true},
		{"plan_b1b1b1", "derived_from", false},
		{"task_x1x1x1", "tracked_in", false},
		{"task_x3x3x3", "blocked_by", false},
		{"fnd_a1a1a1", "mentions", false},
		{"ev_a1a1a1", "about", false},
	} {
		var found []*Edge
		for _, e := range g.Edges {
			if e.From.ID == tc.from && e.Name == tc.name {
				found = append(found, e)
			}
		}
		if len(found) == 0 {
			t.Errorf("%s %s: no edge", tc.from, tc.name)
			continue
		}
		for _, e := range found {
			if got := e.Watches(); got != tc.want {
				t.Errorf("%s %s Watches = %v, want %v", tc.from, tc.name, got, tc.want)
			}
		}
	}
}

// A fixed record never follows an outside source, even along an edge that
// propagates into a tracked record.
func TestEdgeWatchesNeverFromFixed(t *testing.T) {
	// testws can't be imported here (it imports graph), so edit a copy of
	// the shipped types.yaml by hand.
	data, err := fs.ReadFile(schema.FS, "types.yaml")
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, e := range [][2]string{
		{"    layer: knowing\n    fixed: true\n", "    layer: committing\n    fixed: true\n"},
		{"      about: {to: [any], propagates: false}\n      undermines", "      about: {to: [task], propagates: true}\n      undermines"},
	} {
		if !strings.Contains(text, e[0]) {
			t.Fatalf("types.yaml has no %q", e[0])
		}
		text = strings.Replace(text, e[0], e[1], 1)
	}
	fsys := fstest.MapFS{}
	files, _ := fs.Glob(schema.FS, "*")
	for _, f := range files {
		d, _ := fs.ReadFile(schema.FS, f)
		fsys[f] = &fstest.MapFile{Data: d}
	}
	fsys["types.yaml"] = &fstest.MapFile{Data: []byte(text)}
	reg, err := registry.Parse(fsys)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	for rel, text := range map[string]string{
		"artifact/" + promotedIssue + ".md": file(promotedIssue, "kind: issue", "url: "+issueURL),
		"task/task_x1x1x1.md":               file("task_x1x1x1", "tracked_in: ["+promotedIssue+"]"),
		"evidence/ev_a1a1a1.md":             ev("ev_a1a1a1", "2026-11-22T09:00:00Z", "about: [task_x1x1x1]"),
	} {
		write(t, filepath.Join(root, Dir, rel), text)
	}
	g, _, err := Load(root, reg, nil)
	if err != nil {
		t.Fatal(err)
	}
	e := edge(t, g, "ev_a1a1a1", "about")
	if !e.Def.Propagates || e.Target == nil || !e.Target.Tracked() {
		t.Fatalf("setup: edge propagates = %v, target tracked = %v", e.Def.Propagates, e.Target != nil && e.Target.Tracked())
	}
	if e.Watches() {
		t.Error("a fixed record's link watches")
	}
}

func TestChecksumFPIsMethodOne(t *testing.T) {
	if fp := checksumFP(goodSum); fp.Method != 1 {
		t.Errorf("method = %d, want 1", fp.Method)
	}
}

func TestOutsideAckedVia(t *testing.T) {
	const evid = "ev_a1a1a1"
	tests := []struct {
		name  string
		lines []string
		want  string
	}{
		{"set", []string{"acked_via: " + evid}, evid},
		{"unset", nil, ""},
		{"unresolved", []string{"acked_via: ev_zzzzzz"}, ""},
		{"not evidence", []string{"acked_via: task_x1x1x1"}, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			lines := append([]string{"kind: issue", "url: " + issueURL}, tc.lines...)
			g, _ := loadFiles(t, map[string]string{
				"artifact/" + promotedIssue + ".md": file(promotedIssue, lines...),
				"task/task_x1x1x1.md":               file("task_x1x1x1", "tracked_in: ["+promotedIssue+"]"),
				"evidence/" + evid + ".md":          ev(evid, "2026-11-22T09:00:00Z"),
			})
			o, ok := g.Node(promotedIssue).Outside()
			if !ok {
				t.Fatal("no outside")
			}
			got := ""
			if o.AckedVia != nil {
				got = o.AckedVia.ID
			}
			if got != tc.want {
				t.Errorf("AckedVia = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestWatchersInFileOrder(t *testing.T) {
	g := load(t,
		file(promotedIssue, "kind: issue", "url: "+issueURL),
		file("task_x1x1x1", "tracked_in: ["+promotedIssue+"]"),
		file("plan_b1b1b1", "status: accepted", "derived_from: task_x1x1x1"),
		file("plan_a1a1a1", "status: accepted", "derived_from: task_x1x1x1"),
	)
	o, _ := g.Node(promotedIssue).Outside()
	var from []string
	for _, e := range o.Watchers() {
		from = append(from, e.From.ID)
	}
	if want := []string{"plan_a1a1a1", "plan_b1b1b1"}; !slices.Equal(from, want) {
		t.Errorf("Watchers from %v, want %v", from, want)
	}
}

func TestTrackedInSortedByID(t *testing.T) {
	g := load(t, file(promotedIssue, "kind: issue", "url: "+issueURL),
		file("task_x2x2x2", "tracked_in: ["+promotedIssue+"]"), file("task_x1x1x1", "tracked_in: ["+promotedIssue+"]"))
	if got := nodeIDs(g.Node(promotedIssue).TrackedIn()...); !slices.Equal(got, []string{"task_x1x1x1", "task_x2x2x2"}) {
		t.Errorf("trackedIn = %v", got)
	}
}
