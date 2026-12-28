package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/internal/testws"
)

func TestHeld(t *testing.T) {
	t.Run("The sheet is held and a part uses it", func(t *testing.T) {
		records := sheetRecords()
		records["part/part_a1b2c3.md"] = strings.Replace(heldPart, "%s", "art_a1a1a1", 1)
		records["evidence/ev_b2b2b2.md"] = "---\nid: ev_b2b2b2\ntitle: Reading\nfrom: []\nabout: art_a1a1a1\nobserved_at: 2026-11-22\ncreated: 2026-11-22\n---\n"
		w := newWorkspace(t, records)
		putFile(t, w.Root, "datasheets/a.pdf", heldSheet)
		asked := useFiles(t, nil, "datasheets/a.pdf")
		given := putFile(t, t.TempDir(), "download.pdf", heldSheet)
		before := snapshot(t, w)

		code, out, errOut := mason("held", given)

		assert.Equal(t, 0, code)
		assert.Equal(t, "held: art_a1a1a1  Sheet art_a1a1a1\n  file: datasheets/a.pdf\n  part: part_a1b2c3  AC100\n", out)
		assert.Empty(t, errOut)
		assert.Empty(t, *asked, "a held file needs no look for copies")
		sameFiles(t, w, before)
	})

	t.Run("The sheet is held and no part uses it", func(t *testing.T) {
		newWorkspace(t, sheetRecords())
		useFiles(t, nil)

		code, out, _ := mason("held", putFile(t, t.TempDir(), "a.pdf", heldSheet))

		assert.Equal(t, 0, code)
		assert.Equal(t, "held: art_a1a1a1  Sheet art_a1a1a1\n  file: datasheets/a.pdf\n  no part record links to it\n", out)
	})

	t.Run("The sheet isn't held", func(t *testing.T) {
		w := newWorkspace(t, sheetRecords())
		putFile(t, w.Root, "datasheets/a.pdf", heldSheet)
		asked := useFiles(t, nil, "datasheets/a.pdf")
		before := snapshot(t, w)

		code, out, errOut := mason("held", putFile(t, t.TempDir(), "new.pdf", "another sheet"))

		assert.Equal(t, 0, code)
		assert.Equal(t, "not held\n", out)
		assert.Empty(t, errOut)
		assert.Equal(t, []string{":(icase)*.pdf"}, *asked)
		sameFiles(t, w, before)
	})

	t.Run("A copy lies in the workspace with no record", func(t *testing.T) {
		w := newWorkspace(t, sheetRecords())
		putFile(t, w.Root, "inbox/new.PDF", "another sheet")
		useFiles(t, nil, "inbox/new.PDF")
		before := snapshot(t, w)

		code, out, errOut := mason("held", putFile(t, t.TempDir(), "new.pdf", "another sheet"))

		assert.Equal(t, 0, code)
		assert.Equal(t, "no record holds it\n  copy: inbox/new.PDF\n", out)
		assert.Empty(t, errOut)
		sameFiles(t, w, before)
	})

	t.Run("The PDF can't be read", func(t *testing.T) {
		newWorkspace(t, sheetRecords())
		useFiles(t, nil)
		t.Chdir(t.TempDir())
		require.NoError(t, os.Mkdir("folder.pdf", 0o755))

		for _, given := range []string{"missing.pdf", "folder.pdf", "no/such/folder.pdf", "folder.pdf/"} {
			code, out, errOut := mason("held", given)

			assert.Equal(t, 1, code, given)
			assert.Empty(t, out, given)
			assert.Contains(t, errOut, "can't read "+given+": ", given)
			assert.NotContains(t, errOut, "not held", given)
		}
	})
}

