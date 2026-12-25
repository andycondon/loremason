package docscheck

import (
	"fmt"
	"strings"

	"github.com/andycondon/loremason/packs/foreman/repoprofile"
)

// Length warns about the pages that have more words than the limit docs gives
// them. A page's words are all the text of its file split at white space, so
// front matter, tables and code count too.
//
// It gives at most one finding, always a warning, with a line for each page
// over its limit, in the order of pages.
func Length(pages []Page, docs repoprofile.Docs) []Finding {
	var text strings.Builder
	for _, p := range pages {
		n, limit := len(strings.Fields(p.Text)), docs.WordLimit(p.Name)
		if n > limit {
			fmt.Fprintf(&text, "%s: %d words, over its limit of %d\n", p.Name, n, limit)
		}
	}
	if text.Len() == 0 {
		return nil
	}
	return lengthWarning(text.String())
}

// LengthNotChecked is the warning that the pages' lengths couldn't be checked,
// with the whole of why. Such a failure never fails the check.
func LengthNotChecked(why error) []Finding {
	return lengthWarning("the pages' lengths weren't checked: " + why.Error())
}

func lengthWarning(text string) []Finding {
	return []Finding{{From: "length", Warning: true, Text: text}}
}
