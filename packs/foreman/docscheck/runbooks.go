package docscheck

import (
	"fmt"
	"strings"
	"time"

	"github.com/andycondon/loremason/internal/record"
	"github.com/andycondon/loremason/packs/foreman/repoprofile"
)

// lastFollowed is the field of a runbook's front matter that records when
// someone last followed it.
const lastFollowed = "last_followed"

// Runbooks warns about the runbooks, as docs lists them, that nobody has
// recorded following. A runbook records it with the field last_followed, a date
// as YYYY-MM-DD, in the YAML front matter at the top of the page; how long ago
// that was doesn't matter.
//
// It gives at most one finding, always a warning, with a line for each runbook
// at fault, in the order of pages.
func Runbooks(pages []Page, docs repoprofile.Docs) []Finding {
	var text strings.Builder
	for _, p := range pages {
		if docs.KindOf(p.Name) != repoprofile.Runbook {
			continue
		}
		if fault := followedFault(p.Text); fault != "" {
			text.WriteString(p.Name + ": " + fault + "\n")
		}
	}
	if text.Len() == 0 {
		return nil
	}
	return runbooksWarning(text.String())
}

// RunbooksNotChecked is the warning that the runbooks couldn't be checked, with
// the whole of why. Such a failure never fails the check.
func RunbooksNotChecked(why error) []Finding {
	return runbooksWarning("the runbooks weren't checked: " + why.Error())
}

func runbooksWarning(text string) []Finding {
	return []Finding{{From: "runbooks", Warning: true, Text: text}}
}

// followedFault says what is wrong with a runbook's record of being followed,
// or "" when it has one.
func followedFault(page string) string {
	const (
		none       = "nobody has recorded following it; once someone has, add " + lastFollowed + ": YYYY-MM-DD to its front matter"
		unreadable = "its record of being followed can't be read: "
	)
	header, _, _, ok := record.Split([]byte(page))
	if !ok {
		return none
	}
	fields, _, errs := record.ParseDocument(header)
	// Front matter that is no mapping has no fields, only what is wrong with it.
	if len(errs) > 0 && len(fields.Fields()) == 0 {
		return unreadable + "its front matter isn't a YAML mapping"
	}
	value, ok := fields.Get(lastFollowed)
	// Only a YAML null is no record: Plain also gives nil for what a record can't
	// hold, such as .inf or an anchored day, so decode the value instead.
	var decoded any
	if !ok || value.Decode(&decoded) == nil && decoded == nil {
		return none
	}
	day, ok := value.Scalar()
	if !ok {
		return unreadable + lastFollowed + " isn't a date as YYYY-MM-DD"
	}
	if strings.TrimSpace(day) == "" {
		return none
	}
	if _, err := time.Parse(time.DateOnly, day); err != nil {
		return unreadable + fmt.Sprintf("%s is %q, which isn't a date as YYYY-MM-DD", lastFollowed, day)
	}
	return ""
}
