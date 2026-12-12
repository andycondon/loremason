package index

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode"

	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/suggest"
)

// Summary is a record in one line: enough to name it in a list.
type Summary struct {
	ID, Type, Title, Status string
	Path                    string // the record's file, relative to the workspace, with forward slashes; a sub-record has its parent's
}

// Pin is the revision of a record that a link was written against.
type Pin struct {
	Rev int
	FP  string // the fingerprint, or "" when the link pinned none
}

// Link is one end of a link, seen from the record that was asked about.
type Link struct {
	Field string  // the field the link is written in
	Local string  // in Detail.In, the entry of the source record that holds the link ("s1"), with Other the source record; otherwise ""
	Other Summary // the record at the other end
	Pin   *Pin    // nil when the link isn't pinned
	// Concerns says why the link needs a re-check (graph.Edge.Concerns), 0
	// when it holds.
	Concerns graph.Concern
}

// Detail is everything stored about one record.
type Detail struct {
	Summary
	Header     string             // the record's header as JSON; "" for a sub-record, or when its file couldn't be read
	Body       string             // "" for a sub-record, or when its file couldn't be read
	Shown      []graph.ShownField // the record's shown fields, in the type's order
	StatusSet  *graph.StatusSet   // what mason last set the status to, while the status still matches; nil otherwise
	StatusFrom string             // the ID of the record whose status the record reads as (a requirement's PRD); "" when it is its own
	Out        []Link             // links the record makes, by field then target
	In         []Link             // links to the record, by field then source record; one made by an entry has Local set
	Entries    []EntryList        // the record's entries by list name, each list in file order
}

// Entry is a sub-record as show lists it.
type Entry struct {
	Summary                    // ID is the full ID (bom_x/c1); Status its own; Title is its own, "" when it has none
	Local   string             // c1
	Shown   []graph.ShownField // its shown fields
	Links   []Link             // the links the entry holds
}

// EntryList is one list field of a record and its entries, in file order.
type EntryList struct {
	List    string // candidates
	Entries []Entry
}

// Dependent is a record that relies on another, directly or through others.
type Dependent struct {
	Summary
	Depth int     // 1 for a record that links to it, 2 for one that links to that, and so on
	Field string  // the field of the link that reached it
	On    Summary // the record that link points at; the one asked about when Depth is 1
}

// Reopening is a commitment resting on a belief that has fallen.
type Reopening struct {
	Commitment Summary
	Belief     Summary
	Field      string // the field of the commitment that links to the belief
	Status     string // the belief's status
}

// ErrNotFound is what a NotFoundError unwraps to.
var ErrNotFound = errors.New("no such record")

// NotFoundError says no record has the ID, and which names are close.
type NotFoundError struct {
	ID    string
	Close []string // up to three IDs or aliases near ID, nearest first
}

func (e *NotFoundError) Error() string {
	near := ""
	if len(e.Close) > 0 {
		near = suggest.Hint(strings.Join(e.Close, "`, `"))
	}
	return fmt.Sprintf("no record is called `%s`%s", e.ID, near)
}

// Unwrap returns ErrNotFound.
func (e *NotFoundError) Unwrap() error { return ErrNotFound }

// titleExpr is the SQL for a node's title as listed: its own, or its ID when
// it has none. nodes.title holds only the own title. %[1]s is the table alias.
const titleExpr = `COALESCE(NULLIF(%[1]s.title, ''), %[1]s.id)`

// titleCol returns titleExpr for the table aliased as a.
func titleCol(a string) string { return fmt.Sprintf(titleExpr, a) }

var summaryCols = `n.id, n.type, ` + titleCol("n") + `, n.status, n.path`

func scanSummary(r interface{ Scan(...any) error }, extra ...any) (Summary, error) {
	var s Summary
	err := r.Scan(append([]any{&s.ID, &s.Type, &s.Title, &s.Status, &s.Path}, extra...)...)
	return s, err
}

