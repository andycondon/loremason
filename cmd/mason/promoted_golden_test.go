package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/packs/foreman/issuecache/cachetest"
	"github.com/andycondon/loremason/packs/foreman/tracker"
)

func TestPromotedGolden(t *testing.T) {
	driftA := tracker.Issue{Title: "Issue title", Body: "one\nsame\n"}
	driftFiles := promotedFiles(t)
	driftFiles["artifact/art_a1a1a1.md"] = rec("art_a1a1a1", "Issue one", "kind: issue", "url: "+issueURL, "acked_fp: \""+driftA.Fingerprint().String()+"\"")
	driftFiles["plan/plan_p1p1p1.md"] = rec("plan_p1p1p1", "Plan", "status: accepted", "part_of: "+ini, "derived_from: [task_p1p1p1]")

	driftCache := func(t *testing.T, w *testws.Workspace) {
		cachetest.Issue(t, w, issueURL, "Issue title", "two\nsame\n", cachetest.CheckedAt(time.Now().Add(-3*time.Hour)), cachetest.Acknowledged("Issue title", "one\nsame\n"))
	}

	// held is a workspace's held datasheet and the parts that cite it.
	held := func(files map[string]string) map[string]string {
		files["artifact/art_d1d1d1.md"] = fileArtifact("art_d1d1d1", "datasheets/a.pdf", testws.SumHex([]byte("sheet v1")))
		for _, id := range []string{"part_a1a1a1", "part_b1b1b1"} {
			p := strings.Replace(heldPart, "%s", "art_d1d1d1", 1)
			p = strings.Replace(p, "id: part_a1b2c3", "id: "+id, 1)
			files["part/"+id+".md"] = strings.Replace(p, "title: AC100", "title: AC100 "+id, 1)
		}
		return files
	}
	ackFileFiles := held(promotedFiles(t))
	ackFileFiles["finding/fnd_a1a1a1.md"] = "---\nid: fnd_a1a1a1\ntitle: Sheet notes\nmentions: [art_d1d1d1]\ncreated: 2026-11-22\n---\n\nNotes on the sheet.\n"

	cases := []struct {
		name  string
		files map[string]string
		off   bool
		fake  tracker.Tracker
		cache func(*testing.T, *testws.Workspace)
		cmds  [][]string
		// read lists workspace files to print after the commands, in order. An
		// entry with a * is globbed under the root; matches are sorted.
		read []string
		// disk is files written under the root before any command.
		disk map[string]string
	}{
		{name: "drift", files: driftFiles, fake: issueFake("Issue title", "two\nsame\n"),
			cache: func(t *testing.T, w *testws.Workspace) {
				cachetest.Issue(t, w, issueURL, "Issue title", "two\nsame\n", cachetest.CheckedAt(time.Now().Add(-3*time.Hour)), cachetest.Acknowledged("Issue title", "one\nsame\n"))
			},
			cmds: [][]string{{"stale"}, {"where", "search"}, {"recheck", "plan_p1p1p1", "task_p1p1p1"},
				{"rehash", "art_a1a1a1"}, {"rehash", "art_a1a1a1", "-m", "the issue changed"}, {"stale"},
				{"recheck", "plan_p1p1p1", "task_p1p1p1"},
				{"recheck", "plan_p1p1p1", "task_p1p1p1", "-m", "still holds"}, {"stale"}},
			read: []string{"graph/artifact/art_a1a1a1.md", "graph/task/task_p1p1p1.md", "graph/evidence/*.md"}},
		{name: "ack-issue", files: driftFiles, fake: issueFake("Issue title", "two\nsame\n"), cache: driftCache,
			cmds: [][]string{{"where", "search"}, {"rehash", "art_a1a1a1"}, {"rehash", "art_a1a1a1", "-m", "the issue changed"}, {"stale"}}},
		{name: "ack-file", files: ackFileFiles, off: true, disk: map[string]string{"datasheets/a.pdf": "sheet v2"},
			cmds: [][]string{{"validate"}, {"recheck", "part_a1a1a1", "art_d1d1d1"}, {"rehash", "art_d1d1d1"},
				{"rehash", "art_d1d1d1", "-m", "the sheet was revised"}, {"stale"}, {"validate"},
				{"recheck", "part_a1a1a1", "art_d1d1d1"}, {"recheck", "part_a1a1a1", "art_d1d1d1", "-m", "still holds"}, {"stale"}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorkspace(t, c.files)
			if c.off {
				t.Setenv("LOREMASON_ISSUES_FETCH", "off")
			}
			if c.fake != nil {
				useTracker(t, c.fake)
			}
			if c.cache != nil {
				c.cache(t, w)
			}
			for rel, text := range c.disk {
				path := filepath.Join(w.Root, rel)
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			var sb strings.Builder
			goldenRun(t, &sb, "sync")
			for _, args := range c.cmds {
				goldenRun(t, &sb, args...)
			}
			for _, rel := range c.read {
				rels := []string{rel}
				if strings.Contains(rel, "*") {
					var err error
					if rels, err = filepath.Glob(filepath.Join(w.Root, rel)); err != nil {
						t.Fatal(err)
					}
					sort.Strings(rels)
					// Evidence file names carry random IDs, so order the
					// matches by their normalised text instead.
					text := map[string]string{}
					for _, m := range rels {
						b, err := os.ReadFile(m)
						if err != nil {
							t.Fatal(err)
						}
						text[m] = normalise(w, string(b))
					}
					sort.SliceStable(rels, func(i, j int) bool { return text[rels[i]] < text[rels[j]] })
					for i, m := range rels {
						if rels[i], err = filepath.Rel(w.Root, m); err != nil {
							t.Fatal(err)
						}
					}
				}
				for _, r := range rels {
					goldenFile(t, &sb, w, r)
				}
			}
			got := normalise(w, sb.String())
			checkGolden(t, filepath.Join("testdata", "promoted", c.name+".txt"), got)
		})
	}
}
