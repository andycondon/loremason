// Package reread works out what a filed part record becomes when its part is read
// again: it matches the new rows with the filed ones, keeps the filed wording of
// those that are certainly the same, and reports all that a person has to look
// at.
package reread

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/andycondon/loremason/internal/extraction"
	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/partrecord"
	"github.com/andycondon/loremason/internal/record"
	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/retitle"
	"github.com/andycondon/loremason/internal/wording"
	"github.com/andycondon/loremason/internal/words"
)

// Result is what a filed part record becomes when its part is read again.
type Result struct {
	Values   map[string]record.Out // the header values to write; the title only when it changes
	Body     string                // every section, from the new file
	Breaking bool                  // whether what the record said may no longer hold

	newRows, filedRows []partrecord.Row // the rows with no pair
	changed            []changedPair
	lost               []lostFact
	header             []string // each header value that changes
	unsure             []retitle.Unsettled
	cited              []citedRow // the citations of wording the record no longer has
}

// citedRow is a citation of a filed row and the pair that rewords the row.
type citedRow struct {
	cite graph.RowCite
	pair pair[partrecord.RatingRow]
}

// lostFact is filed text outside the rows that the new body doesn't have.
type lostFact struct {
	section, text string
	now           string // the new Extraction line that stands in its place, when just one does
}

// New returns what the filed part record of type t becomes when the file f is a
// new reading of its part. datasheet is the ID of the artifact read and date
// the day of writing. A file for another part number is an error. It doesn't
// check the file, and doesn't change f or filed.
func New(f *extraction.File, t *registry.Type, filed *graph.Node, datasheet, date string) (*Result, error) {
	was := headerValue(filed.Fields, "part_number")
	if !strings.EqualFold(words.Unspaced(was), words.Unspaced(f.Part.PartNumber)) {
		return nil, fmt.Errorf("the file is for the part number %q and the filed record for %q", f.Part.PartNumber, was)
	}
	blocks := filed.Blocks()
	m := match(f, blocks)
	opts, err := m.file.Options(t, datasheet, date)
	if err != nil {
		return nil, err
	}
	// The body of an empty file is what extraction writes where a file gives
	// nothing.
	empty, err := (&extraction.File{}).Options(t, datasheet, date)
	if err != nil {
		return nil, err
	}
	r := &Result{Values: opts.Values, Body: opts.Body, newRows: m.newRows(), filedRows: m.filedRows(), changed: m.changed()}
	r.Breaking = len(r.filedRows) > 0 || len(r.changed) > 0
	r.rereadHeader(filed.Fields, datasheet)
	r.rereadTitle(m, filed.Fields)
	r.findCited(m.ratings.pairs, filed.RowCites())
	r.findLost(m.other, t.Body, empty.Body)
	return r, nil
}

// ---- the header ----

func headerValue(header record.Map, field string) string {
	v, _ := header.Get(field)
	s, _ := v.Scalar()
	return s
}

// rereadHeader notes the header values that change, keeps a filed lifecycle
// the new file doesn't give, and adds the datasheet's link when it is new.
func (r *Result) rereadHeader(header record.Map, datasheet string) {
	for _, name := range []string{"manufacturer", "part_number", "lifecycle"} {
		was := headerValue(header, name)
		out, given := r.Values[name]
		if !given {
			if was != "" {
				v, _ := header.Get(name)
				r.Values[name] = v.Out()
			}
			continue
		}
		if now := fmt.Sprint(out.Plain()); now != was {
			r.header = append(r.header, fmt.Sprintf("%s: %s -> %s", name, words.OrSay(was, "(none)"), now))
			// A value where there was none is only added.
			r.Breaking = r.Breaking || was != ""
		}
	}

	var links []record.Out
	if v, ok := header.Get("datasheets"); ok {
		for _, item := range v.Items() {
			target, _ := item.Scalar()
			if link, ok := item.Map(); ok {
				target = link.Text("to")
			}
			if target == datasheet {
				return
			}
			links = append(links, item.Out())
		}
	}
	r.Values["datasheets"] = record.List(append(links, record.Str(datasheet))...)
}

