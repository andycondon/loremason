package workspace

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

// lockName is the file Lock holds, inside the .loremason folder.
const lockName = "lock"

// Lock takes the workspace's write lock, an advisory lock the operating
// system holds on .loremason/lock, and waits until no other process holds
// it. Commands that write hold it from before they read the graph to after
// their last write, so they run one at a time; commands that only read don't
// take it. The returned function releases the lock, and may be called more
// than once. The lock is also released if the process ends.
//
// When the lock file can't be created because the folder can't be written
// (permissions or a read-only file system), this process can't write the
// workspace either, so Lock succeeds and the returned function does nothing.
func (w *Workspace) Lock() (unlock func(), err error) {
	path := filepath.Join(w.Root, marker, lockName)
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
	if errors.Is(err, fs.ErrPermission) || errors.Is(err, syscall.EROFS) {
		return func() {}, nil // no process can write here, so there is nothing to exclude
	}
	if err != nil {
		return nil, fmt.Errorf("the workspace can't be written, since its lock %s can't be opened: %w", path, err)
	}
	if err := lockFile(f); err != nil {
		f.Close()
		return nil, fmt.Errorf("locking %s: %w", path, err)
	}
	released := false
	return func() {
		if released {
			return
		}
		released = true
		unlockFile(f)
		f.Close()
	}, nil
}
