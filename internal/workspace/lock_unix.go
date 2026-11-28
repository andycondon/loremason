//go:build unix

package workspace

import (
	"os"

	"golang.org/x/sys/unix"
)

// lockFile waits for an exclusive lock on f, retrying when a signal
// interrupts the wait.
func lockFile(f *os.File) error {
	for {
		err := unix.Flock(int(f.Fd()), unix.LOCK_EX)
		if err != unix.EINTR {
			return err
		}
	}
}

func unlockFile(f *os.File) { unix.Flock(int(f.Fd()), unix.LOCK_UN) }
