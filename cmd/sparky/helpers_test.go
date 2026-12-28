package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/internal/version"
)

// These are the helpers sparky's tests share. cmd/mason has its own copies:
// neither binary's tests import the other's.

var update = flag.Bool("update", false, "rewrite the golden files with what sparky prints")

var (
	isoDate = regexp.MustCompile(`\d{4}-\d{2}-\d{2}`)
	isoTime = regexp.MustCompile(`\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(Z|[+-]\d{2}:\d{2})?`)
)

func sparky(args ...string) (code int, stdout, stderr string) {
	var out, errb bytes.Buffer
	code = run(args, &out, &errb)
	return code, out.String(), errb.String()
}

// newWorkspace makes a workspace with records, and points sparky at it.
func newWorkspace(t *testing.T, records map[string]string) *testws.Workspace {
	t.Helper()
	useVersion(t, testws.Version)
	w := testws.NewWith(t, types(), records)
	t.Setenv("LOREMASON_WORKSPACE", w.Root)
	return w
}

func useVersion(t *testing.T, v string) {
	t.Helper()
	old := version.Loremason
	version.Loremason = v
	t.Cleanup(func() { version.Loremason = old })
}

const heldPart = "---\nid: part_a1b2c3\ntitle: AC100\nmanufacturer: Acme\npart_number: AC100\nlifecycle: active\ndatasheets: [%s]\ncreated: 2026-11-22\n---\n"

func fileArtifact(id, path, sum string) string {
	return "---\nid: " + id + "\ntitle: Sheet " + id + "\nkind: file\npath: " + path + "\nsha256: \"" + sum + "\"\ncreated: 2026-11-22\n---\n"
}

// goldenRun runs sparky with args and appends the command and what it printed.
func goldenRun(t *testing.T, sb *strings.Builder, args ...string) {
	t.Helper()
	code, out, errOut := sparky(args...)
	sb.WriteString("$ sparky " + strings.Join(args, " ") + "\n")
	fmt.Fprintf(sb, "exit %d\n", code)
	sb.WriteString("--- stdout\n" + out + "--- stderr\n" + errOut)
}

// compareGolden holds got to the golden file at path, or rewrites the file with
// it under -update.
func compareGolden(t *testing.T, path, got string) {
	t.Helper()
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
		t.Errorf("differs from %s; run with -update to rewrite it\n--- got\n%s\n--- want\n%s", path, got, want)
	}
}

// normalise hides what differs between runs: the workspace path,
// times and dates.
func normalise(w *testws.Workspace, s string) string {
	if real, err := filepath.EvalSymlinks(w.Root); err == nil && real != w.Root {
		s = strings.ReplaceAll(s, real, "<ws>")
	}
	s = strings.ReplaceAll(s, w.Root, "<ws>")
	s = isoTime.ReplaceAllString(s, "<time>")
	return isoDate.ReplaceAllString(s, "<date>")
}