// resolve returns the ID that name stands for: an ID, an alias, or an alias
// with a local name after a slash, as elsewhere in the graph.
func (x *Index) resolve(name string) (string, error) {
	for _, q := range []string{
		`SELECT id FROM nodes WHERE id = ?`,
		`SELECT id FROM aliases WHERE alias = ?`,
	} {
		var id string
		err := x.db.QueryRow(q, name).Scan(&id)
		if err == nil {
			return id, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return "", err
		}
	}
	if i := strings.LastIndex(name, "/"); i >= 0 {
		head, local := name[:i], name[i+1:]
		var id string
		err := x.db.QueryRow(`SELECT id FROM nodes WHERE id = (SELECT id FROM aliases WHERE alias = ?) || '/' || ?`, head, local).Scan(&id)
		if err == nil {
			return id, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return "", err
		}
	}
	return "", x.notFound(name)
}

func (x *Index) notFound(name string) error {
	return x.notFoundIn(name, `SELECT id FROM nodes UNION SELECT alias FROM aliases ORDER BY 1`)
}

// notFoundIn is the error for a name that matches none of the names the
// query selects, with the nearest of them.
func (x *Index) notFoundIn(name, query string) error {
	rows, err := x.db.Query(query)
	if err != nil {
		return err
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return err
		}
		names = append(names, s)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	e := &NotFoundError{ID: name}
	for len(e.Close) < 3 {
		c := suggest.Near(name, names)
		if c == "" {
			break
		}
		e.Close = append(e.Close, c)
		for i, n := range names {
			if n == c {
				names = append(names[:i], names[i+1:]...)
				break
			}
		}
	}
	return e
}

