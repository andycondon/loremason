package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/packs/foreman/issuecache/cachetest"
	"github.com/andycondon/loremason/packs/foreman/tracker"
	"github.com/andycondon/loremason/packs/foreman/tracker/trackertest"
)

var update = flag.Bool("update", false, "rewrite the promoted golden files with what mason prints")

var (
	evidenceID = regexp.MustCompile(`ev_[0-9a-z]{6}`)
	isoDate    = regexp.MustCompile(`\d{4}-\d{2}-\d{2}`)
	isoTime    = regexp.MustCompile(`\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(Z|[+-]\d{2}:\d{2})?`)
)

// goldenRun runs mason with args and appends the command and what it printed.
func goldenRun(t *testing.T, sb *strings.Builder, args ...string) {
	t.Helper()
	code, out, errOut := mason(args...)
	sb.WriteString("$ mason " + strings.Join(args, " ") + "\n")
	fmt.Fprintf(sb, "exit %d\n", code)
	sb.WriteString("--- stdout\n" + out + "--- stderr\n" + errOut)
}

// goldenFile appends the text of a workspace file, named relative to its root.
func goldenFile(t *testing.T, sb *strings.Builder, w *testws.Workspace, rel string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(w.Root, rel))
	if err != nil {
		t.Fatal(err)
	}
	sb.WriteString("=== " + rel + "\n" + string(b))
}

// normalise hides what differs between runs: the workspace path, new
// evidence IDs, times and dates.
func normalise(w *testws.Workspace, s string) string {
	if real, err := filepath.EvalSymlinks(w.Root); err == nil && real != w.Root {
		s = strings.ReplaceAll(s, real, "<ws>")
	}
	s = strings.ReplaceAll(s, w.Root, "<ws>")
	s = evidenceID.ReplaceAllString(s, "ev_<id>")
	s = isoTime.ReplaceAllString(s, "<time>")
	return isoDate.ReplaceAllString(s, "<date>")
}