func TestHeldCopyThatAnArtifactNames(t *testing.T) {
	records := sheetRecords()
	records["artifact/art_c3c3c3.md"] = strings.Replace(fileArtifact("art_c3c3c3", "datasheets/a.pdf", ""), "sha256: \"\"\n", "", 1)
	records["artifact/art_d4d4d4.md"] = fileArtifact("art_d4d4d4", "datasheets/a.pdf", "")
	records["artifact/art_e5e5e5.md"] = fileArtifact("art_e5e5e5", "datasheets/a.pdf", strings.ToUpper(testws.SumHex([]byte("sheet v2"))))
	w := newWorkspace(t, records)
	putFile(t, w.Root, "datasheets/a.pdf", "sheet v2")
	useFiles(t, nil, "datasheets/a.pdf")
	before := snapshot(t, w)

	code, out, _ := mason("held", putFile(t, t.TempDir(), "a.pdf", "sheet v2"))

	assert.Equal(t, 0, code)
	assert.Equal(t, "no record holds it\n  copy: datasheets/a.pdf  (art_a1a1a1 names this file but records a different checksum; art_c3c3c3 names this file but records no checksum; art_d4d4d4 names this file but records no checksum; art_e5e5e5 names this file but records a malformed checksum)\n", out)
	sameFiles(t, w, before)
}

func TestHeldCopyThatIsASymlink(t *testing.T) {
	w := newWorkspace(t, sheetRecords())
	outside := putFile(t, t.TempDir(), "kept.pdf", "another sheet")
	require.NoError(t, os.Symlink(outside, filepath.Join(w.Root, "link.pdf")))
	useFiles(t, nil, "link.pdf")

	code, out, errOut := mason("held", putFile(t, t.TempDir(), "new.pdf", "another sheet"))

	assert.Equal(t, 0, code)
	assert.Equal(t, "no record holds it\n  copy: link.pdf\n", out)
	assert.Empty(t, errOut)
}

func TestHeldWhenNotEveryPDFWasSeen(t *testing.T) {
	cases := []struct {
		name  string
		said  string
		err   error
		files []string
		links map[string]string // a symlink's path to its target
		out   string
		warn  string
	}{
		{name: "git fails", err: errors.New("git ls-files: no repository"), out: "no record holds it\n",
			warn: "couldn't look for copies in the workspace: git ls-files: no repository"},
		{name: "git warns", said: "warning: unable to access '.gitignore'", out: "no record holds it\n",
			warn: "git said: warning: unable to access '.gitignore'"},
		{name: "a symlink with no target", files: []string{"dangling.pdf"}, links: map[string]string{"dangling.pdf": "nowhere.pdf"},
			out: "no record holds it\n", warn: "couldn't look for a copy at dangling.pdf: "},
		{name: "one PDF can't be read", files: []string{"gone.pdf"}, out: "no record holds it\n",
			warn: "couldn't look for a copy at gone.pdf: "},
		{name: "a copy beside one that can't be read", files: []string{"gone.pdf", "new.pdf"}, out: "no record holds it\n  copy: new.pdf\n",
			warn: "couldn't look for a copy at gone.pdf: "},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorkspace(t, sheetRecords())
			putFile(t, w.Root, "new.pdf", "another sheet")
			for name, target := range c.links {
				require.NoError(t, os.Symlink(target, filepath.Join(w.Root, name)))
			}
			useListing(t, c.said, c.err, c.files...)

			code, out, errOut := mason("held", putFile(t, t.TempDir(), "new.pdf", "another sheet"))

			assert.Equal(t, 0, code)
			assert.Equal(t, c.out, out)
			assert.Contains(t, errOut, c.warn)
		})
	}
}

func TestHeldWarnsOfErrorsInTheRecords(t *testing.T) {
	records := sheetRecords()
	records["part/part_a1b2c3.md"] = strings.Replace(heldPart, "%s", "art_zzzzzz", 1)
	newWorkspace(t, records)
	useFiles(t, nil)

	code, out, errOut := mason("held", putFile(t, t.TempDir(), "a.pdf", heldSheet))

	assert.Equal(t, 0, code)
	assert.Contains(t, out, "held: art_a1a1a1")
	assert.Contains(t, errOut, "run mason validate")
}
