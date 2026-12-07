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
	Local string  // in Detail.In, for a link made by a sub-record, that sub-record's local name ("s1") with Other the record holding it; otherwise ""
	Other Summary // the record at the other end
	Pin   *Pin    // nil when the link isn't pinned
}

// Detail is everything stored about one record.
type Detail struct {
	Summary
	Header string             // the record's header as JSON; "" for a sub-record, or when its file couldn't be read
	Body   string             // "" for a sub-record, or when its file couldn't be read
	Shown  []graph.ShownField // the record's shown fields, in the type's order
	Out    []Link             // links the record makes, by field then target
	In     []Link             // links to the record, by field then source record; one made by a sub-record has Local set
	Items  []ItemList         // the record's sub-records by list name, each list in file order
}

// Item is a sub-record as show lists it.
type Item struct {
	Summary                    // ID is the full ID (bom_x/c1); Status its own; Title "" when the entry has none
	Local   string             // c1
	Shown   []graph.ShownField // its shown fields
	Links   []Link             // the links the sub-record holds
}

// ItemList is one list field of a record and its sub-records, in file order.
type ItemList struct {
	Field string // candidates
	Items []Item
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

const summaryCols = `n.id, n.type, n.title, n.status, n.path`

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
	var shown string
	err = x.db.QueryRow(`SELECT `+summaryCols+`, n.header, n.body, n.shown FROM nodes n WHERE n.id = ?`, id).Scan(
		&d.ID, &d.Type, &d.Title, &d.Status, &d.Path, &d.Header, &d.Body, &shown)
	if err != nil {
		return nil, err
	}
	if d.Shown, err = decodeShown(shown); err != nil {
		return nil, err
	}
	out, err := x.out(id)
	if err != nil {
		return nil, err
	}
	if d.Items, err = x.items(id); err != nil {
		return nil, err
	}
	// A sub-record's links move to its item; the record keeps its own.
	at := map[string]*Item{}
	for i := range d.Items {
		for j := range d.Items[i].Items {
			it := &d.Items[i].Items[j]
			at[it.Local] = it
		}
	}
	for _, l := range out {
		it := at[l.Local]
		if l.Local == "" || it == nil {
			d.Out = append(d.Out, l)
			continue
		}
		l.Local = ""
		it.Links = append(it.Links, l)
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

// items returns the record's sub-records, grouped by list in name order,
// each list by seq. An item's Title is "" when it has none of its own.
func (x *Index) items(id string) ([]ItemList, error) {
	rows, err := x.db.Query(`SELECT `+summaryCols+`, n.list, n.shown, n.titled
		FROM nodes n WHERE n.id IN (SELECT src FROM edges WHERE dst = ? AND name = ?)
		ORDER BY n.list, n.seq`, id, Containment)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ItemList
	for rows.Next() {
		var it Item
		var list, shown string
		var titled bool
		if it.Summary, err = scanSummary(rows, &list, &shown, &titled); err != nil {
			return nil, err
		}
		if !titled {
			it.Title = ""
		}
		it.Local = strings.TrimPrefix(it.ID, id+"/")
		if it.Shown, err = decodeShown(shown); err != nil {
			return nil, err
		}
		if n := len(out); n == 0 || out[n-1].Field != list {
			out = append(out, ItemList{Field: list})
		}
		l := &out[len(out)-1]
		l.Items = append(l.Items, it)
	}
	return out, rows.Err()
}

// out returns the links made by the record and by its sub-records. Each of
// a sub-record's has Local set, for Show to move to its item. Containment
// itself isn't a link to report.
func (x *Index) out(id string) ([]Link, error) {
	rows, err := x.db.Query(`SELECT e.name, e.pinned_rev, e.pinned_fp, `+summaryCols+`, e.src
		FROM edges e JOIN nodes n ON n.id = e.dst
		WHERE e.name != ?2 AND (e.src = ?1 OR e.src IN (SELECT c.src FROM edges c WHERE c.dst = ?1 AND c.name = ?2))
		ORDER BY e.name, n.id, e.src`, id, Containment)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Link
	for rows.Next() {
		var l Link
		var rev sql.NullInt64
		var fp, src string
		if err := rows.Scan(&l.Field, &rev, &fp, &l.Other.ID, &l.Other.Type, &l.Other.Title, &l.Other.Status, &l.Other.Path, &src); err != nil {
			return nil, err
		}
		if rev.Valid {
			l.Pin = &Pin{Rev: int(rev.Int64), FP: fp}
		}
		if src != id {
			l.Local = strings.TrimPrefix(src, id+"/")
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// in returns the links to the record, without containment. A link made by
// a sub-record is reported as coming from the sub-record's record, with Local
// the sub-record's local name.
func (x *Index) in(id string) ([]Link, error) {
	rows, err := x.db.Query(`SELECT e.name, e.pinned_rev, e.pinned_fp, `+summaryCols+`, e.src
		FROM edges e
		LEFT JOIN edges c ON c.src = e.src AND c.name = ?2
		JOIN nodes n ON n.id = COALESCE(c.dst, e.src)
		WHERE e.dst = ?1 AND e.name != ?2 ORDER BY e.name, n.id, e.src`, id, Containment)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Link
	for rows.Next() {
		var l Link
		var rev sql.NullInt64
		var fp, src string
		if err := rows.Scan(&l.Field, &rev, &fp, &l.Other.ID, &l.Other.Type, &l.Other.Title, &l.Other.Status, &l.Other.Path, &src); err != nil {
			return nil, err
		}
		if rev.Valid {
			l.Pin = &Pin{Rev: int(rev.Int64), FP: fp}
		}
		if src != l.Other.ID {
			l.Local = strings.TrimPrefix(src, l.Other.ID+"/")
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
	rows, err := x.db.Query(`SELECT t.id, t.type, t.title, t.status, t.path, COALESCE(t.revision, 0),
		e.name, e.pinned_rev, e.pinned_fp, e.concerns, s.id, s.type, s.title, s.status, s.path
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
	rows, err := x.db.Query(`SELECT c.id, c.type, c.title, c.status, c.path, e.name, b.id, b.type, b.title, b.status, b.path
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
