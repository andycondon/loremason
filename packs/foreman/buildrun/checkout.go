package buildrun

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// checkout is a throwaway checkout of the run's repository, beside the run's
// worktree and outside it, where checks run.
type checkout struct {
	dir Path
	// product is the product's folder inside the checkout.
	product Path
	// remove removes the checkout. A checkout that can't be removed is left
	// behind: it holds nothing the run needs.
	remove func()
}

// newCheckout checks commit out in a folder of its own.
func (r *Run) newCheckout(git Git, commit Commit) (checkout, error) {
	prefix, err := git.Prefix(r.ProductFolder)
	if err != nil {
		return checkout{}, err
	}
	folder, err := os.MkdirTemp(filepath.Dir(string(r.Worktree)), r.checkoutPrefix()+"*")
	if err != nil {
		return checkout{}, err
	}
	dir := Path(folder)
	if err := git.AddCheckout(r.ProductFolder, dir, commit); err != nil {
		os.RemoveAll(folder)
		return checkout{}, err
	}
	return checkout{
		dir:     dir,
		product: Path(filepath.Join(folder, filepath.FromSlash(string(prefix)))),
		remove:  func() { _ = git.RemoveCheckout(r.ProductFolder, dir) },
	}, nil
}

// checkoutPrefix starts the folder name of each of the run's check checkouts.
func (r *Run) checkoutPrefix() string { return r.Branch + "-check-" }

// removeCheckouts removes the run's check checkouts that are still there,
// left by a check that was killed.
func (r *Run) removeCheckouts(git Git) error {
	beside := filepath.Dir(string(r.Worktree))
	entries, err := os.ReadDir(beside)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), r.checkoutPrefix()) {
			continue
		}
		dir := filepath.Join(beside, e.Name())
		// Git may not know the folder, as when the check was killed while
		// making it: what matters is that it goes.
		err := git.RemoveCheckout(r.ProductFolder, Path(dir))
		if _, gone := os.Stat(dir); !errors.Is(gone, fs.ErrNotExist) {
			return fmt.Errorf("the checkout %s, left by an earlier check, can't be removed: %w", dir, errors.Join(err, gone))
		}
	}
	return nil
}
