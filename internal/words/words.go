// Package words holds wording helpers shared across packages, check included.
package words

import (
	"fmt"
	"strings"
)

// AndList joins names as "a, b and c".
func AndList(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// OrList joins names as "a, b or c".
func OrList(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " or " + names[len(names)-1]
}

// Article puts "a" or "an" before word, as in "a belief" or "an initiative": "an" when word starts with a, e, i, o or u.
func Article(word string) string {
	if word != "" && strings.ContainsRune("aeiou", rune(word[0])) {
		return "an " + word
	}
	return "a " + word
}

// Plural writes a count with its noun, adding an s unless the count is one:
// "2 warnings".
func Plural(n int, noun string) string {
	if n != 1 {
		noun += "s"
	}
	return fmt.Sprintf("%d %s", n, noun)
}

// OrDash writes a status as listed: "-" when the record has none.
func OrDash(status string) string {
	if status == "" {
		return "-"
	}
	return status
}

// RecordLine writes a record as listed plain: ID, type, status ("-" when it
// has none) and title, two spaces apart.
func RecordLine(id, typ, status, title string) string {
	return fmt.Sprintf("%s  %s  %s  %s", id, typ, OrDash(status), title)
}

// OneLine puts a text on one line, with one space between its words.
func OneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// Unspaced is a text without its white space.
func Unspaced(s string) string { return strings.Join(strings.Fields(s), "") }

// Beside puts a space between the two texts that aren't empty.
func Beside(a, b string) string { return strings.TrimSpace(a + " " + b) }

// OrSay is a text on one line, or none when it is empty.
func OrSay(s, none string) string {
	if s = OneLine(s); s != "" {
		return s
	}
	return none
}

// Bullets writes each text as a list item on one line.
func Bullets(lines []string) string {
	var b strings.Builder
	for _, line := range lines {
		b.WriteString("- " + OneLine(line) + "\n")
	}
	return b.String()
}
