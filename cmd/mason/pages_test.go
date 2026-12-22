package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/andycondon/loremason/internal/page"
	"github.com/andycondon/loremason/internal/testws"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// initiativesOnDisk returns each file under the workspace's initiatives
// folder by its slash path relative to the root, empty when there is no
// folder.
func initiativesOnDisk(t *testing.T, w *testws.Workspace) map[string]string {
	t.Helper()
	out := map[string]string{}
	dir := filepath.Join(w.Root, "initiatives")
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return out
	}
	require.NoError(t, filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(w.Root, p)
		out[filepath.ToSlash(rel)] = string(b)
		return err
	}))
	return out
}

// pagesWorkspace has two initiatives, "one" with no page and "two" with an out
// of date one, and a generated page for "gone", which has no initiative.
func pagesWorkspace(t *testing.T) *testws.Workspace {
	t.Helper()
	w := newWorkspace(t, map[string]string{
		"initiative/ini_a1a1a1.md": iniRec("ini_a1a1a1", "one"),
		"initiative/ini_b2b2b2.md": iniRec("ini_b2b2b2", "two"),
	})
	for _, s := range []string{"two", "gone"} {
		w.Write("../"+page.Path(s), "# Old\n\n"+page.Marker+"\n")
	}
	return w
}

func TestPages(t *testing.T) {
	w := pagesWorkspace(t)

	code, out, errOut := mason("pages")
	assert.Equal(t, 0, code)
	assert.Empty(t, errOut)
	files := initiativesOnDisk(t, w)
	assert.Contains(t, files[page.Path("one")], "Find things.")
	assert.Contains(t, files[page.Path("two")], "Find things.")
	assert.NotContains(t, files, page.Path("gone"))
	for _, s := range []string{"one", "two", "gone"} {
		assert.Contains(t, out, page.Path(s))
	}

	code, out, _ = mason("pages")
	assert.Equal(t, 0, code)
	assert.Equal(t, "nothing to do\n", out)
	assert.Equal(t, files, initiativesOnDisk(t, w))
}

func TestPagesDryRunChangesNothing(t *testing.T) {
	w := pagesWorkspace(t)
	before := initiativesOnDisk(t, w)

	code, out, _ := mason("pages", "--dry-run")
	assert.Equal(t, 0, code)
	assert.Contains(t, out, "initiatives/two/README.md: would rewrite the page")
	assert.Equal(t, before, initiativesOnDisk(t, w))
}

func TestPagesLeavesAHandWrittenPageAlone(t *testing.T) {
	w := pagesWorkspace(t)
	w.Write("../"+page.Path("two"), "# Mine\n")

	code, out, _ := mason("pages")
	assert.Equal(t, 1, code)
	files := initiativesOnDisk(t, w)
	assert.Equal(t, "# Mine\n", files[page.Path("two")])
	assert.Contains(t, out, "initiatives/two/README.md: skipped, since it is hand-written")
	assert.Contains(t, files[page.Path("one")], "Find things.")
}

func TestPagesKeepsThePageOfABrokenRecord(t *testing.T) {
	w := pagesWorkspace(t)
	code, _, _ := mason("pages")
	require.Equal(t, 0, code)
	before := initiativesOnDisk(t, w)[page.Path("one")]
	w.Write("initiative/ini_a1a1a1.md", "---\nid: [\n---\n")

	code, out, errOut := mason("pages")
	assert.Equal(t, 0, code)
	assert.Equal(t, "initiatives/one/README.md: kept, since the records have errors; fix what `mason validate` reports, then run `mason pages`\n", out)
	assert.Equal(t, before, initiativesOnDisk(t, w)[page.Path("one")])
	assert.Contains(t, errOut, "run mason validate")
}

func TestPagesSaysWhenItStoppedPartWay(t *testing.T) {
	w := pagesWorkspace(t)
	two := filepath.Join(w.Root, "initiatives", "two")
	require.NoError(t, os.Chmod(two, 0o555))
	t.Cleanup(func() { _ = os.Chmod(two, 0o755) })

	code, out, errOut := mason("pages")
	assert.Equal(t, 1, code)
	assert.Empty(t, out)
	assert.Contains(t, errOut, "stopped part way")
	assert.Contains(t, errOut, "run `mason pages` again")
	assert.Contains(t, initiativesOnDisk(t, w)[page.Path("one")], "Find things.")
}
