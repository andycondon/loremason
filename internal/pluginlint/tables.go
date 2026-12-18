package pluginlint

import (
	"io/fs"
	"path"
)

// MappedTable is one table a profile's tables list maps to what is shipped, as ReadTables finds it.
type MappedTable struct {
	Entry Table          // the profile's entry, its File cleaned with path.Clean
	File  bool           // whether Entry.File names a file in the repo, in its exact case
	Found *MarkdownTable // the first table in that file whose first header cell's text is Entry.Header; nil when there is none, or no file
}

// ReadTables finds each table the profile's tables list maps, in the
// profile's order: it reads the file the entry names, in its exact case, and
// takes the first table there whose first header cell's text
// (MarkdownTable.HeaderText) is the entry's header. LoadProfile has already
// refused a file outside the repo. A nil profile, or one with no Tables, gives
// nil. It returns an error only when a file can't be read.
func ReadTables(fsys fs.FS, profile *Profile) ([]MappedTable, error) {
	if profile == nil || len(profile.Tables) == 0 {
		return nil, nil
	}
	var out []MappedTable
	for _, e := range profile.Tables {
		e.File = path.Clean(e.File)
		ok, err := fileExact(fsys, ".", e.File)
		if err != nil {
			return nil, err
		}
		m := MappedTable{Entry: e, File: ok}
		if ok {
			raw, err := fs.ReadFile(fsys, e.File)
			if err != nil {
				return nil, err
			}
			tables := readTables(raw)
			for i := range tables {
				if tables[i].HeaderText() == e.Header {
					m.Found = &tables[i]
					break
				}
			}
		}
		out = append(out, m)
	}
	return out, nil
}
