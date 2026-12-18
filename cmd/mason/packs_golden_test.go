package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/testws"
)

// packsNormalise is normalise, and also hides the IDs of records the case made.
func packsNormalise(w *testws.Workspace, s string, newIDs ...string) string {
	s = normalise(w, s)
	for _, id := range newIDs {
		s = strings.ReplaceAll(s, id, "<new-id>")
	}
	return s
}

// packsBase is the workspace every case starts from: an initiative, and a
// chain that belongs to it.
func packsBase(t *testing.T) map[string]string {
	t.Helper()
	files := initiativeWorkspace(t)
	for rel, text := range marginRecords("5 V") {
		if rel == "chain/"+chainID+".md" {
			text = strings.Replace(text, "part_of: []", "part_of: ["+ini+"]", 1)
		}
		files[rel] = text
	}
	return files
}

// newRecord runs mason new for a type, then writes the transcript and the new
// file with the new ID hidden. The command runs once.
func newRecord(t *testing.T, w *testws.Workspace, sb *strings.Builder, args ...string) {
	t.Helper()
	var part strings.Builder
	code, out, errOut := mason(args...)
	part.WriteString("$ mason " + strings.Join(args, " ") + "\n")
	part.WriteString("exit " + strconv.Itoa(code) + "\n--- stdout\n" + out + "--- stderr\n" + errOut)
	if code != 0 {
		t.Fatalf("%v: exit %d, stderr %q", args, code, errOut)
	}
	line := strings.TrimSpace(strings.SplitN(out, "\n", 2)[0])
	id := strings.TrimSuffix(filepath.Base(line), ".md")
	goldenFile(t, &part, w, mustRel(t, w, strings.TrimPrefix(line, w.Root+"/")))
	sb.WriteString(strings.ReplaceAll(part.String(), id, "<new-id>"))
}

func mustRel(t *testing.T, w *testws.Workspace, p string) string {
	t.Helper()
	if !filepath.IsAbs(p) {
		return p
	}
	r, err := filepath.Rel(w.Root, p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestPacksGolden(t *testing.T) {
	const title = "Reading files: safely"
	cases := []struct {
		name  string
		files func(t *testing.T) map[string]string
		run   func(t *testing.T, w *testws.Workspace, sb *strings.Builder)
	}{
		{name: "first-ack",
			files: func(t *testing.T) map[string]string {
				files := promotedFiles(t)
				for rel, text := range packsBase(t) {
					if strings.HasPrefix(rel, "chain/") || strings.HasPrefix(rel, "part/") || strings.HasPrefix(rel, "artifact/art_aaaaaa") {
						files[rel] = text
					}
				}
				return files
			},
			run: func(t *testing.T, w *testws.Workspace, sb *strings.Builder) {
				useTracker(t, issueFake("Issue title", "Body."))
				goldenRun(t, sb, "sync")
				goldenRun(t, sb, "where", "search")
				goldenFile(t, sb, w, "graph/artifact/art_a1a1a1.md")
				goldenFile(t, sb, w, "graph/task/task_p1p1p1.md")
				goldenRun(t, sb, "validate")
			}},
		{name: "new-task", files: packsBase,
			run: func(t *testing.T, w *testws.Workspace, sb *strings.Builder) {
				newRecord(t, w, sb, "new", "task", "--title", title)
			}},
		{name: "chain-commands",
			files: func(t *testing.T) map[string]string {
				files := packsBase(t)
				files["decision/dec_d4d4d4.md"] = rec("dec_d4d4d4", "Use the rail", "status: proposed", "part_of: "+ini, "mentions: [chain_c1c1c1]")
				return files
			},
			run: func(t *testing.T, w *testws.Workspace, sb *strings.Builder) {
				for _, args := range [][]string{
					{"sync"}, {"show", "chain_c1c1c1"}, {"find", "5 V rail"}, {"where", "search"},
					{"dependents", "chain_c1c1c1"}, {"revise", "--non-breaking", "chain_c1c1c1"}, {"recheck", "dec_d4d4d4", "chain_c1c1c1"},
				} {
					goldenRun(t, sb, args...)
				}
				goldenFile(t, sb, w, "initiatives/search/README.md")
				goldenFile(t, sb, w, "graph/chain/chain_c1c1c1.md")
			}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorkspace(t, c.files(t))
			onlyGitOnThePath(t)
			t.Setenv("LOREMASON_SESSION", "sess-1")
			var sb strings.Builder
			goldenRun(t, &sb, "session", "search")
			c.run(t, w, &sb)
			got := packsNormalise(w, sb.String())
			path := filepath.Join("testdata", "packs", c.name+".txt")
			if *update {
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Errorf("%s differs from %s; run with -update to rewrite it\n--- got\n%s\n--- want\n%s", c.name, path, got, want)
			}
		})
	}
}

// onlyGitOnThePath makes git the only program on the PATH, so a case proves
// mason works with no sparky installed.
func onlyGitOnThePath(t *testing.T) {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	if err := os.Symlink(git, filepath.Join(bin, "git")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}
