package index

import (
	"cmp"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/andycondon/loremason/internal/fingerprint"
	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/observe"
	"github.com/andycondon/loremason/internal/words"
)

// View is where an initiative stands: the answer to mason where. The records
// in it are the initiative's members, which are the records whose part_of
// links lead to it. Every list is sorted by ID.
type View struct {
	Initiative Summary
	Slug       string
	InProgress []Summary  // member tasks in force with progress in_progress
	Waiting    []Waiting  // member tasks in force with progress todo or blocked, by ID
	Tracked    []Tracked  // member tasks in force with a tracking link, by ID
	Spec       *Spec      // nil when the registry has no spec
	Loose      []Summary  // member records in force of the type that declares taken_in_by that no record takes in (registry.Registry.Loose), by ID; nil when no type declares it
	Open       []Question // member questions nothing settles
	Recheck    []Change   // records that changed under the members' links, by record
	ByType     []TypeList // one per type that declares a where heading and has member records in force, in the order of Registry.WhereTypes
	Notes      string     // the initiative's body, trimmed (see trimBody); "" when it has none
}

// TypeList is a type that declares a where heading, and the initiative's
// member records of it in force, by ID.
type TypeList struct {
	Heading string
	Records []Summary
}

// Question is a question still open, with the answers waiting for it.
type Question struct {
	Summary
	Pending []Summary // the sources of its pending answers links, such as a proposed or leaning decision
}

// Change is a record that has changed, and the members' links that need a
// re-check because of it.
type Change struct {
	Target   Summary
	Revision int           // the target's current revision
	Links    []RecheckLink // by the record holding the link, then field
}

// RecheckLink is a link that needs a re-check because of its target.
type RecheckLink struct {
	Link // Other is the record holding the link; Concerns is never 0
}

// Overview is what an initiative's README shows. Records no longer in force
// are left out.
type Overview struct {
	Initiative Summary
	Slug       string
	Purpose    string
	Goals      []string
	Ideas      []PageEntry // the initiative's ideas
	PRDs       []PageEntry
	Tasks      []PageEntry // the initiative's tasks, promoted ones included
	Order      []TaskOrder // which of Tasks waits on which other, by the ID waited on, then the ID waiting
	Findings   []PageEntry // findings produced in the initiative's activities or that mention it; not members, and with no status
	BOM        []BOMLine   // the initiative's bill of materials: the lines still to decide first, each group by title (see byTitle)
}

// PageEntry is a member record listed on an initiative's page, by title (see
// sortByTitle).
type PageEntry struct {
	Summary
	Progress string   // a task's progress; "" for a promoted task and for other records
	Tracked  *Tracked // a promoted task's tracking link; nil for every other record
}

// TaskOrder is one listed task that comes after another: Task is blocked_by
// After. Unlike Waiting, it covers tasks of any progress, and no blocker that
// isn't listed.
type TaskOrder struct {
	Task, After string // IDs of two of an Overview's Tasks
}

// BOMLine is a line of an initiative's bill of materials, as its page lists
// it. Its status is its supply: have, need or decide.
type BOMLine struct {
	Summary
	Quantity string   // "" when the record gives none
	Part     *Summary // the part of the selected candidate, the first in file order if several are; nil when none is selected
}

// DuplicateSlugError says two initiatives have the same slug, so the slug
// doesn't name one. The IDs do.
type DuplicateSlugError struct {
	Slug string
	IDs  []string // sorted
}

func (e *DuplicateSlugError) Error() string {
	return fmt.Sprintf("more than one initiative is called `%s`: %s", e.Slug, strings.Join(e.IDs, ", "))
}

// NotInitiativeError says a record exists but isn't an initiative.
type NotInitiativeError struct {
	ID, Type string
}

func (e *NotInitiativeError) Error() string {
	return fmt.Sprintf("%s is %s, not an initiative", e.ID, words.Article(e.Type))
}

// slugsAndIDs selects the names a mistyped initiative is compared with.
const slugsAndIDs = `SELECT slug FROM initiatives WHERE slug != '' UNION SELECT id FROM initiatives ORDER BY 1`

