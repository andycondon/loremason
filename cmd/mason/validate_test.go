package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/page"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateCleanWorkspace(t *testing.T) {
	newWorkspace(t, nil)
	if code, out, errOut := mason("validate"); code != 0 || errOut != "" || out != "0 records: 0 errors, 0 warnings\n" {
		t.Errorf("exit %d, stderr %q, stdout %q", code, errOut, out)
	}
}

func TestValidateSaysNothingAboutThePages(t *testing.T) {
	w := newWorkspace(t, map[string]string{
		"initiative/ini_a1a1a1.md": iniRec("ini_a1a1a1", "one"),
		"initiative/ini_b2b2b2.md": iniRec("ini_b2b2b2", "two"),
	})
	mustMason(t, "sync")
	require.NoError(t, os.RemoveAll(filepath.Dir(w.Path("../"+page.Path("one")))))
	w.Write("../"+page.Path("two"), "# Two\n\n"+page.Marker+"\n")
	w.Write("../"+page.Path("gone"), "# Gone\n\n"+page.Marker+"\n")

	code, out, errOut := mason("validate")
	assert.Equal(t, 0, code, errOut)
	assert.Contains(t, out, "2 records: 0 errors")
	assert.NotContains(t, out, "initiatives/")
}

func TestVersionMismatchWarns(t *testing.T) {
	newWorkspace(t, nil)
	useVersion(t, "other")
	if code, _, errOut := mason("validate"); code != 0 || errOut != "mason: warning: this is mason other, but the workspace uses test\n" {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
}

func TestNoWorkspace(t *testing.T) {
	t.Setenv("LOREMASON_WORKSPACE", "")
	t.Chdir(t.TempDir())
	if code, _, errOut := mason("validate"); code != 1 || !strings.Contains(errOut, "no workspace here") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
}

const heldPart = "---\nid: part_a1b2c3\ntitle: AC100\nmanufacturer: Acme\npart_number: AC100\nlifecycle: active\ndatasheets: [%s]\ncreated: 2026-11-22\n---\n"

func fileArtifact(id, path, sum string) string {
	return "---\nid: " + id + "\ntitle: Sheet " + id + "\nkind: file\npath: " + path + "\nsha256: \"" + sum + "\"\ncreated: 2026-11-22\n---\n"
}
