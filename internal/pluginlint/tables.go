package pluginlint

import (
	"io/fs"
	"path"
	"slices"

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
	Line  int
	Ref   Ref    // read from the first code span of the row's first cell with a reference's shape (spanRef); zero when Named is false
	Named bool   // whether the first cell holds such a span
	Text  string // the first cell's text, which tells a row that names nothing
}

// itemRows is each row of t whose first cell isn't empty, in order, and the
// item it names. A row whose first cell holds no code span with a reference's
// shape, such as plain text or a bare name, is kept with Named false, since it
// names nothing a table of skills or agents may list.
func itemRows(t *MarkdownTable) []itemRow {
	var out []itemRow
	for _, row := range t.Rows {
		if len(row.Cells) == 0 || (row.Cells[0].Text == "" && len(row.Cells[0].Codes) == 0) {
			continue
		}
		r := itemRow{Line: row.Line, Text: row.Cells[0].Text}
		for _, c := range row.Cells[0].Codes {
			if ref, ok := spanRef(c); ok {
				r.Ref, r.Named = ref, true
				break
			}
		}
		out = append(out, r)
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

// pluginRow is a row of a table of plugins: the plugin its first cell names,
// and the names its other cells give.
type pluginRow struct {
	Line   int
	Plugin string   // the first code span of its first cell that is a bare name (spanName); empty when Named is false
	Named  bool     // whether the first cell holds such a span
	Text   string   // the first cell's text, which tells a row that names nothing
	Names  []string // each code span of its other cells that is a bare name, in order
}

// pluginRows is each row of t whose first cell isn't empty, in order. A row
// whose first cell holds no code span that is a bare name is kept with Named
// false, since it names no plugin.
func pluginRows(t *MarkdownTable) []pluginRow {
	var out []pluginRow
	for _, row := range t.Rows {
		if len(row.Cells) == 0 || (row.Cells[0].Text == "" && len(row.Cells[0].Codes) == 0) {
			continue
		}
		r := pluginRow{Line: row.Line, Text: row.Cells[0].Text}
		for _, c := range row.Cells[0].Codes {
			if n, ok := spanName(c); ok {
				r.Plugin, r.Named = n, true
				break
			}
		}
		if !r.Named {
			out = append(out, r)
			continue
		}
		for _, cell := range row.Cells[1:] {
			for _, c := range cell.Codes {
				if n, ok := spanName(c); ok {
					r.Names = append(r.Names, n)
				}
			}
		}
		out = append(out, r)
	}
	return out
}

// itemTable reports whether m is a found table of skills or agents.
func itemTable(m MappedTable) bool {
	return m.Found != nil && (m.Entry.Lists == TableOfSkills || m.Entry.Lists == TableOfAgents)
}

// pluginTable reports whether m is a found table of plugins.
func pluginTable(m MappedTable) bool {
	return m.Found != nil && m.Entry.Lists == TableOfPlugins
}

// itemNames is the names of p's skills and agents.
func itemNames(p *Plugin) []string {
	var out []string
	for _, it := range p.Skills {
		out = append(out, it.Name)
	}
	for _, it := range p.Agents {
		out = append(out, it.Name)
	}
	return out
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

// tableOmissions reports, for each table the profile maps and ReadTables
// found, what it leaves out. A table of skills or agents: each shipped skill
// or agent of that kind that no row names, at the line of the table's header
// row. A table of plugins: each shipped plugin with no row, at the header
// row's line, and, at a plugin's row, each skill and agent of that plugin the
// row's other cells don't name by bare name; a name that is both a skill and
// an agent of the plugin, named once, covers both.
func tableOmissions(in Input) []Problem {
	var out []Problem
	for _, m := range in.Tables {
		if pluginTable(m) {
			out = append(out, pluginOmissions(in, m)...)
			continue
		}
		if !itemTable(m) {
			continue
		}
		named := map[Ref]bool{}
		for _, r := range itemRows(m.Found) {
			if r.Named {
				named[r.Ref] = true
			}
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

// pluginOmissions is tableOmissions for the found table of plugins m.
func pluginOmissions(in Input, m MappedTable) []Problem {
	var out []Problem
	var rows []pluginRow
	for _, r := range pluginRows(m.Found) {
		if r.Named {
			rows = append(rows, r)
		}
	}
	for _, p := range in.Repo.Plugins {
		if !slices.ContainsFunc(rows, func(r pluginRow) bool { return r.Plugin == p.Name }) {
			out = append(out, problemAt(m.Entry.File, m.Found.Line, "the table headed %q has no row for the plugin %s", m.Entry.Header, p.Name))
		}
	}
	for _, r := range rows {
		p := in.Repo.Plugin(r.Plugin)
		if p == nil {
			continue
		}
		for _, s := range p.Skills {
			if !slices.Contains(r.Names, s.Name) {
				out = append(out, problemAt(m.Entry.File, r.Line, "the row for %s in the table headed %q doesn't name its skill %s", p.Name, m.Entry.Header, s.Name))
			}
		}
		for _, a := range p.Agents {
			if !slices.Contains(r.Names, a.Name) {
				out = append(out, problemAt(m.Entry.File, r.Line, "the row for %s in the table headed %q doesn't name its agent %s", p.Name, m.Entry.Header, a.Name))
			}
		}
	}
	return out
}

// pluginUnshipped is tableUnshipped for the found table of plugins m.
func pluginUnshipped(in Input, m MappedTable) []Problem {
	var out []Problem
	var shipped []string
	for _, p := range in.Repo.Plugins {
		shipped = append(shipped, p.Name)
	}
	for _, r := range pluginRows(m.Found) {
		if !r.Named {
			out = append(out, problemAt(m.Entry.File, r.Line, "the table headed %q has a row, %s, that names no plugin", m.Entry.Header, r.Text))
			continue
		}
		p := in.Repo.Plugin(r.Plugin)
		if p == nil {
			out = append(out, problemAt(m.Entry.File, r.Line, "the table headed %q has a row for the plugin %s, which the repo doesn't ship%s",
				m.Entry.Header, r.Plugin, suggest.Hint(suggest.Near(r.Plugin, shipped))))
			continue
		}
		for _, n := range r.Names {
			if p.Skill(n) == nil && p.Agent(n) == nil {
				out = append(out, problemAt(m.Entry.File, r.Line, "the row for %s in the table headed %q names %s, which %s ships as neither a skill nor an agent%s",
					p.Name, m.Entry.Header, n, p.Name, suggest.Hint(suggest.Near(n, itemNames(p)))))
			}
		}
	}
	return out
}

// reportedUnknown reports whether unknown-reference or unknown-prefix already
// reports ref, which resolves to nothing, in the file at path: that file is one
// whose references are read (spanDocs), and the ref's plugin is shipped or
// isn't listed under not_plugins.
func reportedUnknown(in Input, path string, ref Ref) bool {
	if in.Repo.Resolve(ref).Resolves() {
		return false
	}
	if !slices.ContainsFunc(spanDocs(in), func(d Doc) bool { return d.Path == path }) {
		return false
	}
	return in.Repo.Plugin(ref.Plugin) != nil || !listedNotPlugin(in, ref.Plugin)
}

// tableUnshipped reports, for each table the profile maps and ReadTables
// found, what it names that isn't shipped, suggesting a near shipped one. A
// table of skills or agents: each row naming no shipped item of that kind, or
// no <plugin>:<name> at all, at the row's line, unless the table's file is
// one whose references are read and the reference is already reported as unknown there. A table of
// plugins: each row naming no shipped plugin, and, in a plugin's row, each bare name that is neither a skill nor an agent of
// that plugin.
func tableUnshipped(in Input) []Problem {
	var out []Problem
	for _, m := range in.Tables {
		if pluginTable(m) {
			out = append(out, pluginUnshipped(in, m)...)
			continue
		}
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
			if !r.Named {
				out = append(out, problemAt(m.Entry.File, r.Line, "the table headed %q has a row, %s, that names no <plugin>:<name>", m.Entry.Header, r.Text))
				continue
			}
			res := in.Repo.Resolve(r.Ref)
			if reportedUnknown(in, m.Entry.File, r.Ref) {
				continue
			}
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