// rereadTitle writes the filed title when its numbers change, and keeps the
// ratings in it that can't be told. It doesn't set Breaking: a number's new
// form says the same, and a changed rating comes from a row that changed.
func (r *Result) rereadTitle(m matching, header record.Map) {
	was := headerValue(header, "title")
	now, unsure := m.titled().Title(was)
	r.unsure = unsure
	if now != was {
		r.Values["title"] = record.Str(now)
		r.header = append(r.header, fmt.Sprintf("title: %s -> %s", was, now))
	}
}

// ---- the citations ----

// findCited notes each citation that names a rating row by wording the record
// won't keep, so that it no longer finds the row. It doesn't set Breaking: only
// the form of a number changes.
func (r *Result) findCited(pairs []pair[partrecord.RatingRow], cites []graph.RowCite) {
	for _, c := range cites {
		for _, p := range pairs {
			item, condition := words.OneLine(p.filed.Item), words.OneLine(p.filed.Condition)
			if c.Item == item && c.Condition == condition &&
				(words.OneLine(p.read.Item) != item || words.OneLine(p.read.Condition) != condition) {
				r.cited = append(r.cited, citedRow{c, p})
			}
		}
	}
}

// text names the record and the entry that cite the row, and gives the row's
// old and new wording.
func (c citedRow) text() string {
	entry, rec := c.cite.From, c.cite.From.Record()
	wording := func(w partrecord.RatingRow) string {
		return "Item: " + words.OrSay(w.Item, "(empty)") + "; Condition: " + words.OrSay(w.Condition, "(empty)")
	}
	out := "- " + rec.ID + " (" + rec.Type().Name + ") " + words.OneLine(rec.Fields.Text("title")) +
		": " + entry.Local + ", " + c.cite.Field + "\n" +
		"  old: " + wording(c.pair.filed) + "\n" +
		"  new: " + wording(c.pair.read) + "\n"
	if c.cite.Accepted && words.OneLine(c.pair.filed.Condition) != words.OneLine(c.pair.read.Condition) {
		out += "  its accepted conditions hold the old Condition too: change it there as well\n"
	}
	return out
}

// ---- the text outside the rows ----

// fact is one block of a body, or one row of a table that holds no rows of the
// part's.
type fact struct {
	section, text string
	headed        string // a table's row with each cell under its heading, or ""
}

var listMarker = regexp.MustCompile(`^\s*(?:[-*+]|\d+[.)])\s+`)

// facts gives the blocks' texts, without list markers and the guide lines.
func facts(blocks []graph.Block, guides []string) []fact {
	var out []fact
	for _, b := range blocks {
		if b.Table != nil {
			if len(b.Table.Rows) == 0 {
				out = append(out, fact{section: b.Section, text: graph.TableRow(b.Table.Columns)})
			}
			for _, cells := range b.Table.Rows {
				out = append(out, fact{b.Section, graph.TableRow(cells), headedRow(b.Table.Columns, cells)})
			}
			continue
		}
		var lines []string
		for _, line := range strings.Split(b.Text, "\n") {
			if !slices.Contains(guides, strings.TrimSpace(line)) {
				lines = append(lines, line)
			}
		}
		if text := words.OneLine(listMarker.ReplaceAllString(strings.Join(lines, "\n"), "")); text != "" {
			out = append(out, fact{section: b.Section, text: text})
		}
	}
	return out
}

// headedRow is a table's row with every cell under its heading, in the table's
// order.
func headedRow(columns, cells []string) string {
	at := func(list []string, i int) string {
		if i < len(list) {
			return list[i]
		}
		return ""
	}
	var out []string
	for i := range max(len(columns), len(cells)) {
		out = append(out, words.OrSay(at(columns, i), "(no heading)")+": "+words.OrSay(at(cells, i), "(empty)"))
	}
	return strings.Join(out, "; ")
}

var dateLine = regexp.MustCompile(`^Date: \d{4}-\d{2}-\d{2}$`)

