package main

import (
	"flag"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/graph"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNew(t *testing.T) {
	w := newWorkspace(t, map[string]string{
		"initiative/" + sessionIni + ".md": "---\nid: " + sessionIni + "\ntitle: Search\nslug: search\nstatus: active\ncreated: 2026-11-22\n---\n\nBody.\n",
	})
	code, out, errOut := mason("new", "tech-spec", "--title", "Reading files safely", "--part-of", "search")
	path := strings.TrimSuffix(out, "\n")
	if code != 0 || errOut != "" || filepath.Dir(path) != filepath.Join(w.Root, "graph", "tech-spec") {
		t.Fatalf("exit %d, stderr %q, stdout %q", code, errOut, out)
	}
	if data, err := os.ReadFile(path); err != nil || !strings.Contains(string(data), "title: Reading files safely\n") {
		t.Errorf("%v\n%s", err, data)
	}
}

const sessionIni = "ini_a1b2c3"

const otherIni = "ini_d4e5f6"

func TestNewGeneratedFlagsNeverCollideWithItsOwn(t *testing.T) {
	own := map[string]bool{"title": true, "initiative": true, "help": true, "h": true}
	reg := types()
	for _, typ := range reg.Types {
		seen := map[string]string{}
		for name := range typ.Edges {
			f := edgeFlag(name)
			if own[f] {
				t.Errorf("%s: edge %s makes --%s, which new uses", typ.Name, name, f)
			}
			if prev, ok := seen[f]; ok {
				t.Errorf("%s: edges %s and %s both make --%s", typ.Name, prev, name, f)
			}
			seen[f] = name
		}
		// And declaring them all must not panic on a repeated name.
		fs := flag.NewFlagSet(typ.Name, flag.ContinueOnError)
		newCmd.SetupFor(fs, typ.Name)
	}
}

// ---- what new does beside writing the record ----

// A requirement written under an accepted PRD is refused, writing nothing,
// without --reopen. With it, the PRD goes back to proposed,
// with a trail naming the requirement, the session and the actor.
func TestNewRequirementPutsItsAcceptedPRDBackToProposed(t *testing.T) {
	w := newWorkspace(t, map[string]string{
		"initiative/ini_a1a1a1.md":  iniRec("ini_a1a1a1", "search"),
		"prd/prd_a1a1a1.md":         rec("prd_a1a1a1", "Search", "status: accepted", "part_of: ini_a1a1a1"),
		"requirement/req_a1a1a1.md": rec("req_a1a1a1", "Results in a second", "statement: Results in a second", "part_of: [prd_a1a1a1]"),
	})
	mustMason(t, "sync")
	t.Setenv("LOREMASON_SESSION", "k1")
	t.Setenv("LOREMASON_ACTOR", "act_a1a1a1")
	before := w.Read("prd/prd_a1a1a1.md")
	code, out, errOut := mason("new", "requirement", "--title", "Ranks by date", "--part-of", "prd_a1a1a1")
	require.Equal(t, 1, code, errOut)
	assert.Empty(t, out)
	assert.Contains(t, errOut, "prd_a1a1a1 is accepted, so it is locked")
	assert.Equal(t, before, w.Read("prd/prd_a1a1a1.md"))
	code, _, errOut = mason("new", "requirement", "--title", "Ranks by date", "--part-of", "prd_a1a1a1", "--reopen")
	require.Equal(t, 0, code, errOut)
	req := newRecordOnDisk(t, w.Root, "requirement", "req_a1a1a1")
	prd := nodeOnDisk(t, w.Root, "prd_a1a1a1")
	assert.Equal(t, "proposed", prd.Status())
	trail, ok := prd.StatusSet()
	require.True(t, ok, "the PRD has no status trail")
	assert.Equal(t, graph.StatusSet{Status: "proposed", By: graph.SetByNew, Changed: graph.Ref{Name: req}, Session: "k1", Actor: "act_a1a1a1"}, trail)
}

// A new initiative becomes the initiative of a session that has none.
func TestNewInitiativeBindsTheSessionToIt(t *testing.T) {
	root := twoInitiatives(t)
	code, _, errOut := mason("new", "initiative", "--title", "Fresh start")
	require.Equal(t, 0, code, errOut)
	created := newRecordOnDisk(t, root, "initiative", sessionIni, otherIni)
	actv := sessionActivity()
	assert.Equal(t, []string{created}, partOfOnDisk(t, root, actv))
}

// When the session can't be bound to the new initiative, the command fails
// and no initiative record is left behind.
func TestNewInitiativeKeepsNothingWhenTheBindingFails(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a folder that refuses writes")
	}
	root := twoInitiatives(t)
	initiatives := func() []string {
		entries, err := os.ReadDir(filepath.Join(root, "graph", "initiative"))
		require.NoError(t, err)
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		return names
	}
	before := initiatives()
	activity := filepath.Join(root, "graph", "activity")
	require.NoError(t, os.MkdirAll(activity, 0o755))
	require.NoError(t, os.Chmod(activity, 0o555))
	t.Cleanup(func() { _ = os.Chmod(activity, 0o755) })
	code, _, _ := mason("new", "initiative", "--title", "Fresh start")
	assert.NotEqual(t, 0, code)
	assert.Equal(t, before, initiatives())
}

// Without --part-of, a record whose part_of can only be an initiative is
// filed under the session's initiative, or the one --initiative names; a
// step's part_of (a plan) and a new activity's are left alone.
func TestNewWithoutPartOfFilesTheRecordUnderTheSessionsInitiative(t *testing.T) {
	t.Run("the session's initiative", func(t *testing.T) {
		w := sessionWorkspaceWith(t, nil)
		code, _, errOut := mason("new", "task", "--title", "Something")
		require.Equal(t, 0, code, errOut)
		task := newRecordOnDisk(t, w.Root, "task")
		assert.Equal(t, []string{sessionIni}, partOfOnDisk(t, w.Root, task))
	})
	t.Run("the initiative --initiative names", func(t *testing.T) {
		root := twoInitiatives(t)
		code, _, errOut := mason("new", "task", "--title", "Something", "--initiative", "search")
		require.Equal(t, 0, code, errOut)
		task := newRecordOnDisk(t, root, "task")
		assert.Equal(t, []string{sessionIni}, partOfOnDisk(t, root, task))
	})
	t.Run("not a step", func(t *testing.T) {
		w := sessionWorkspaceWith(t, nil)
		code, _, errOut := mason("new", "step", "--title", "Something")
		require.Equal(t, 0, code, errOut)
		step := newRecordOnDisk(t, w.Root, "step")
		assert.Empty(t, partOfOnDisk(t, w.Root, step))
	})
	t.Run("not an activity", func(t *testing.T) {
		w := sessionWorkspaceWith(t, nil)
		code, _, errOut := mason("new", "activity", "--title", "Something")
		require.Equal(t, 0, code, errOut)
		actv := newRecordOnDisk(t, w.Root, "activity", sessionActivity())
		assert.Empty(t, partOfOnDisk(t, w.Root, actv))
	})
}