// bySlug returns the ID of the initiative with the slug. It returns "" when
// there is none, or when the slug is empty (an initiative with no slug has
// none to be found by), and a *DuplicateSlugError when there are several.
func (x *Index) bySlug(slug string) (string, error) {
	if slug == "" {
		return "", nil
	}
	rows, err := x.db.Query(`SELECT id FROM initiatives WHERE slug = ? ORDER BY id`, slug)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var found []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return "", err
		}
		found = append(found, id)
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	switch len(found) {
	case 0:
		return "", nil
	case 1:
		return found[0], nil
	}
	return "", &DuplicateSlugError{Slug: slug, IDs: found}
}

// initiative returns the ID of the initiative that name stands for: its
// slug, its ID or an alias. A name that is none of these gives a
// *NotFoundError with the nearest slugs and IDs, and a record that isn't an
// initiative gives a *NotInitiativeError.
func (x *Index) initiative(name string) (string, error) {
	if id, err := x.bySlug(name); err != nil || id != "" {
		return id, err
	}
	id, err := x.resolve(name)
	if errors.Is(err, ErrNotFound) {
		return "", x.notFoundIn(name, slugsAndIDs)
	}
	if err != nil {
		return "", err
	}
	var typ string
	if err := x.db.QueryRow(`SELECT type FROM nodes WHERE id = ?`, id).Scan(&typ); err != nil {
		return "", err
	}
	if typ != "initiative" {
		return "", &NotInitiativeError{ID: id, Type: typ}
	}
	return id, nil
}

