package circuit

import (
	"fmt"
	"slices"
	"strings"

	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/words"
)

// Records is what CompareRecords found. Each entry is one sentence that names
// its part. Differences fail the check and warnings don't.
type Records struct{ Differences, Warnings []string }

// CompareRecords holds each part of the drawing against the record of the part
// selected on its BOM line: the part number, the datasheet link and the
// footprint's package. A BOM line
// that has candidates and none selected is a difference, whether or not the
// part is drawn. The sentences are in the order of the intended circuit's
// parts. A part that is in only one of the drawing and the circuit is for
// Compare to report. It is for a Report without Faults only: a faulted part's
// records can't be followed.
func CompareRecords(r Report, d Drawing) Records {
	var out Records
	for _, p := range r.Circuit.Parts {
		j := r.parts[p.Ref]
		if j.part == nil {
			// A line with no candidates has nothing to compare yet.
			if j.line != nil && len(j.line.Entries(fieldCandidates)) > 0 {
				out.differ("%s: its BOM line, %s (%q), has candidates and none is selected",
					p.Ref, j.line.ID, j.line.Fields.Text(fieldTitle))
			}
			continue
		}
		i := slices.IndexFunc(d.Parts, func(drawn DrawnPart) bool { return drawn.Ref == p.Ref })
		if i < 0 {
			continue
		}
		out.partNumber(d.Parts[i], j.part)
		out.datasheet(d.Parts[i], j.part)
		out.footprint(d.Parts[i], j.part)
	}
	return out
}

func (r *Records) differ(format string, args ...any) {
	r.Differences = append(r.Differences, fmt.Sprintf(format, args...))
}

func (r *Records) warn(format string, args ...any) {
	r.Warnings = append(r.Warnings, fmt.Sprintf(format, args...))
}

// partNumber compares the drawn part number, which has to be the record's or
// an order code that the record lists.
func (r *Records) partNumber(drawn DrawnPart, part *graph.Node) {
	// Scalar, not Text: a number of digits alone reads as a YAML integer.
	value, _ := part.Fields.Get(fieldPartNumber)
	number, _ := value.Scalar()
	switch {
	case number == "":
		r.differ("%s: the record of its selected part, %s, gives no part number to compare the drawing's with", drawn.Ref, part.ID)
	case drawn.PartNumber == "":
		r.differ("%s: the drawing gives no part number in its MPN field, and the selected part's is %s", drawn.Ref, number)
	case drawn.PartNumber == number:
	case goesOn(drawn.PartNumber, number) && listsOrderCode(part, drawn.PartNumber):
	default:
		hint := ""
		if goesOn(drawn.PartNumber, number) {
			hint = fmt.Sprintf("; if it is an order code of this part, list it in %s under \"%s\", in a row such as `| Orderable %s | … |`",
				part.ID, pinoutSection, drawn.PartNumber)
		}
		r.differ("%s: the drawing's part number is %s, and the selected part's is %s%s", drawn.Ref, drawn.PartNumber, number, hint)
	}
}

// goesOn reports whether code can be an order code of number: it starts with
// number, and where number ends in a digit it doesn't go on with another, which
// would be another number.
func goesOn(code, number string) bool {
	rest, ok := strings.CutPrefix(code, number)
	if !ok || rest == "" {
		return false
	}
	return !isDigit(number[len(number)-1]) || !isDigit(rest[0])
}

func isDigit(b byte) bool { return b >= '0' && b <= '9' }

// orderItems is how the Item of a row that lists order codes starts, in lower
// case.
var orderItems = []string{"orderable", "ordering", "order code"}

// listsOrderCode reports whether code stands as a whole word, outside
// brackets, in a row of the part's pinout section that lists order codes.
func listsOrderCode(part *graph.Node, code string) bool {
	return slices.ContainsFunc(pinoutItems(part), func(row itemRow) bool {
		item := strings.ToLower(row.item)
		if !slices.ContainsFunc(orderItems, func(start string) bool { return strings.HasPrefix(item, start) }) {
			return false
		}
		return slices.Contains(wordsOutsideBrackets(row.item+" "+row.value), code)
	})
}

// wordsOutsideBrackets splits text at its spaces, and takes the punctuation and
// markup off each word's ends. What is in brackets is left out. A word that a
// bracket touches is kept with a mark in it, so that no part of it passes for a
// word.
func wordsOutsideBrackets(text string) []string {
	var b strings.Builder
	depth := 0
	for _, c := range text {
		switch {
		case c == '(' || c == '[':
			if depth == 0 {
				b.WriteByte(0)
			}
			depth++
		case (c == ')' || c == ']') && depth > 0:
			depth--
		case depth == 0:
			b.WriteRune(c)
		}
	}
	out := strings.Fields(b.String())
	for i, w := range out {
		out[i] = strings.Trim(w, "`*\"',;:.")
	}
	return out
}

// itemRow is one named value of a part's pinout section.
type itemRow struct{ item, value string }

// pinoutItems returns the rows of the pinout section's tables of Item and
// Value, then its list items of the form `- Item: value`.
func pinoutItems(part *graph.Node) []itemRow {
	var out []itemRow
	for _, t := range part.Tables(pinoutSection) {
		if !slices.Contains(t.Columns, itemColumn) || !slices.Contains(t.Columns, valueColumn) {
			continue
		}
		for _, row := range t.Rows {
			out = append(out, itemRow{item: unquoted(t.Cell(row, itemColumn)), value: t.Cell(row, valueColumn)})
		}
	}
	for _, entry := range part.ListItems(pinoutSection) {
		if item, value, ok := strings.Cut(entry, ":"); ok {
			out = append(out, itemRow{item: unquoted(strings.TrimSpace(item)), value: strings.TrimSpace(value)})
		}
	}
	return out
}

// datasheet compares the drawn datasheet link with the addresses of the part's
// datasheets. A part with no link drawn has nothing to compare.
func (r *Records) datasheet(drawn DrawnPart, part *graph.Node) {
	if drawn.Datasheet == "" {
		return
	}
	links := part.Links(fieldDatasheets)
	unaddressed := 0
	var urls []string
	for _, link := range links {
		url := ""
		if link.Target != nil {
			value, _ := link.Target.Fields.Get(fieldURL)
			url, _ = value.Scalar()
		}
		switch {
		case url == "":
			unaddressed++
		case address(url) == address(drawn.Datasheet):
			return
		default:
			urls = append(urls, url)
		}
	}
	switch {
	case len(links) == 0:
		r.warn("%s: its datasheet link wasn't checked, since the record of its selected part, %s, has no datasheet", drawn.Ref, part.ID)
	case unaddressed > 0:
		r.warn("%s: its datasheet link wasn't checked, since a datasheet of its selected part, %s, has no web address", drawn.Ref, part.ID)
	default:
		r.differ("%s: the drawing's datasheet link is %s, and the selected part's datasheet is at %s", drawn.Ref, drawn.Datasheet, words.OrList(urls))
	}
}

// address is a link in the form in which two of one address are equal: they may
// differ in http or https, the case of the host, a fragment and a closing
// slash.
func address(link string) string {
	link, _, _ = strings.Cut(link, "#")
	for _, scheme := range []string{"http://", "https://"} {
		if len(link) < len(scheme) || !strings.EqualFold(link[:len(scheme)], scheme) {
			continue
		}
		rest := link[len(scheme):]
		end := strings.IndexAny(rest, "/?")
		if end < 0 {
			end = len(rest)
		}
		link = "//" + strings.ToLower(rest[:end]) + rest[end:]
		break
	}
	return strings.TrimSuffix(link, "/")
}
