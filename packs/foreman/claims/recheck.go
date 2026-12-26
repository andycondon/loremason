package claims

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
)

// rechecksFile holds the rechecks of all the pages of a repo, one line of JSON
// each. It is at the repo's top level, to be committed with the pages.
const rechecksFile = ".loremason-rechecks.jsonl"

// Recheck is one recheck of a page's doubtful claims.
type Recheck struct {
	Date    string `json:"date"`    // the day, as 2006-01-02
	Page    string `json:"page"`    // the page, relative to the repo's top level, with slashes
	Listed  int    `json:"listed"`  // the claims that were listed as doubtful
	Changed int    `json:"changed"` // the listed claims that needed a change
	Tokens  int    `json:"tokens"`  // the tokens the recheck used
}

// AddRecheck adds r as a line at the end of the record of rechecks in the repo
// whose top level is top, making the file when there is none, and returns the
// file's name. It leaves the lines already there as they are. It writes
// nothing when r.Page isn't a page of the repo or a number can't be right, and
// nothing through a symlink that leads out of the repo.
func AddRecheck(top string, r Recheck) (file string, err error) {
	root, err := os.OpenRoot(top)
	if err != nil {
		return "", err
	}
	defer root.Close()
	if err := r.check(root.FS()); err != nil {
		return "", err
	}
	line, err := json.Marshal(r)
	if err != nil {
		return "", err
	}
	if err := appendLine(root, rechecksFile, line); err != nil {
		return "", err
	}
	return rechecksFile, nil
}

// check refuses a recheck whose page isn't in repo or whose numbers can't be
// right.
func (r Recheck) check(repo fs.FS) error {
	if _, err := (prover{repo: repo, files: map[string]file{}}).read(r.Page); err != nil {
		return fmt.Errorf("page %s: %w", r.Page, err)
	}
	switch {
	case path.Ext(r.Page) != ".md":
		return fmt.Errorf("page %s: isn't a .md file", r.Page)
	case r.Listed < 1:
		return errors.New("a recheck has at least 1 listed claim")
	case r.Changed < 0 || r.Changed > r.Listed:
		return fmt.Errorf("the claims that needed a change are from 0 to the %d listed, not %d", r.Listed, r.Changed)
	case r.Tokens < 1:
		return errors.New("a recheck uses at least 1 token")
	}
	return nil
}

// appendLine adds line at the end of the file named name in root, on a line of
// its own, even when the last line there has no line break.
func appendLine(root *os.Root, name string, line []byte) (err error) {
	f, err := root.OpenFile(name, os.O_RDWR|os.O_APPEND|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := f.Close(); err == nil {
			err = cerr
		}
	}()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	text := append(line, '\n')
	if size := info.Size(); size > 0 {
		last := make([]byte, 1)
		if _, err := f.ReadAt(last, size-1); err != nil {
			return err
		}
		if last[0] != '\n' {
			text = append([]byte{'\n'}, text...)
		}
	}
	_, err = f.Write(text)
	return err
}