// summaries runs a query that selects summaryCols from nodes n, and returns
// the records in the order it gives them.
func (x *Index) summaries(query string, args ...any) ([]Summary, error) {
	rows, err := x.db.Query(query, args...)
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

func (x *Index) summary(id string) (Summary, error) {
	return scanSummary(x.db.QueryRow(`SELECT `+summaryCols+` FROM nodes n WHERE n.id = ?`, id))
}

// Initiative is an initiative in one line, with its slug, which is "" when
// the record has none.
type Initiative struct {
	Summary
	Slug string
}

// Initiatives returns every initiative with its slug, by ID, including those
// whose slug is empty or shared.
func (x *Index) Initiatives() ([]Initiative, error) {
	rows, err := x.db.Query(`SELECT ` + summaryCols + `, i.slug FROM nodes n JOIN initiatives i ON i.id = n.id ORDER BY n.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Initiative
	for rows.Next() {
		var i Initiative
		if err := rows.Scan(&i.ID, &i.Type, &i.Title, &i.Status, &i.Path, &i.Slug); err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

// Where returns where the initiative stands, as View says. name is its slug,
// its ID or an alias. An unknown name gives a *NotFoundError, the name of another kind of
// record a *NotInitiativeError, and a slug two initiatives share a
// *DuplicateSlugError.
func (x *Index) Where(name string) (*View, error) {
	id, err := x.initiative(name)
	if err != nil {
		return nil, err
	}
	v := &View{}
	if v.Initiative, err = x.summary(id); err != nil {
		return nil, err
	}
	if err := x.db.QueryRow(`SELECT slug FROM initiatives WHERE id = ?`, id).Scan(&v.Slug); err != nil {
		return nil, err
	}
	if v.InProgress, err = x.summaries(`SELECT `+summaryCols+` FROM nodes n JOIN members m ON m.id = n.id
		WHERE m.initiative = ? AND n.type = 'task' AND n.in_force = 1 AND n.progress = 'in_progress' ORDER BY n.id`, id); err != nil {
		return nil, err
	}
	if v.Waiting, err = x.waiting(id); err != nil {
		return nil, err
	}
	if v.Tracked, err = x.Tracked(id); err != nil {
		return nil, err
	}
	if v.Spec, err = x.Spec(id); err != nil {
		return nil, err
	}
	if v.Loose, err = x.looseIdeas(id); err != nil {
		return nil, err
	}
	if v.Open, err = x.openQuestions(id); err != nil {
		return nil, err
	}
	for _, t := range x.reg.WhereTypes() {
		recs, err := x.summaries(`SELECT `+summaryCols+` FROM nodes n JOIN members m ON m.id = n.id
			WHERE m.initiative = ? AND n.type = ? AND n.in_force = 1 ORDER BY n.id`, id, t.Name)
		if err != nil {
			return nil, err
		}
		if len(recs) > 0 {
			v.ByType = append(v.ByType, TypeList{Heading: t.Where, Records: recs})
		}
	}
	if v.Recheck, err = x.recheck(id); err != nil {
		return nil, err
	}
	var body string
	if err := x.db.QueryRow(`SELECT body FROM nodes WHERE id = ?`, id).Scan(&body); err != nil {
		return nil, err
	}
	v.Notes = trimBody(body)
	return v, nil
}

// Tracked is a promoted task and the issue it is tracked in: what a refresh of the issue needs.
type Tracked struct {
	Task         Summary
	URL          string         // the url of the artifact its tracking link leads to (graph.Node.TrackedURL); "" when none
	Artifact     string         // the ID of the artifact that names the url (graph.Node.Outside().Artifact); "" when none
	Acknowledged fingerprint.FP // the tracked content as last acknowledged (graph.Node.Outside().Acked); zero when none
	Changed      bool           // a change to the tracked content is not yet acknowledged (graph.Node.Outside().Changed), as the index was built
	Gone         bool           // the task is no longer in force (rejected or superseded); only TrackedTask and TrackedAll return such a task
}

// Target is t as a view asks the provider about it.
func (t Tracked) Target() observe.Target {
	return observe.Target{ID: t.Task.ID, Title: t.Task.Title, URL: t.URL, Acknowledged: t.Acknowledged, Gone: t.Gone}
}

// Tracked returns the promoted tasks in force that are members of the
// initiative with ID initiative, or every promoted task in force when it is
// "", by ID.
func (x *Index) Tracked(initiative string) ([]Tracked, error) {
	return x.tracked(initiative, true)
}

// TrackedAll returns every promoted task, in force or not, by ID.
func (x *Index) TrackedAll() ([]Tracked, error) { return x.tracked("", false) }

// tracked returns the promoted tasks (the tracked table) that are members of
// the initiative with ID initiative, or every one when it is "", by ID. With
// inForceOnly it leaves out tasks no longer in force.
func (x *Index) tracked(initiative string, inForceOnly bool) ([]Tracked, error) {
	q := `SELECT ` + summaryCols + `, t.url, t.artifact, t.acked, t.changed, n.in_force FROM tracked t JOIN nodes n ON n.id = t.id`
	var args []any
	if initiative != "" {
		q += ` JOIN members m ON m.id = n.id WHERE m.initiative = ?`
		args = append(args, initiative)
	} else {
		q += ` WHERE 1 = 1`
	}
	if inForceOnly {
		q += ` AND n.in_force = 1`
	}
	rows, err := x.db.Query(q+` ORDER BY n.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Tracked
	for rows.Next() {
		t, err := scanTracked(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// TrackedTask returns the promoted task with ID id, in force or not; ok is
// false when it isn't promoted.
func (x *Index) TrackedTask(id string) (t Tracked, ok bool, err error) {
	row := x.db.QueryRow(`SELECT `+summaryCols+`, t.url, t.artifact, t.acked, t.changed, n.in_force FROM tracked t JOIN nodes n ON n.id = t.id WHERE t.id = ?`, id)
	t, err = scanTracked(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Tracked{}, false, nil
	}
	if err != nil {
		return Tracked{}, false, err
	}
	return t, true, nil
}

// scanTracked reads one row of the Tracked queries.
func scanTracked(r interface{ Scan(...any) error }) (Tracked, error) {
	var url, artifact, acked string
	var changed, inForce int
	s, err := scanSummary(r, &url, &artifact, &acked, &changed, &inForce)
	if err != nil {
		return Tracked{}, err
	}
	var fp fingerprint.FP // zero when nothing was acknowledged
	if acked != "" {
		if fp, err = fingerprint.Parse(acked); err != nil {
			return Tracked{}, err
		}
	}
	return Tracked{Task: s, URL: url, Artifact: artifact, Acknowledged: fp, Changed: changed != 0, Gone: inForce == 0}, nil
}

// waitingTasks selects the member tasks that wait: summaryCols, then whether
// the task's progress is blocked.
var waitingTasks = `SELECT ` + summaryCols + `, n.progress = 'blocked' FROM nodes n JOIN members m ON m.id = n.id
	WHERE m.initiative = ? AND n.type = 'task' AND n.in_force = 1 AND n.progress IN ('todo', 'blocked') ORDER BY n.id`

// blockerTargets selects the targets of a task's blocked_by links: summaryCols,
// then work, then whether the target is a member of the initiative.
var blockerTargets = `SELECT DISTINCT ` + summaryCols + `, n.work,
	EXISTS (SELECT 1 FROM members m WHERE m.id = n.id AND m.initiative = ?)
	FROM edges e JOIN nodes n ON n.id = e.dst
	WHERE e.src = ? AND e.name = 'blocked_by' ORDER BY n.id`

// waiting returns the initiative's todo and blocked tasks, each with the
// targets of its blocked_by links.
func (x *Index) waiting(ini string) ([]Waiting, error) {
	rows, err := x.db.Query(waitingTasks, ini)
	if err != nil {
		return nil, err
	}
	var out []Waiting
	for rows.Next() {
		var w Waiting
		if err := rows.Scan(&w.Task.ID, &w.Task.Type, &w.Task.Title, &w.Task.Status, &w.Task.Path, &w.SetBlocked); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, w)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	for i := range out {
		if out[i].By, err = x.blockers(ini, out[i].Task.ID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// blockers returns the targets of the blocked_by links of a task in the
// initiative ini, by ID.
func (x *Index) blockers(ini, task string) ([]Blocker, error) {
	rows, err := x.db.Query(blockerTargets, ini, task)
	if err != nil {
		return nil, err
	}
	var out []Blocker
	for rows.Next() {
		var b Blocker
		var work int
		if err := rows.Scan(&b.ID, &b.Type, &b.Title, &b.Status, &b.Path, &work, &b.Member); err != nil {
			rows.Close()
			return nil, err
		}
		if work < 1 || work > 255 || !graph.Work(work).Valid() {
			rows.Close()
			return nil, fmt.Errorf("index: %s has work %d, which isn't a kind of work; the index needs a rebuild", b.ID, work)
		}
		b.Work = graph.Work(work)
		out = append(out, b)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	for i := range out {
		b := &out[i]
		if b.Work != graph.WorkTracked {
			continue
		}
		t, ok, err := x.TrackedTask(b.ID)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, fmt.Errorf("index: %s is tracked, but the index holds no tracking link for it", b.ID)
		}
		b.Tracked = &t
		if b.Member {
			continue
		}
		if b.Initiatives, err = x.initiativesOf(b.ID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// initiativesOf returns the initiatives the record is a member of, by ID.
func (x *Index) initiativesOf(id string) ([]Initiative, error) {
	rows, err := x.db.Query(`SELECT DISTINCT `+summaryCols+`, i.slug FROM members m
		JOIN initiatives i ON i.id = m.initiative JOIN nodes n ON n.id = i.id
		WHERE m.id = ? ORDER BY n.id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Initiative
	for rows.Next() {
		var i Initiative
		if err := rows.Scan(&i.ID, &i.Type, &i.Title, &i.Status, &i.Path, &i.Slug); err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

// looseIdeas returns the initiative's loose records, by ID: its members in
// force of the type that declares taken_in_by (an idea) that no record in
// force of TakenInBy.Type, in any initiative, links to by TakenInBy.Edge.
// It returns nil when no type declares taken_in_by.
func (x *Index) looseIdeas(ini string) ([]Summary, error) {
	t, ok := x.reg.Loose()
	if !ok {
		return nil, nil
	}
	return x.summaries(`SELECT `+summaryCols+` FROM nodes n JOIN members m ON m.id = n.id
		WHERE m.initiative = ? AND n.type = ? AND n.in_force = 1
		AND NOT EXISTS (SELECT 1 FROM edges e JOIN nodes s ON s.id = e.src
			WHERE e.dst = n.id AND e.name = ? AND s.type = ? AND s.in_force = 1)
		ORDER BY n.id`, ini, t.Name, t.TakenInBy.Edge, t.TakenInBy.Type)
}

// openQuestions returns the initiative's open records (questions): those that
// nothing settles, and those that something settles while another answer
// still waits, with their pending answers.
func (x *Index) openQuestions(ini string) ([]Question, error) {
	qs, err := x.summaries(`SELECT `+summaryCols+` FROM nodes n JOIN members m ON m.id = n.id
		WHERE m.initiative = ? AND n.open = 1 ORDER BY n.id`, ini)
	if err != nil {
		return nil, err
	}
	var out []Question
	for _, q := range qs {
		pending, err := x.summaries(`SELECT DISTINCT `+summaryCols+` FROM edges e JOIN nodes n ON n.id = e.src
			WHERE e.dst = ? AND e.pending = 1 ORDER BY n.id`, q.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, Question{Summary: q, Pending: pending})
	}
	return out, nil
}

// Overview returns what the README of the initiative with the slug shows. An
// unknown slug gives a *NotFoundError, and a slug two initiatives share a
// *DuplicateSlugError naming both, so a caller can report that neither gets
// a page.
func (x *Index) Overview(slug string) (*Overview, error) {
	id, err := x.bySlug(slug)
	if err != nil {
		return nil, err
	}
	if id == "" {
		return nil, x.notFoundIn(slug, slugsAndIDs)
	}
	o := &Overview{Slug: slug}
	var goals string
	if err := x.db.QueryRow(`SELECT `+summaryCols+`, i.purpose, i.goals
		FROM nodes n JOIN initiatives i ON i.id = n.id WHERE n.id = ?`, id).Scan(
		&o.Initiative.ID, &o.Initiative.Type, &o.Initiative.Title, &o.Initiative.Status, &o.Initiative.Path,
		&o.Purpose, &goals); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(goals), &o.Goals); err != nil {
		return nil, fmt.Errorf("%s: goals: %w", id, err)
	}
	for _, list := range []struct {
		typ string
		to  *[]PageEntry
	}{{"idea", &o.Ideas}, {"prd", &o.PRDs}, {"task", &o.Tasks}} {
		if *list.to, err = x.entries(id, list.typ); err != nil {
			return nil, err
		}
	}
	promoted, err := x.Tracked(id)
	if err != nil {
		return nil, err
	}
	for _, t := range promoted {
		o.Tasks = append(o.Tasks, PageEntry{Summary: t.Task, Tracked: &t})
	}
	sortByTitle(o.Tasks)
	if o.Order, err = x.taskOrder(id, o.Tasks); err != nil {
		return nil, err
	}
	if o.Findings, err = x.findings(id); err != nil {
		return nil, err
	}
	if o.BOM, err = x.bom(id); err != nil {
		return nil, err
	}
	return o, nil
}

// taskOrder returns which of tasks, the initiative's listed tasks, waits on which
// other of them, by the ID waited on, then the ID waiting. A blocked_by link to
// any other record is left out.
func (x *Index) taskOrder(ini string, tasks []PageEntry) ([]TaskOrder, error) {
	listed := map[string]bool{}
	for _, t := range tasks {
		listed[t.ID] = true
	}
	rows, err := x.db.Query(`SELECT DISTINCT e.src, e.dst FROM edges e JOIN members m ON m.id = e.src
		WHERE m.initiative = ? AND e.name = 'blocked_by' AND e.src != e.dst ORDER BY e.dst, e.src`, ini)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TaskOrder
	for rows.Next() {
		var o TaskOrder
		if err := rows.Scan(&o.Task, &o.After); err != nil {
			return nil, err
		}
		if listed[o.Task] && listed[o.After] {
			out = append(out, o)
		}
	}
	return out, rows.Err()
}

// trimBody returns a record's body with CRLF line endings made LF and the
// space around it trimmed. It is the one home for "the body, trimmed".
func trimBody(body string) string {
	return strings.TrimSpace(strings.ReplaceAll(body, "\r\n", "\n"))
}

// sortByTitle sorts entries by title ignoring case, for every letter, not
// only A to Z (strings.ToLower), then by ID.
func sortByTitle(es []PageEntry) {
	slices.SortStableFunc(es, func(a, b PageEntry) int { return byTitle(a.Summary, b.Summary) })
}

// byTitle compares two records by title ignoring case, then by ID.
func byTitle(a, b Summary) int {
	return cmp.Or(strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)), strings.Compare(a.ID, b.ID))
}

// findings returns the findings produced in the initiative's activities and
// those that mention the initiative, each once, by title (see sortByTitle).
func (x *Index) findings(ini string) ([]PageEntry, error) {
	rows, err := x.db.Query(`SELECT `+summaryCols+`, n.progress FROM nodes n
		WHERE n.type = 'finding' AND n.id IN (SELECT id FROM produced WHERE initiative = ?
			UNION SELECT src FROM edges WHERE dst = ? AND name = 'mentions') ORDER BY n.id`, ini, ini)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PageEntry
	for rows.Next() {
		var e PageEntry
		if err := rows.Scan(&e.ID, &e.Type, &e.Title, &e.Status, &e.Path, &e.Progress); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sortByTitle(out)
	return out, nil
}

// entries returns the initiative's members of one type that are in force, by
// title (see sortByTitle); it leaves out promoted tasks, which Overview adds
// from Tracked.
func (x *Index) entries(ini, typ string) ([]PageEntry, error) {
	rows, err := x.db.Query(`SELECT `+summaryCols+`, n.progress FROM nodes n JOIN members m ON m.id = n.id
		WHERE m.initiative = ? AND n.type = ?
		AND n.in_force = 1 AND n.tracked = 0 ORDER BY n.id`, ini, typ)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PageEntry
	for rows.Next() {
		var e PageEntry
		if err := rows.Scan(&e.ID, &e.Type, &e.Title, &e.Status, &e.Path, &e.Progress); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sortByTitle(out)
	return out, nil
}

// bom returns the lines of the initiative's bill of materials: those still to
// decide first, then the others, each group by title (see byTitle).
func (x *Index) bom(ini string) ([]BOMLine, error) {
	lines, err := x.entries(ini, "bom_line")
	if err != nil {
		return nil, err
	}
	var decide, rest []BOMLine
	for _, e := range lines {
		l := BOMLine{Summary: e.Summary}
		if l.Quantity, err = x.quantity(e.ID); err != nil {
			return nil, err
		}
		if l.Part, err = x.selectedPart(e.ID); err != nil {
			return nil, err
		}
		if l.Status == "decide" {
			decide = append(decide, l)
		} else {
			rest = append(rest, l)
		}
	}
	return append(decide, rest...), nil
}

// quantity returns the quantity of a bill of materials line, "" when it has
// none.
func (x *Index) quantity(line string) (string, error) {
	var text string
	if err := x.db.QueryRow(`SELECT shown FROM nodes WHERE id = ?`, line).Scan(&text); err != nil {
		return "", err
	}
	shown, err := decodeShown(text)
	if err != nil {
		return "", err
	}
	for _, f := range shown {
		if f.Name == "quantity" {
			return f.Value, nil
		}
	}
	return "", nil
}

// selectedPart returns the part of a bill of materials line's selected
// candidate, the first in file order if several are, or nil when none is.
func (x *Index) selectedPart(line string) (*Summary, error) {
	parts, err := x.summaries(`SELECT `+summaryCols+` FROM nodes c
		JOIN edges e ON e.src = c.id AND e.name = 'part'
		JOIN nodes n ON n.id = e.dst
		WHERE c.record = ? AND c.list = 'candidates' AND c.status = 'selected' ORDER BY c.seq LIMIT 1`, line)
	if err != nil || len(parts) == 0 {
		return nil, err
	}
	return &parts[0], nil
}

// ResolveInitiative returns the initiative that name stands for, with its
// slug. The name may be a slug, an ID or an alias, as in Where, and the
// errors are Where's.
func (x *Index) ResolveInitiative(name string) (Initiative, error) {
	id, err := x.initiative(name)
	if err != nil {
		return Initiative{}, err
	}
	s, err := x.summary(id)
	if err != nil {
		return Initiative{}, err
	}
	ini := Initiative{Summary: s}
	err = x.db.QueryRow(`SELECT slug FROM initiatives WHERE id = ?`, id).Scan(&ini.Slug)
	return ini, err
}
