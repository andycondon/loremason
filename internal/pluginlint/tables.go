package pluginlint

import (
	"io/fs"
	"path"

	"github.com/andycondon/loremason/internal/suggest"
)

const (
	// CodeTableNotFound is the check that reports a table the profile maps that isn't there.
	CodeTableNotFound Code = "table-not-found"
	// CodeTableOmits is the check that reports a shipped item a mapped table leaves out.
	CodeTableOmits Code = "table-omits"
	// CodeTableUnshipped is the check that reports an item a mapped table names that isn't shipped.
	CodeTableUnshipped Code = "table-unshipped"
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

// itemRow is a row of a table of skills or agents and the item it names.
type itemRow struct {
	Line int
	Ref  Ref // read from the first code span of the row's first cell with a reference's shape (spanRef)
}

// itemRows is each row of t whose first cell holds a code span with a
// reference's shape, and the item it names, in order; a row with none names
// nothing and is left out.
func itemRows(t *MarkdownTable) []itemRow {
	var out []itemRow
	for _, row := range t.Rows {
		if len(row.Cells) == 0 {
			continue
		}
		for _, c := range row.Cells[0].Codes {
			if ref, ok := spanRef(c); ok {
				out = append(out, itemRow{Line: row.Line, Ref: ref})
				break
			}
		}
	}
	return out
}

// kindItems is p's skills for a table of skills, and its agents for a table of agents.
func kindItems(p *Plugin, k TableKind) []Item {
	if k == TableOfAgents {
		return p.Agents
	}
	return p.Skills
}

// kindWord is "skill" for a table of skills and "agent" for a table of agents.
func kindWord(k TableKind) string {
	if k == TableOfAgents {
		return "agent"
	}
	return "skill"
}

// itemTable reports whether m is a found table of skills or agents.
func itemTable(m MappedTable) bool {
	return m.Found != nil && (m.Entry.Lists == TableOfSkills || m.Entry.Lists == TableOfAgents)
}

// tablesNotFound reports each table the profile maps that ReadTables didn't
// find, at its entry's line of the profile: its file isn't in the repo, or
// holds no table whose first header cell's text is the entry's header.
func tablesNotFound(in Input) []Problem {
	var out []Problem
	for _, m := range in.Tables {
		if m.Found != nil {
			continue
		}
		if !m.File {
			out = append(out, problemAt(ProfilePath, m.Entry.Line, "the tables entry names %s, which is no file in the repo, so its table isn't checked", m.Entry.File))
			continue
		}
		out = append(out, problemAt(ProfilePath, m.Entry.Line, "%s has no table whose first header cell is %q, so it isn't checked", m.Entry.File, m.Entry.Header))
	}
	return out
}

// tableOmissions reports, for each table of skills or agents the profile
// maps and ReadTables found, each shipped skill or agent of that kind that no
// row names, at the line of the table's header row.
func tableOmissions(in Input) []Problem {
	var out []Problem
	for _, m := range in.Tables {
		if !itemTable(m) {
			continue
		}
		named := map[Ref]bool{}
		for _, r := range itemRows(m.Found) {
			named[r.Ref] = true
		}
		for _, p := range in.Repo.Plugins {
			for _, it := range kindItems(p, m.Entry.Lists) {
				ref := Ref{Plugin: p.Name, Name: it.Name}
				if !named[ref] {
					out = append(out, problemAt(m.Entry.File, m.Found.Line, "the table headed %q has no row for the %s %s", m.Entry.Header, kindWord(m.Entry.Lists), ref))
				}
			}
		}
	}
	return out
}

// tableUnshipped reports, for each table of skills or agents the profile maps
// and ReadTables found, each row naming no shipped item of that kind, at the
// row's line, suggesting a near shipped one.
func tableUnshipped(in Input) []Problem {
	var out []Problem
	for _, m := range in.Tables {
		if !itemTable(m) {
			continue
		}
		var all []string
		for _, p := range in.Repo.Plugins {
			for _, it := range kindItems(p, m.Entry.Lists) {
				all = append(all, Ref{Plugin: p.Name, Name: it.Name}.String())
			}
		}
		for _, r := range itemRows(m.Found) {
			res := in.Repo.Resolve(r.Ref)
			named := res.Skill
			if m.Entry.Lists == TableOfAgents {
				named = res.Agent
			}
			if named == nil {
				out = append(out, problemAt(m.Entry.File, r.Line, "the table headed %q has a row for %s, which is no %s a shipped plugin ships%s",
					m.Entry.Header, r.Ref, kindWord(m.Entry.Lists), suggest.Hint(suggest.Near(r.Ref.String(), all))))
			}
		}
	}
	return out
}