// Words returns the words Find searches for in text: runs of letters and
// digits. It is empty when the text has none, as when it is only punctuation.
func Words(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// Find returns the records whose title or body has all of the words, by ID.
// The words are plain text: punctuation separates them, so "utf-8 files"
// finds a body that says "non-UTF-8 files".
func (x *Index) Find(words string) ([]Summary, error) {
	var terms []string
	for _, w := range Words(words) {
		terms = append(terms, `"`+w+`"`)
	}
	if len(terms) == 0 {
		return nil, nil
	}
	rows, err := x.db.Query(`SELECT `+summaryCols+` FROM nodes n
		WHERE n.id IN (SELECT id FROM nodes_fts WHERE nodes_fts MATCH ?) ORDER BY n.id`, strings.Join(terms, " "))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Summary
	for rows.Next() {
		s, err := scanSummary(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// Show returns everything stored about the record called id, which may be an
// alias. An unknown name gives a *NotFoundError.
func (x *Index) Show(id string) (*Detail, error) {
	id, err := x.resolve(id)
	if err != nil {
		return nil, err
	}
	d := &Detail{}
	var shown, statusSet string
	err = x.db.QueryRow(`SELECT `+summaryCols+`, n.header, n.body, n.shown, n.status_set, n.status_from FROM nodes n WHERE n.id = ?`, id).Scan(
		&d.ID, &d.Type, &d.Title, &d.Status, &d.Path, &d.Header, &d.Body, &shown, &statusSet, &d.StatusFrom)
	if err != nil {
		return nil, err
	}
	if d.Shown, err = decodeShown(shown); err != nil {
		return nil, err
	}
	if statusSet != "" {
		d.StatusSet = &graph.StatusSet{}
		if err := json.Unmarshal([]byte(statusSet), d.StatusSet); err != nil {
			return nil, err
		}
	}
	if d.Entries, err = x.subEntries(id); err != nil {
		return nil, err
	}
	if d.Out, err = x.out(id); err != nil {
		return nil, err
	}
	for i := range d.Entries {
		for j := range d.Entries[i].Entries {
			e := &d.Entries[i].Entries[j]
			if e.Links, err = x.out(e.ID); err != nil {
				return nil, err
			}
		}
	}
	if d.In, err = x.in(id); err != nil {
		return nil, err
	}
	return d, nil
}

func decodeShown(s string) ([]graph.ShownField, error) {
	var shown []graph.ShownField
	if err := json.Unmarshal([]byte(s), &shown); err != nil {
		return nil, err
	}
	return shown, nil
}

// subEntries returns the record's entries, grouped by list in name order, each
// list by seq. An entry's Title is its own: "" when it has none.
func (x *Index) subEntries(id string) ([]EntryList, error) {
	rows, err := x.db.Query(`SELECT n.id, n.type, n.title, n.status, n.path, n.local, n.list, n.shown
		FROM nodes n WHERE n.record = ?1 AND n.local != ''
		ORDER BY n.list, n.seq`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EntryList
	for rows.Next() {
		var e Entry
		var list, shown string
		if err := rows.Scan(&e.ID, &e.Type, &e.Title, &e.Status, &e.Path, &e.Local, &list, &shown); err != nil {
			return nil, err
		}
		if e.Shown, err = decodeShown(shown); err != nil {
			return nil, err
		}
		if n := len(out); n == 0 || out[n-1].List != list {
			out = append(out, EntryList{List: list})
		}
		l := &out[len(out)-1]
		l.Entries = append(l.Entries, e)
	}
	return out, rows.Err()
}

// out returns the links the node with the ID makes, a record or an entry.
func (x *Index) out(id string) ([]Link, error) {
	rows, err := x.db.Query(`SELECT e.name, e.pinned_rev, e.pinned_fp, e.concerns, `+summaryCols+`
		FROM edges e JOIN nodes n ON n.id = e.dst
		WHERE e.name != ?2 AND e.src = ?1
		ORDER BY e.name, n.id`, id, Containment)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Link
	for rows.Next() {
		var l Link
		var rev sql.NullInt64
		var fp string
		if err := rows.Scan(&l.Field, &rev, &fp, &l.Concerns, &l.Other.ID, &l.Other.Type, &l.Other.Title, &l.Other.Status, &l.Other.Path); err != nil {
			return nil, err
		}
		if rev.Valid {
			l.Pin = &Pin{Rev: int(rev.Int64), FP: fp}
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// in returns the links to the record, without containment. A link made by
// an entry is reported as coming from the entry's record, with Local the
// entry's local name.
func (x *Index) in(id string) ([]Link, error) {
	rows, err := x.db.Query(`SELECT e.name, e.pinned_rev, e.pinned_fp, e.concerns, `+summaryCols+`, s.local
		FROM edges e
		JOIN nodes s ON s.id = e.src
		JOIN nodes n ON n.id = s.record
		WHERE e.dst = ?1 AND e.name != ?2 ORDER BY e.name, n.id, e.src`, id, Containment)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Link
	for rows.Next() {
		var l Link
		var rev sql.NullInt64
		var fp string
		if err := rows.Scan(&l.Field, &rev, &fp, &l.Concerns, &l.Other.ID, &l.Other.Type, &l.Other.Title, &l.Other.Status, &l.Other.Path, &l.Local); err != nil {
			return nil, err
		}
		if rev.Valid {
			l.Pin = &Pin{Rev: int(rev.Int64), FP: fp}
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// Dependents returns the records that rely on the one called id, which may
// be an alias: those with a propagating link to it, those with one to them,
// and so on. Each is listed once, at its shortest depth, by depth then ID,
// so a cycle or a dense tangle of links costs no more than its links. The
// link that reached a record is the one from the lowest-numbered record on
// the previous level, then by field. A link that only mentions the record
// doesn't count, nor does containment.
func (x *Index) Dependents(id string) ([]Dependent, error) {
	id, err := x.resolve(id)
	if err != nil {
		return nil, err
	}
	// The walk is traversal only; which links propagate is stored.
	rows, err := x.db.Query(`SELECT dst, src, name FROM edges WHERE propagates = 1 ORDER BY dst, src, name`)
	if err != nil {
		return nil, err
	}
	type reach struct{ src, field string }
	in := map[string][]reach{} // by the record linked to
	for rows.Next() {
		var dst string
		var r reach
		if err := rows.Scan(&dst, &r.src, &r.field); err != nil {
			rows.Close()
			return nil, err
		}
		in[dst] = append(in[dst], r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()

	type found struct {
		id, via, field string
		depth          int
	}
	seen := map[string]bool{id: true}
	var order []found
	frontier := []string{id} // sorted, so the first link found to a record has the lowest via
	for depth := 1; len(frontier) > 0; depth++ {
		var next []found
		for _, via := range frontier {
			for _, r := range in[via] {
				if !seen[r.src] {
					seen[r.src] = true
					next = append(next, found{r.src, via, r.field, depth})
				}
			}
		}
		sort.Slice(next, func(i, j int) bool { return next[i].id < next[j].id })
		order = append(order, next...)
		frontier = frontier[:0]
		for _, f := range next {
			frontier = append(frontier, f.id)
		}
	}
	sum, err := x.db.Prepare(`SELECT ` + summaryCols + ` FROM nodes n WHERE n.id = ?`)
	if err != nil {
		return nil, err
	}
	defer sum.Close()
	summary := func(id string) (Summary, error) { return scanSummary(sum.QueryRow(id)) }
	out := make([]Dependent, 0, len(order))
	for _, f := range order {
		d := Dependent{Depth: f.depth, Field: f.field}
		if d.Summary, err = summary(f.id); err != nil {
			return nil, err
		}
		if d.On, err = summary(f.via); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

// Stale returns the links that need a re-check anywhere in the workspace, for
// any concern (see graph.Concern), grouped by the record that changed, by ID.
// It is the workspace-wide version of the list `where` gives an initiative.
func (x *Index) Stale() ([]Change, error) { return x.recheck("") }

// recheck returns the links with a concern, grouped by their target, whose
// source is a member of the initiative; an empty ini means every link.
func (x *Index) recheck(ini string) ([]Change, error) {
	rows, err := x.db.Query(`SELECT t.id, t.type, `+titleCol("t")+`, t.status, t.path, COALESCE(t.revision, 0),
		e.name, e.pinned_rev, e.pinned_fp, e.concerns, s.id, s.type, `+titleCol("s")+`, s.status, s.path
		FROM edges e JOIN nodes t ON t.id = e.dst JOIN nodes s ON s.id = e.src
		WHERE e.concerns != 0 AND (? = '' OR e.src IN (SELECT id FROM members WHERE initiative = ?))
		ORDER BY t.id, s.id, e.name`, ini, ini)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Change
	for rows.Next() {
		var t Summary
		var rev int
		var l RecheckLink
		var pinRev sql.NullInt64
		var fp string
		if err := rows.Scan(&t.ID, &t.Type, &t.Title, &t.Status, &t.Path, &rev,
			&l.Field, &pinRev, &fp, &l.Concerns, &l.Other.ID, &l.Other.Type, &l.Other.Title, &l.Other.Status, &l.Other.Path); err != nil {
			return nil, err
		}
		if pinRev.Valid {
			l.Pin = &Pin{Rev: int(pinRev.Int64), FP: fp}
		}
		if n := len(out); n == 0 || out[n-1].Target.ID != t.ID {
			out = append(out, Change{Target: t, Revision: rev})
		}
		c := &out[len(out)-1]
		c.Links = append(c.Links, l)
	}
	return out, rows.Err()
}

// Reopened returns the commitments resting on a belief that has fallen, by
// commitment then belief.
func (x *Index) Reopened() ([]Reopening, error) {
	rows, err := x.db.Query(`SELECT c.id, c.type, `+titleCol("c")+`, c.status, c.path, e.name, b.id, b.type, `+titleCol("b")+`, b.status, b.path
		FROM edges e JOIN nodes c ON c.id = e.src JOIN nodes b ON b.id = e.dst
		WHERE e.concerns & ? != 0 ORDER BY c.id, b.id, e.name`, uint8(graph.Reopens))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Reopening
	for rows.Next() {
		var r Reopening
		if err := rows.Scan(&r.Commitment.ID, &r.Commitment.Type, &r.Commitment.Title, &r.Commitment.Status, &r.Commitment.Path, &r.Field,
			&r.Belief.ID, &r.Belief.Type, &r.Belief.Title, &r.Belief.Status, &r.Belief.Path); err != nil {
			return nil, err
		}
		r.Status = r.Belief.Status
		out = append(out, r)
	}
	return out, rows.Err()
}
