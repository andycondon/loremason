package buildrun

import (
	"os"
	"path/filepath"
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
	folder, err := os.MkdirTemp(filepath.Dir(string(r.Worktree)), r.Branch+"-check-*")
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
