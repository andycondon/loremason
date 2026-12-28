package main

import (
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/version"
)

// This is sparky's own help, which is part of its documentation.
const help = "sparky checks the electrical design records of a context graph: the chains\n" +
	"of parts that carry power from a supply to its loads, the circuit a board\n" +
	"is meant to be wired as, and the drawing of the board. It changes an intended\n" +
	"circuit only when a person approves.\n" +
	"\n" +
	"Usage:\n" +
	"  sparky <command> [arguments]\n" +
	"\n" +
	"Commands:\n" +
	"  margin   compute a chain's voltage and current margins, from the supply to each load\n" +
	"  check    check a board's intended circuit against the records, and its drawing against both\n" +
	"  accept   show what a drawing would change in an intended circuit, and write it once approved\n" +
	"\n" +
	"Run `sparky <command> --help` for a command's arguments and flags.\n" +
	"\n" +
	"The workspace is the nearest folder, here or above, with a .loremason folder.\n" +
	"Set LOREMASON_WORKSPACE to use another.\n" +
	"\n" +
	"Flags:\n" +
	"  --version   print the version and exit\n" +
	"  --help      show this help\n"

func TestHelp(t *testing.T) {
	if code, out, _ := sparky("--help"); code != 0 || out != help {
		t.Errorf("exit %d:\n%s", code, out)
	}
}

func TestVersion(t *testing.T) {
	if code, out, _ := sparky("--version"); code != 0 || out != "sparky "+version.Loremason+"\n" {
		t.Errorf("exit %d: %q", code, out)
	}
}

func TestBadIssueFetchSettingIsIgnored(t *testing.T) {
	newWorkspace(t, marginRecords("5.5 V"))
	t.Setenv("LOREMASON_ISSUES_FETCH", "sometimes")
	code, out, errOut := sparky("margin", chainID)
	if code != 0 || !strings.HasSuffix(out, "result: pass\n") || errOut != "" {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestOutsideAWorkspace(t *testing.T) {
	t.Setenv("LOREMASON_WORKSPACE", "")
	t.Chdir(t.TempDir())
	code, out, errOut := sparky("margin", chainID)
	if code != 1 || out != "" || !strings.HasPrefix(errOut, "sparky: no workspace here") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestWarnsOfAnotherVersion(t *testing.T) {
	newWorkspace(t, marginRecords("5.5 V"))
	useVersion(t, "other")
	code, _, errOut := sparky("margin", chainID)
	if want := "sparky: warning: this is sparky other, but the workspace uses test\n"; code != 0 || errOut != want {
		t.Errorf("exit %d, stderr %q, want %q", code, errOut, want)
	}
}