func TestPromotedGolden(t *testing.T) {
	const moved = "https://github.com/o/r/issues/9"
	cached := func(t *testing.T, w *testws.Workspace, opts ...cachetest.Option) {
		opts = append([]cachetest.Option{cachetest.CheckedAt(time.Now().Add(-3 * time.Hour))}, opts...)
		cachetest.Issue(t, w, issueURL, "Cached title", "Cached body.", opts...)
	}
	unreached := func(kind tracker.ErrorKind) *trackertest.Fake {
		f := trackertest.New()
		f.Errs["Updated"] = &tracker.Error{Kind: kind}
		return f
	}
	std := [][]string{{"where", "search"}, {"show", "task_p1p1p1"}, {"find", "Promoted"}}

	driftA := tracker.Issue{Title: "Issue title", Body: "one\nsame\n"}
	driftFiles := promotedFiles(t)
	driftFiles["task/task_p1p1p1.md"] = strings.Replace(driftFiles["task/task_p1p1p1.md"],
		"tracked_in: [art_a1a1a1]\n", "tracked_in: [art_a1a1a1]\nissue_fp: \""+driftA.Fingerprint().String()+"\"\n", 1)
	driftFiles["plan/plan_p1p1p1.md"] = rec("plan_p1p1p1", "Plan", "status: accepted", "part_of: "+ini, "derived_from: [task_p1p1p1]")

	movedFake := trackertest.New()
	movedFake.Transfers[issueURL] = moved
	movedFake.Issues[moved] = tracker.Issue{Ref: tracker.Ref{URL: moved}, Title: "Moved", Body: "Body.", State: tracker.Open, Updated: issueTime}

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

	promotedTask := func(id, art, fp string) string {
		return "---\nid: " + id + "\ntitle: Promoted " + id + "\nstatus: accepted\npart_of: " + ini + "\ntracked_in: [" + art + "]\nissue_fp: \"" + fp + "\"\ncreated: 2026-11-22\n---\n\nSee the issue.\n"
	}
	issueURLn := func(n int) string { return fmt.Sprintf("https://github.com/o/r/issues/%d", n) }
	upgradeFiles := held(promotedFiles(t))
	delete(upgradeFiles, "part/part_b1b1b1.md")
	delete(upgradeFiles, "task/task_p1p1p1.md")
	for n, id := range []string{"1", "2", "3"} {
		art := "art_a" + id + "a" + id + "a" + id
		upgradeFiles["artifact/"+art+".md"] = rec(art, "Issue "+id, "kind: issue", "url: "+issueURLn(n+1))
		fp := driftA.Fingerprint()
		if n > 0 {
			fp = tracker.Issue{Title: "Issue title", Body: "same\n"}.Fingerprint()
		}
		upgradeFiles["task/task_p"+id+"p"+id+"p"+id+".md"] = promotedTask("task_p"+id+"p"+id+"p"+id, art, fp.String())
	}
	upgradeCache := func(t *testing.T, w *testws.Workspace) {
		at := cachetest.CheckedAt(time.Now().Add(-3 * time.Hour))
		cachetest.Issue(t, w, issueURLn(1), "Issue title", "two\nsame\n", at, cachetest.Acknowledged("Issue title", "one\nsame\n"))
		cachetest.Issue(t, w, issueURLn(2), "Issue title", "same\n", at)
		cachetest.Issue(t, w, issueURLn(3), "Issue title", "same\n", at)
	}

	conflictFiles := promotedFiles(t)
	delete(conflictFiles, "task/task_p1p1p1.md")
	conflictFiles["artifact/art_a2a2a2.md"] = rec("art_a2a2a2", "Issue two", "kind: issue", "url: "+issueURLn(2))
	conflictFiles["task/task_p1p1p1.md"] = promotedTask("task_p1p1p1", "art_a1a1a1", driftA.Fingerprint().String())
	conflictFiles["task/task_p2p2p2.md"] = promotedTask("task_p2p2p2", "art_a1a1a1", tracker.Issue{Title: "Issue title", Body: "other\n"}.Fingerprint().String())
	conflictFiles["task/task_p3p3p3.md"] = promotedTask("task_p3p3p3", "art_a2a2a2", driftA.Fingerprint().String())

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
		// nosync skips the leading sync.
		nosync bool
		// disk is files written under the root before any command.
		disk map[string]string
	}{
		{name: "fetched", fake: issueFake("Renamed", "Body.")},
		{name: "never-fetched", fake: unreached(tracker.NotReached)},
		{name: "not-reached-cached", fake: unreached(tracker.NotReached), cache: func(t *testing.T, w *testws.Workspace) { cached(t, w) }},
		{name: "not-logged-in-cached", fake: unreached(tracker.NotLoggedIn), cache: func(t *testing.T, w *testws.Workspace) { cached(t, w) }},
		{name: "off-cached", off: true, cache: func(t *testing.T, w *testws.Workspace) { cached(t, w) }},
		{name: "off-never", off: true},
		{name: "deleted", fake: trackertest.New()},
		{name: "moved", fake: movedFake, cmds: std, read: []string{"graph/artifact/art_a1a1a1.md"}},
		{name: "expired", fake: issueFake("Renamed", "Body."), cache: func(t *testing.T, w *testws.Workspace) { cached(t, w, cachetest.State(tracker.Closed)) }},
		{name: "first-ack", fake: issueFake("Issue title", "Body."), cmds: [][]string{{"where", "search"}}, read: []string{"graph/task/task_p1p1p1.md", "graph/artifact/art_a1a1a1.md"}},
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
		{name: "old-field", files: driftFiles, off: true, nosync: true, cache: driftCache,
			cmds: [][]string{{"validate"}, {"where", "search"}, {"rehash", "art_a1a1a1", "-m", "the issue changed"}},
			read: []string{"graph/artifact/art_a1a1a1.md"}},
		{name: "upgrade", files: upgradeFiles, off: true, disk: map[string]string{"datasheets/a.pdf": "sheet v1"}, cache: upgradeCache,
			cmds: [][]string{{"validate"}, {"where", "search"}, {"stale"}},
			read: []string{"graph/artifact/art_a1a1a1.md", "graph/artifact/art_a2a2a2.md", "graph/artifact/art_a3a3a3.md", "graph/artifact/art_d1d1d1.md"}},
		{name: "upgrade-conflict", files: conflictFiles, off: true, cmds: [][]string{},
			read: []string{"graph/task/task_p1p1p1.md", "graph/task/task_p2p2p2.md", "graph/task/task_p3p3p3.md", "graph/artifact/art_a1a1a1.md", "graph/artifact/art_a2a2a2.md"}},
		{name: "sync", fake: issueFake("Renamed", "Body."), cmds: [][]string{}, read: []string{"initiatives/search/README.md"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			files := c.files
			if files == nil {
				files = promotedFiles(t)
			}
			w := newWorkspace(t, files)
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
			cmds := c.cmds
			if cmds == nil && len(c.read) == 0 {
				cmds = std
			}
			var sb strings.Builder
			if !c.nosync {
				goldenRun(t, &sb, "sync")
			}
			for _, args := range cmds {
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
			golden := filepath.Join("testdata", "promoted", c.name+".txt")
			if *update {
				if err := os.MkdirAll(filepath.Dir(golden), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Errorf("got:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}