// findLost notes the filed text that the new body doesn't have. template is the
// part template's body, and empty the body of a file that gives nothing.
func (r *Result) findLost(filed []graph.Block, template, empty string) {
	var guides []string
	for _, line := range strings.Split(template, "\n") {
		if line = strings.TrimSpace(line); strings.HasPrefix(line, "_") {
			guides = append(guides, line)
		}
	}
	now := facts(partrecord.Body(r.Body).Blocks(), guides)
	nothing := facts(partrecord.Body(empty).Blocks(), guides)
	for _, was := range facts(filed, guides) {
		same := func(f fact) bool {
			return wording.SaidAlike(was.text, f.text)
		}
		if slices.ContainsFunc(now, same) || slices.ContainsFunc(nothing, same) ||
			was.section == partrecord.SecExtraction && dateLine.MatchString(was.text) {
			continue
		}
		lost := lostFact{section: was.section, text: words.OrSay(was.headed, was.text)}
		if was.section == partrecord.SecExtraction {
			lost.now = replacing(was.text, now)
		}
		r.lost = append(r.lost, lost)
		switch was.section {
		case partrecord.SecNotRead, partrecord.SecExtraction:
		case partrecord.SecSummary:
			r.Breaking = r.Breaking || !wording.NumbersKept(was.text, r.Body)
		default:
			r.Breaking = true
		}
	}
}

// replacing returns the new Extraction line that has the filed line's label
// and, for an Unsettled line, names its row, when just one does.
func replacing(was string, now []fact) string {
	name, row := lineName(was)
	if name == "" {
		return ""
	}
	var found []string
	for _, f := range now {
		n, other := lineName(f.text)
		if _, same := wording.Same(row, other); f.section == partrecord.SecExtraction && n == name && same {
			found = append(found, f.text)
		}
	}
	if len(found) != 1 {
		return ""
	}
	return found[0]
}

var pageOfRow = regexp.MustCompile(`, page \d+$`)

// lineName gives an Extraction line's label and, for an Unsettled line, the row
// it names, without its page.
func lineName(line string) (name, row string) {
	name, rest, ok := strings.Cut(line, ": ")
	if !ok {
		return "", ""
	}
	if name != "Unsettled" {
		return name, ""
	}
	quoted := false
	for i := 0; i < len(rest); i++ {
		switch {
		case rest[i] == '\\':
			i++
		case rest[i] == '"':
			quoted = !quoted
		case !quoted && strings.HasPrefix(rest[i:], ": "):
			return name, pageOfRow.ReplaceAllString(rest[:i], "")
		}
	}
	return name, rest
}

// ---- the report ----

// Report says, as plain text, what a person has to look at: the rows that
// weren't matched, the values that changed, the filed text that is no longer in
// the record, the header values that change, the ratings in the title to
// settle and the records that cite wording whose numbers changed.
func (r *Result) Report() string {
	var groups []string
	group := func(heading string, items []string) {
		if len(items) > 0 {
			groups = append(groups, heading+":\n"+words.Bullets(items))
		}
	}
	rows := func(rows []partrecord.Row) []string {
		var out []string
		for _, w := range rows {
			out = append(out, rowText(w))
		}
		return out
	}
	group("New rows that weren't matched", rows(r.newRows))
	group("Filed rows that weren't matched", rows(r.filedRows))
	if len(r.changed) > 0 {
		out := "Values that changed:\n"
		for _, p := range r.changed {
			out += "- old: " + words.OneLine(rowText(p.filed)) + "\n  new: " + words.OneLine(rowText(p.read)) + "\n"
		}
		groups = append(groups, out)
	}
	if len(r.lost) > 0 {
		out := "Filed text no longer in the record:\n"
		for _, l := range r.lost {
			out += "- " + words.OrSay(l.section, "Before the first heading") + ": " + l.text + "\n"
			if l.now != "" {
				out += "  now: " + l.now + "\n"
			}
		}
		groups = append(groups, out)
	}
	group("Header changes", r.header)
	var unsure []string
	for _, u := range r.unsure {
		unsure = append(unsure, u.Text+": "+u.Why)
	}
	group("Ratings in the title to settle", unsure)
	if len(r.cited) > 0 {
		out := "Records that cite wording whose numbers changed:\n"
		for _, c := range r.cited {
			out += c.text()
		}
		groups = append(groups, out)
	}
	if len(groups) == 0 {
		return "Every row was matched and nothing is left out.\n"
	}
	return strings.Join(groups, "\n")
}

// rowText is a row with its table and every cell under its heading, the
// record's columns first.
func rowText(r partrecord.Row) string {
	var cells []string
	for _, c := range r.Cells() {
		cells = append(cells, words.OrSay(c.Column, "(no heading)")+": "+words.OrSay(c.Text, "(empty)"))
	}
	return r.Table() + " row: " + strings.Join(cells, "; ")
}
