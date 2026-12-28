package extraction

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/partrecord"
	"github.com/andycondon/loremason/internal/record"
	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/words"
)

// The fields each Value cell is written from, in the order the notes on their
// numbers are given.
var (
	ratingCell  = []string{"min", "typ", "nom", "max", "unlabelled", "statement", "note"}
	packageCell = []string{"value"}
)

// Options returns what graph.Create needs to write the part record of type t
// for the file: the header values, the link to the datasheet's artifact and the
// filled body. date is the day of writing, as 2026-12-27. The body's headings,
// their order and the tables' header rows are the template's, and its guide
// lines are left out; a heading or column the template has and this code
// doesn't, or lacks and it needs, is an error. It doesn't check the file.
func (f *File) Options(t *registry.Type, datasheet, date string) (graph.CreateOptions, error) {
	sections, err := partrecord.Sections(t.Body)
	if err != nil {
		return graph.CreateOptions{}, err
	}
	var b strings.Builder
	for i, s := range sections {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString("## " + s.Name + "\n\n" + f.section(s, date))
	}
	values := map[string]record.Out{
		"manufacturer": record.Str(f.Part.Manufacturer),
		"part_number":  record.Str(f.Part.PartNumber),
	}
	if f.Part.Lifecycle != "" {
		values["lifecycle"] = record.Str(f.Part.Lifecycle)
	}
	return graph.CreateOptions{
		Values: values,
		Links:  map[string][]string{"datasheets": {datasheet}},
		Body:   b.String(),
	}, nil
}

// ---- the file's rows ----

func (s Source) origin() partrecord.Origin {
	return partrecord.Origin{Page: pageText(s.Page), ReadFrom: s.ReadFrom}
}

// RatingRows gives the entries as rows of the part record.
func (f *File) RatingRows() []partrecord.RatingRow {
	out := make([]partrecord.RatingRow, len(f.Ratings))
	for i, r := range f.Ratings {
		out[i] = partrecord.RatingRow{Item: r.Item, Value: r.cell(), Condition: r.Condition, Origin: r.origin()}
	}
	return out
}

// PackageRows gives the entries as rows of the part record.
func (f *File) PackageRows() []partrecord.PackageRow {
	out := make([]partrecord.PackageRow, len(f.Package))
	for i, p := range f.Package {
		out[i] = partrecord.PackageRow{Item: p.Item, Value: p.cell(), Origin: p.origin()}
	}
	return out
}

// PinRows gives the entries as rows of the part record.
func (f *File) PinRows() []partrecord.PinRow {
	out := make([]partrecord.PinRow, len(f.Pinout))
	for i, p := range f.Pinout {
		out[i] = partrecord.PinRow{
			Pin: p.Pin, Name: p.Name, Function: words.Beside(p.Function, p.readAs("function")), Origin: p.origin(),
		}
	}
	return out
}

// ---- the sections ----

func (f *File) section(s partrecord.Section, date string) string {
	switch s.Name {
	case partrecord.SecSummary:
		return words.OrSay(words.OneLine(f.Summary), "No summary given.") + "\n"
	case partrecord.SecRatings:
		return s.Tables[0].Fill(partrecord.AsRows(f.RatingRows()), "No ratings given.")
	case partrecord.SecPackage:
		var parts []string
		for _, t := range s.Tables {
			if t.Pins() {
				parts = append(parts, t.Fill(partrecord.AsRows(f.PinRows()), "No pins given."))
			} else {
				parts = append(parts, t.Fill(partrecord.AsRows(f.PackageRows()), "No package facts given."))
			}
		}
		return strings.Join(parts, "\n")
	case partrecord.SecErrata:
		return f.errata()
	case partrecord.SecNotRead:
		var lines []string
		for _, s := range f.NotStated {
			lines = append(lines, "Not stated: "+s)
		}
		for _, s := range f.NotRead {
			lines = append(lines, "Not read: "+s)
		}
		if len(lines) == 0 {
			return "Nothing is listed as not stated or not read.\n"
		}
		return words.Bullets(lines)
	default: // partrecord.SecExtraction: partrecord.Sections admits no other
		return f.extraction(date)
	}
}

func (f *File) errata() string {
	if len(f.Errata) == 0 {
		return "None listed\n"
	}
	var lines []string
	for _, e := range f.Errata {
		text := func(in, value string) string { return words.Beside(words.OneLine(value), e.readAs(in)) }
		var parts []string
		add := func(label, in, value string) {
			if v := text(in, value); v != "" {
				parts = append(parts, label+v)
			}
		}
		add("", "summary", e.Summary)
		add("applies to: ", "applies_to", e.AppliesTo)
		add("workaround: ", "workaround", e.Workaround)
		if e.Page != 0 {
			parts = append(parts, "page "+pageText(e.Page))
		}
		if e.ReadFrom != "" {
			parts = append(parts, "read from: "+e.ReadFrom)
		}
		line := strings.Join(parts, "; ")
		if id := text("id", e.ID); id != "" {
			line = id + ": " + line
		}
		lines = append(lines, line)
	}
	return words.Bullets(lines)
}

