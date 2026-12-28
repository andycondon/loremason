package check

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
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
		c.ds.Errorf(h.PathAt, "`%s` must be a path inside %s, relative to its root (such as %s); %s", h.PathField, h.Within(), h.Example(), problem)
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

// Checkout is a product's checkout as the disk pass sees it.
type Checkout struct {
	Folder, Given string
	FS            fs.FS // nil when Err is set
	Err           error // os.OpenRoot's error: missing, not a folder, no permission
}

// Disk is the files the held-file pass reads: the workspace root and each
// configured product's checkout, as cmd/mason opened them through os.Root.
type Disk struct {
	Workspace fs.FS
	Products  map[string]Checkout
}

// productsSetting names the config setting that says where products are, for
// messages.
const productsSetting = "`products` in .loremason/config.yaml"

// rehashHint is the command that records a held file's current checksum, for
// messages.
func rehashHint(h graph.HeldFile) string {
	return fmt.Sprintf("run mason rehash %s -m \"<why>\"", h.Node.ID)
}

// UnknownProductError is a held file naming a product the workspace doesn't
// configure.
type UnknownProductError struct{ Held graph.HeldFile }

func (e *UnknownProductError) Error() string {
	return fmt.Sprintf("`%s` isn't a product this workspace knows; add it under %s, or correct `%s`", e.Held.Product, productsSetting, e.Held.PathField)
}

// CheckoutError is a held file in a product checkout that can't be opened.
type CheckoutError struct {
	Held     graph.HeldFile
	Checkout Checkout
}

func (e *CheckoutError) Error() string {
	c := e.Checkout
	return fmt.Sprintf("couldn't check %s: %s at %s (%s says %s) can't be opened (%s); it is not known to be unchanged", e.Held.Path, e.Held.Within(), c.Folder, productsSetting, c.Given, reasonOf(c.Err))
}

// FileError is a held file that is missing, or can't be read as a regular
// file inside its root.
type FileError struct {
	Held graph.HeldFile
	Err  error
}

func (e *FileError) Error() string {
	h := e.Held
	if errors.Is(e.Err, fs.ErrNotExist) {
		return fmt.Sprintf("no file at %s; restore it, or correct `%s`", h.Path, h.PathField)
	}
	return fmt.Sprintf("can't read %s as a file inside %s (%s); a held file must be a regular file, and a link to it must be relative and stay inside %s", h.Path, h.Within(), reasonOf(e.Err), h.Within())
}

func (e *FileError) Unwrap() error { return e.Err }

// Sum returns the SHA-256 of h's file. Its errors are *UnknownProductError,
// *CheckoutError and *FileError (no file at the path, or not readable as a
// regular file inside h.Within()). Each Error() is the words validate prints,
// and errors.Is(err, fs.ErrNotExist) holds for a missing file, so
// HeldFilesOnDisk and rehash report the same text.
func (d Disk) Sum(h graph.HeldFile) (string, error) {
	fsys := d.Workspace
	if h.Product != "" {
		c, ok := d.Products[h.Product]
		if !ok {
			return "", &UnknownProductError{Held: h}
		}
		if c.Err != nil {
			return "", &CheckoutError{Held: h, Checkout: c}
		}
		fsys = c.FS
	}
	sum, err := FileSum(fsys, h.Rel)
	if err != nil {
		return "", &FileError{Held: h, Err: err}
	}
	return sum, nil
}

// HeldFilesOnDisk checks each held file (Graph.HeldFiles) against the files
// on d: the workspace root and each product's checkout (cmd/mason opens them
// through os.Root, which refuses links that lead out). It reads every held
// file in full, so it is separate from Graph: validate runs it, and the
// commands that check before they write don't. A held file whose path has a
// form problem is skipped; Graph reports it. A file it can't read, or whose
// product or checkout it can't find, gets one warning from Disk.Sum.
func HeldFilesOnDisk(d Disk, g *graph.Graph) diag.List {
	return heldFilesOnDisk(d, g.HeldFiles())
}

// HeldFilesOf is HeldFilesOnDisk for the held files of the given nodes only:
// it reads no other file. A node whose type holds no file adds nothing.
func HeldFilesOf(d Disk, nodes ...*graph.Node) diag.List {
	var held []graph.HeldFile
	for _, n := range nodes {
		if h, ok := n.HeldFile(); ok {
			held = append(held, h)
		}
	}
	return heldFilesOnDisk(d, held)
}

// heldFilesOnDisk is the pass behind HeldFilesOnDisk and HeldFilesOf.
func heldFilesOnDisk(d Disk, held []graph.HeldFile) diag.List {
	var ds diag.List
	for _, h := range held {
		if h.PathProblem() != "" {
			continue
		}
		now, err := d.Sum(h)
		switch {
		case err != nil:
			ds.Warnf(h.PathAt, "%s", err)
		case !h.SumSet:
			ds.Warnf(h.SumAt, "no checksum recorded for %s; check the file, then %s", h.Path, rehashHint(h))
		case !h.SumWellFormed():
			// The schema reports it.
		case now != h.SHA256:
			// A fixed record never changes, so re-reading it is pointless.
			var ids []string
			for _, n := range h.Node.LinkedFrom() {
				if !n.File.Type.Fixed {
					ids = append(ids, n.ID)
				}
			}
			reread := "the records that cite it"
			if len(ids) > 0 {
				reread = strings.Join(ids, ", ")
			}
			ds.Warnf(h.SumAt, "%s has changed since its checksum was recorded (recorded %s…, now %s…); re-read %s, then %s", h.Path, h.SHA256[:12], now[:12], reread, rehashHint(h))
		}
	}
	return ds
}

var errNotRegular = errors.New("not a regular file")

// SameFiles returns those of names in fsys whose checksum is sum, in the order
// given, and one error, naming the file, for each it can't read. It goes on past
// those.
func SameFiles(fsys fs.FS, names []string, sum string) (same []string, unread []error) {
	for _, name := range names {
		got, err := FileSum(fsys, name)
		switch {
		case err != nil:
			unread = append(unread, fmt.Errorf("%s: %s", name, reasonOf(err)))
		case got == sum:
			same = append(same, name)
		}
	}
	return same, unread
}

// FileSum returns the hex SHA-256 of the regular file at name. It stats first
// and opens only a regular file, so a FIFO or a device can't block.
func FileSum(fsys fs.FS, name string) (string, error) {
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
