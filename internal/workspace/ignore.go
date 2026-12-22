package workspace

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// ignored are what git ignores in a .loremason folder: the index and its
// temporary and journal files, the write lock, the issue provider's cache,
// and the build runs' stats and folders.
const ignored = "index.db*\nlock\ncache/\nbuild-stats.jsonl\nruns/\n"

// Ignore makes <root>/.loremason/.gitignore cover what mason keeps there and
// git should not, but not config.yaml. It writes the file when it is missing,
// and otherwise appends any of those lines it lacks, keeping the lines already
// there.
func Ignore(root string) error {
	p := filepath.Join(root, marker, ".gitignore")
	data, err := os.ReadFile(p)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	have := map[string]bool{}
	for _, l := range strings.Split(string(data), "\n") {
		have[strings.TrimSpace(l)] = true
	}
	var add string
	for _, l := range strings.Fields(ignored) {
		if !have[l] {
			add += l + "\n"
		}
	}
	if add == "" {
		return nil
	}
	if len(data) > 0 && data[len(data)-1] != '\n' {
		add = "\n" + add
	}
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	_, err = f.WriteString(add)
	return errors.Join(err, f.Close())
}
