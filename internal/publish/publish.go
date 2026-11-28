// Package publish writes a new file so that no other command ever reads it
// half-written, and so that a failed write leaves nothing behind.
package publish

import (
	"errors"
	"os"
	"path/filepath"
)

// File writes text to a new file at p, failing with an error that wraps
// fs.ErrExist when the file is already there. It writes a temporary file and
// then links it, so no other command reads a half-written file, and a failed
// write leaves no file at p. It needs a file system with hard links: a link
// fails when the name is taken, which is how commands that start together
// agree on one file. Files are 0644.
func File(p, text string) error {
	return publish(p, func(f *os.File) error {
		_, err := f.WriteString(text)
		return err
	})
}

// publish is File with the write step given, so a test can make it fail.
func publish(p string, write func(*os.File) error) error {
	dir := filepath.Dir(p)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".new-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err := errors.Join(write(f), f.Close()); err != nil {
		return err
	}
	// CreateTemp makes the file 0600; records are 0644.
	if err := os.Chmod(f.Name(), 0o644); err != nil {
		return err
	}
	return os.Link(f.Name(), p)
}
