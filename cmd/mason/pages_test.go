package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/andycondon/loremason/internal/page"
	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/packs/foreman/issuecache/cachetest"
	"github.com/andycondon/loremason/packs/foreman/tracker"
	"github.com/andycondon/loremason/packs/foreman/tracker/trackertest"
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
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a folder that refuses writes")
	}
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

// promotedLine starts the promoted task's line on the page of promotedFiles.
const promotedLine = "- Promoted one ([task_p1p1p1](../../graph/task/task_p1p1p1.md)): "

func TestPagesShowsAnIssueClosedSinceThePageWasWritten(t *testing.T) {
	w := newWorkspace(t, promotedFiles(t))
	f := issueFake("Issue title", "Body.")
	useTracker(t, f)

	code, _, errOut := mason("pages")
	assert.Equal(t, 0, code)
	assert.Equal(t, ackLine(f), errOut)
	assert.Contains(t, initiativesOnDisk(t, w)[page.Path("search")], promotedLine+"open, [issue]("+issueURL+")\n")

	i := f.Issues[issueURL]
	i.State, i.Updated = tracker.Closed, issueTime.Add(time.Hour)
	f.Issues[issueURL] = i
	cachetest.Issue(t, w, issueURL, "Issue title", "Body.", cachetest.CheckedAt(time.Now().Add(-time.Hour)))

	mustMason(t, "pages")
	assert.Contains(t, initiativesOnDisk(t, w)[page.Path("search")], promotedLine+"done, [issue]("+issueURL+")\n")
}

func TestPagesWritesThePagesOffline(t *testing.T) {
	for _, c := range []struct {
		name   string
		cached bool
		want   string
	}{
		{"fetched before", true, "open"},
		{"never fetched", false, "state unknown"},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorkspace(t, promotedFiles(t))
			if c.cached {
				cachetest.Issue(t, w, issueURL, "Issue title", "Body.", cachetest.CheckedAt(time.Now().Add(-3*time.Hour)))
			}
			f := trackertest.New()
			f.Errs[issueURL] = &tracker.Error{Kind: tracker.Unreachable}
			useTracker(t, f)

			code, _, errOut := mason("pages")
			assert.Equal(t, 0, code)
			assert.Contains(t, errOut, "GitHub couldn't be reached")
			assert.NotEmpty(t, f.Calls)
			assert.Contains(t, initiativesOnDisk(t, w)[page.Path("search")], promotedLine+c.want+", [issue]("+issueURL+")\n")
		})
	}
}

func TestPagesDryRunAsksNoOne(t *testing.T) {
	// newWorkspace's tracker fails the test on any call.
	w := newWorkspace(t, promotedFiles(t))
	cachetest.Issue(t, w, issueURL, "Issue title", "Body.", cachetest.CheckedAt(time.Now().Add(-time.Hour)))
	before := w.Read("artifact/art_a1a1a1.md")

	code, out, _ := mason("pages", "--dry-run")
	assert.Equal(t, 0, code)
	assert.Contains(t, out, "would write the page")
	assert.Empty(t, initiativesOnDisk(t, w))
	assert.Equal(t, before, w.Read("artifact/art_a1a1a1.md"))
}

func TestPagesDryRunGoesByTheStatesLastFetched(t *testing.T) {
	w := newWorkspace(t, promotedFiles(t))
	useTracker(t, issueFake("Issue title", "Body."))
	mustMason(t, "pages")
	before := initiativesOnDisk(t, w)
	require.Contains(t, before[page.Path("search")], promotedLine+"open, ")

	// Each entry is old enough to fetch again, and this tracker fails the test
	// on any call.
	useTracker(t, trackertest.NewStrict(t))
	old := cachetest.CheckedAt(time.Now().Add(-time.Hour))
	cachetest.Issue(t, w, issueURL, "Issue title", "Body.", old)
	assert.Equal(t, "nothing to do\n", mustMason(t, "pages", "--dry-run"))

	cachetest.Issue(t, w, issueURL, "Issue title", "Body.", old, cachetest.State(tracker.Closed))
	assert.Equal(t, page.Path("search")+": would rewrite the page\n", mustMason(t, "pages", "--dry-run"))
	assert.Equal(t, before, initiativesOnDisk(t, w))
}
