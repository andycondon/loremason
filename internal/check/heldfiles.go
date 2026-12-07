package check

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"strings"

	"github.com/andycondon/loremason/internal/diag"
	"github.com/andycondon/loremason/internal/graph"
)

// heldFilePath checks that the file a record holds is written as a clean
// path from the root of the workspace or of a product's checkout. Misplaced and unreadable files aren't checked.
func (c *checker) heldFilePath(f *graph.File) {
	if f.Node == nil {
		return
	}
	h, ok := f.Node.HeldFile()
	if !ok {
		return
	}
	if problem := h.PathProblem(); problem != "" {
		c.ds.Errorf(h.PathAt, "`%s` must be a path inside %s, relative to its root (such as datasheets/x.pdf); %s", h.PathField, h.Within(), problem)
	}
}

// sameHeldFile warns about a record whose file has the same checksum as an
// earlier record's.
func (c *checker) sameHeldFile() {
	type key struct{ product, sum string }
	first := map[key]graph.HeldFile{}
	for _, h := range c.g.HeldFiles() {
		if !h.SumWellFormed() {
			continue
		}
		k := key{h.Product, h.SHA256}
		if earlier, seen := first[k]; seen {
			c.ds.Warnf(h.SumAt, "same file as %s (%s %s…); if it's the same document, use that record instead", earlier.Node.ID, h.SumField, h.SHA256[:12])
		} else {
			first[k] = h
		}
	}
}

// HeldFilesOnDisk checks each held file (Graph.HeldFiles) against the files in
// fsys, the workspace root (cmd/mason passes os.Root's FS, which refuses
// links that lead out). It reads every held file in full, so it is
// separate from Graph: validate runs it, and the commands that check before
// they write don't. A held file whose path has a form problem is skipped;
// Graph reports it.
func HeldFilesOnDisk(fsys fs.FS, g *graph.Graph) diag.List {
	var ds diag.List
	for _, h := range g.HeldFiles() {
		if h.PathProblem() != "" {
			continue
		}
		now, err := sumOf(fsys, h.Path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			ds.Warnf(h.PathAt, "no file at %s; restore it, or correct `%s`", h.Path, h.PathField)
		case err != nil:
			ds.Warnf(h.PathAt, "can't read %s as a file inside the workspace (%s); a held file must be a regular file, and a link to it must be relative and stay inside the workspace", h.Path, reasonOf(err))
		case !h.SumSet:
			ds.Warnf(h.SumAt, "no checksum recorded for %s; add `%s: <the file's SHA-256>` (sha256sum, or shasum -a 256 on macOS)", h.Path, h.SumField)
		case !h.SumWellFormed():
			// The schema reports it.
		case now != h.SHA256:
			var ids []string
			for _, n := range h.Node.LinkedFrom() {
				ids = append(ids, n.ID)
			}
			reread := "what cites it"
			if len(ids) > 0 {
				reread = strings.Join(ids, ", ")
			}
			ds.Warnf(h.SumAt, "%s has changed since its checksum was recorded (recorded %s…, now %s…); re-read %s, then update `%s`", h.Path, h.SHA256[:12], now[:12], reread, h.SumField)
		}
	}
	return ds
}

var errNotRegular = errors.New("not a regular file")

// sumOf returns the hex SHA-256 of the regular file at name. It stats first
// and opens only a regular file, so a FIFO or a device can't block.
func sumOf(fsys fs.FS, name string) (string, error) {
	info, err := fs.Stat(fsys, name)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errNotRegular
	}
	f, err := fsys.Open(name)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// reasonOf is the words for why a file couldn't be read.
func reasonOf(err error) string {
	if errors.Is(err, errNotRegular) {
		return errNotRegular.Error()
	}
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	return err.Error()
}