func (f *File) extraction(date string) string {
	d := f.Datasheet
	lines := []string{
		"Datasheet: " + words.OrSay(d.Title, "no title given"),
		"Version: " + words.OrSay(d.Version, "not given"),
		"Pages read: " + words.OrSay(f.PagesRead, "not given"),
		"Method: " + words.OrSay(f.Method, "not given"),
	}
	if d.DepartsFromMarker != "" {
		lines = append(lines, "Departs from the decimal marker: "+d.DepartsFromMarker)
	}

	// note adds a row's lines: one for its judged numbers that no cell or text
	// carries, and one for each held number.
	note := func(row string, page int, judged []Judged, unsettled []Unsettled) {
		if page != 0 {
			row += ", page " + pageText(page)
		}
		if len(judged) > 0 {
			lines = append(lines, row+": "+readAs(judged))
		}
		for _, u := range unsettled {
			lines = append(lines, fmt.Sprintf("Unsettled: %s: %s; looked at: %s", row, strings.Join(u.Readings, " or "), u.LookedAt))
		}
	}
	for _, r := range f.Ratings {
		row := fmt.Sprintf("Ratings row %q", r.Item)
		if r.Condition != "" {
			row += fmt.Sprintf(", condition %q", r.Condition)
		}
		note(row, r.Page, without(r.Judged, ratingCell...), r.Unsettled)
	}
	for _, p := range f.Package {
		note(fmt.Sprintf("Package row %q", p.Item), p.Page, without(p.Judged, packageCell...), p.Unsettled)
	}
	for _, p := range f.Pinout {
		note(fmt.Sprintf("Pin %q (%s)", p.Pin, p.Name), p.Page, without(p.Judged, "function"), p.Unsettled)
	}
	for _, e := range f.Errata {
		name := e.ID
		if name == "" {
			name = e.Summary
		}
		note(fmt.Sprintf("Erratum %q", name), e.Page, without(e.Judged, "id", "summary", "applies_to", "workaround"), e.Unsettled)
	}
	// The summary's and the title's numbers, which stand in no entry.
	for _, j := range f.Judged {
		note(topRow(j.In), 0, []Judged{j}, nil)
	}
	for _, u := range f.Unsettled {
		note(topRow(u.In), 0, nil, []Unsettled{u})
	}

	lines = append(lines, "Date: "+date, "Pages are PDF pages (the viewer's page number).", partrecord.SpotCheckPending)
	return words.Bullets(lines)
}

func topRow(in string) string {
	switch in {
	case "summary":
		return "Summary"
	case "title_words":
		return "Title"
	}
	return in
}

// ---- cells and notes ----

// cell is the rating's Value cell.
func (r Rating) cell() string {
	var values []string
	for _, v := range []struct{ label, value string }{
		{"min", r.Min}, {"typ", r.Typ}, {"nom", r.Nom}, {"max", r.Max}, {"unlabelled", r.Unlabelled},
	} {
		if v.value != "" {
			values = append(values, words.Beside(v.label+" "+v.value, r.Unit))
		}
	}
	if r.Statement != "" {
		values = append(values, r.Statement)
	}
	return noted(strings.Join(values, ", "), r.Note, r.Source, ratingCell)
}

// cell is the package fact's Value cell.
func (p Package) cell() string {
	return noted(p.Value, "", p.Source, packageCell)
}

// noted puts after a Value cell's values, each in brackets of its own, the
// note, why its numbers were read so, and that it holds a held number.
func noted(values, note string, s Source, fields []string) string {
	out := values
	if note != "" {
		out = words.Beside(out, "("+note+")")
	}
	out = words.Beside(out, s.readAs(fields...))
	if slices.ContainsFunc(s.Unsettled, func(u Unsettled) bool { return slices.Contains(fields, u.In) }) {
		out = words.Beside(out, "(unsettled)")
	}
	return out
}

// readAs is the bracketed note for the judged numbers in the fields, in the
// fields' order, or "" when there is none.
func (s Source) readAs(fields ...string) string {
	var judged []Judged
	for _, field := range fields {
		for _, j := range s.Judged {
			if j.In == field {
				judged = append(judged, j)
			}
		}
	}
	if len(judged) == 0 {
		return ""
	}
	return "(" + readAs(judged) + ")"
}

// readAs says why numbers were read so: readings next to each other that share
// a reason are joined by ", ", and groups with different reasons by "; ".
func readAs(judged []Judged) string {
	var groups []string
	for i := 0; i < len(judged); {
		var readings []string
		reason := judged[i].Reason
		for ; i < len(judged) && judged[i].Reason == reason; i++ {
			readings = append(readings, judged[i].Reading)
		}
		groups = append(groups, strings.Join(readings, ", ")+": "+reason)
	}
	return "read as " + strings.Join(groups, "; ")
}

// without returns the judged numbers that are in none of the fields.
func without(judged []Judged, fields ...string) []Judged {
	var out []Judged
	for _, j := range judged {
		if !slices.Contains(fields, j.In) {
			out = append(out, j)
		}
	}
	return out
}

func pageText(page int) string {
	if page == 0 {
		return ""
	}
	return strconv.Itoa(page)
}
