package main

import (
	"bytes"
	"testing"

	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/internal/version"
	"github.com/andycondon/loremason/packs/foreman/tracker"
	"github.com/andycondon/loremason/packs/foreman/tracker/trackertest"
)

// These tests cover the wiring: that each command calls the domain, prints
// what it returns, and exits with the right code. The rules are tested in
// their own packages, and parsing, help and exit codes in package cli.

func mason(args ...string) (code int, stdout, stderr string) {
	var out, errb bytes.Buffer
	code = run(args, &out, &errb)
	return code, out.String(), errb.String()
}

// newWorkspace makes a workspace with records, and points mason at it.
func newWorkspace(t *testing.T, records map[string]string) *testws.Workspace {
	t.Helper()
	useVersion(t, testws.Version)
	w := testws.NewWith(t, types(), records)
	t.Setenv("LOREMASON_WORKSPACE", w.Root)
	t.Setenv("LOREMASON_ISSUES_FETCH", "")
	useTracker(t, trackertest.NewStrict(t))
	useNoCommit(t)
	// The caller's own session must not leak into a test.
	for _, v := range sessionEnvVars {
		t.Setenv(v, "")
	}
	return w
}

// useTracker makes the views read issues through tr for the rest of the test.
func useTracker(t *testing.T, tr tracker.Tracker) {
	t.Helper()
	old := newTracker
	newTracker = func() tracker.Tracker { return tr }
	t.Cleanup(func() { newTracker = old })
}

// useNoCommit makes no commit hold any record for the rest of the test, as in
// a workspace outside git, and runs no git.
func useNoCommit(t *testing.T) {
	t.Helper()
	old := commitOf
	commitOf = func(root, rel string) string { return "" }
	t.Cleanup(func() { commitOf = old })
}

func useVersion(t *testing.T, v string) {
	t.Helper()
	old := version.Loremason
	version.Loremason = v
	t.Cleanup(func() { version.Loremason = old })
}

// This is mason's own help, which is part of its documentation.
const help = "mason creates and checks the records of a context graph, keeps the links\n" +
	"between them pinned, and answers questions about them.\n" +
	"\n" +
	"Usage:\n" +
	"  mason <command> [arguments]\n" +
	"\n" +
	"Commands:\n" +
	"  init               make a folder (by default this one) a workspace\n" +
	"  validate           check every record in the workspace, or only the one named\n" +
	"  new                create a record and print its path\n" +
	"  write-part         write or update the record of a part from an extraction file\n" +
	"  file-spot-check    file what a spot check of a part's record found\n" +
	"  issue-body         print a task's body, to file as an issue\n" +
	"  hollow             replace a task's content with a link to the issue that now holds it\n" +
	"  toolset            print the toolset that covers a product's files, and each of its tools' commands, as JSON\n" +
	"  install-toolsets   install each toolset a product in the workspace lists\n" +
	"  time-limit         run a command, stopping it and the processes it started when a time limit passes\n" +
	"  run                keep a build run's state, and print it as JSON\n" +
	"  sync               pin links and record fingerprints\n" +
	"  pages              write each initiative's page from the records, and delete the pages of initiatives that are gone\n" +
	"  revise             open a new revision before changing a record's meaning\n" +
	"  status             set the status of one or more records, leaving a trail on each\n" +
	"  progress           set the progress of one or more records whose type has progress (tasks)\n" +
	"  recheck            show what changed in a link's target, or with -m record that it still holds: re-pins each pinned link and records the current acknowledgement on each link that follows an outside source; a closed or fallen target is refused\n" +
	"  rehash             show how the source an artifact names changed since it was acknowledged, or with -m acknowledge the change, with the reason as evidence: a held file or an issue\n" +
	"  find               list the records whose title or body has all of the words\n" +
	"  held               say whether the workspace already holds a PDF\n" +
	"  pdf-text           print a PDF's text, page by page\n" +
	"  show               print a record's text and its links in both directions\n" +
	"  gate               say whether a task may be planned or built: print its content and exit 0 when it may go ahead (accepted, and its code model accepted if it has had one), else print why not and exit 1\n" +
	"  dependents         list the records that rely on a record, directly or through others\n" +
	"  stale              list the links that need a re-check, grouped by the record that changed: stale pins, reopened or orphaned commitments, doubted beliefs, sources acknowledged again\n" +
	"  reopened           list the commitments resting on a belief that has fallen\n" +
	"  where              show where an initiative stands\n" +
	"  session            name the initiative this session works under, or show it\n" +
	"  symbols            check that a symbol table is well formed, or diff two\n" +
	"\n" +
	"Run `mason <command> --help` for a command's arguments and flags.\n" +
	"\n" +
	"The workspace is the nearest folder, here or above, with a .loremason folder.\n" +
	"Set LOREMASON_WORKSPACE to use another.\n" +
	"\n" +
	"To name a session, set LOREMASON_SESSION (inside Claude Code, CLAUDE_CODE_SESSION_ID names it).\n" +
	"`new` attaches the record it writes to the session's activity when its type takes\n" +
	"--initiative (see `new <type> --help`), and `recheck -m`, `rehash -m` and\n" +
	"`file-spot-check` attach the evidence they write. LOREMASON_ACTOR says who ran it.\n" +
	"\n" +
	"`mason session <initiative>` names the session's initiative once. `new` then fills in\n" +
	"part_of from it when the type's part_of is only an initiative and --part-of is left\n" +
	"out, `new initiative` makes the new initiative the session's if it has none, and\n" +
	"`where` with no argument shows it. With no session, pass --part-of.\n" +
	"\n" +
	"Flags:\n" +
	"  --version   print the version and exit\n" +
	"  --help      show this help\n"

func TestHelp(t *testing.T) {
	if code, out, _ := mason("--help"); code != 0 || out != help {
		t.Errorf("exit %d:\n%s", code, out)
	}
}

func TestVersion(t *testing.T) {
	if code, out, _ := mason("--version"); code != 0 || out != "mason "+version.Loremason+"\n" {
		t.Errorf("exit %d: %q", code, out)
	}
}

func TestMarginHasMovedToSparky(t *testing.T) {
	newWorkspace(t, marginRecords("5.5 V"))
	for _, args := range [][]string{{"margin", chainID}, {"margin"}, {"margin", "--help"}, {"margin", "-x", "y", "z"}} {
		code, out, errOut := mason(args...)
		if code != 2 || out != "" || errOut != "mason: `mason margin` is now `sparky margin`\n" {
			t.Errorf("%v: exit %d, stdout %q, stderr %q", args, code, out, errOut)
		}
	}
}
