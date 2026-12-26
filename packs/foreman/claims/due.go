package claims

import (
	"context"
	"fmt"
	"io/fs"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/andycondon/loremason/internal/symbols"
	"github.com/andycondon/loremason/packs/foreman/toolset"
)

// Doubtful is a claim that may no longer hold.
type Doubtful struct {
	Page  string
	Claim Claim
	Why   []string // a line for the sentence, and one for each proof that no longer holds
}

// Due returns the claims of saved that may no longer hold in the repo as it is
// now, in the order given. A claim is doubtful when its sentence is no longer
// on its page, or when any of its proofs no longer holds.
//
// A proof by lines holds when its file has a run of lines that Prove would copy
// as the same text under the same name, wherever in the file that is, and no
// fewer such runs than its Copies. A proof
// by a whole file holds when the file's hash is the same. A page or file that
// can't be read makes its claims doubtful and is no error. readPlaces is called
// once, with the pages and JavaScript files that hold a proof's lines, or not at
// all.
func Due(ctx context.Context, saved []Saved, repo fs.FS, toolsets toolset.Catalogue, readPlaces ReadPlaces) ([]Doubtful, error) {
	p := prover{repo: repo, files: map[string]file{}}
	var all []checked
	var toName []run
	for _, s := range saved {
		page, pageErr := p.read(s.Page)
		for _, claim := range s.Claims {
			c := checked{Doubtful: Doubtful{Page: s.Page, Claim: claim}}
			switch {
			case pageErr != nil:
				c.Why = append(c.Why, fmt.Sprintf("page %s: %v", s.Page, pageErr))
			case !onPage(string(page.data), claim.Text):
				c.Why = append(c.Why, "the sentence is no longer on the page")
			}
			for _, proof := range claim.Proofs {
				runs, why := p.find(proof)
				c.proofs = append(c.proofs, found{proof: proof, runs: runs, why: why})
				toName = append(toName, runs...)
			}
			all = append(all, c)
		}
	}

	spans, err := p.spans(ctx, toName, toolsets, readPlaces)
	if err != nil {
		return nil, err
	}
	var doubtful []Doubtful
	for _, c := range all {
		for _, f := range c.proofs {
			switch {
			case f.why != "":
				c.Why = append(c.Why, f.proof.File+": "+f.why)
			case f.proof.Lines != "":
				switch n := f.places(spans[f.proof.File]); {
				case n == 0:
					c.Why = append(c.Why, f.proof.File+": the name around the lines has changed")
				case n < f.proof.Copies:
					c.Why = append(c.Why, f.proof.File+": these lines stood in several places under that name and there are fewer now")
				}
			}
		}
		if len(c.Why) > 0 {
			doubtful = append(doubtful, c.Doubtful)
		}
	}
	return doubtful, nil
}

// checked is a claim whose proofs have been looked for, before the lines found
// are named.
type checked struct {
	Doubtful
	proofs []found
}

// found is what was found of one proof: why it no longer holds, or for a proof
// by lines the runs of lines with its text.
type found struct {
	proof Proof
	runs  []run
	why   string
}

// places counts the runs that have the name the proof was saved with.
func (f found) places(spans []symbols.Span) int {
	n := 0
	for _, r := range f.runs {
		if symbols.Around(spans, r.first, r.last) == f.proof.Name {
			n++
		}
	}
	return n
}

// find looks for proof in its file. It returns why the proof no longer holds,
// or for a proof by lines the runs that Prove would copy as the same text,
// whose names are still to be compared.
func (p prover) find(proof Proof) (runs []run, why string) {
	f, err := p.read(proof.File)
	if err != nil {
		return nil, symbols.OneLine(err.Error())
	}
	if proof.Lines == "" {
		now, _, _, err := p.prove(Place{File: proof.File, Whole: true})
		switch {
		case err != nil:
			return nil, symbols.OneLine(err.Error())
		case now.Hash != proof.Hash:
			return nil, "the file has changed"
		}
		return nil, ""
	}
	n := strings.Count(proof.Lines, "\n") + 1
	for start := 1; start+n-1 <= len(f.lines); start++ {
		// The error is that the lines are all blank, which no proof's are.
		now, first, last, err := p.prove(Place{File: proof.File, First: start, Last: start + n - 1})
		if err == nil && now.Lines == proof.Lines {
			runs = append(runs, run{file: proof.File, first: first, last: last})
		}
	}
	if len(runs) == 0 {
		return nil, "the lines have changed or gone"
	}
	return runs, ""
}

// onPage reports whether the page's source has the words of text in order, with
// any white space between them, at least once in a place where they stand on
// their own (see alone).
func onPage(page, text string) bool {
	words := strings.Fields(text)
	if len(words) == 0 {
		return false
	}
	for from := 0; ; {
		i := strings.Index(page[from:], words[0])
		if i < 0 {
			return false
		}
		start := from + i
		if end, ok := follow(page, start+len(words[0]), words[1:]); ok && alone(page, start, end) {
			return true
		}
		from = start + 1
	}
}

// follow returns where the words end when they come next in page after at, each
// after some white space.
func follow(page string, at int, words []string) (end int, ok bool) {
	for _, w := range words {
		rest := strings.TrimLeftFunc(page[at:], unicode.IsSpace)
		if len(rest) == len(page[at:]) || !strings.HasPrefix(rest, w) {
			return 0, false
		}
		at = len(page) - len(rest) + len(w)
	}
	return at, true
}

// closingMarks are the marks that may close around words without adding to them:
// those of code, emphasis, brackets and quotes.
const closingMarks = "`*_~)]\"'”’"

// alone reports whether page[start:end] stands on its own and isn't part of a
// longer sentence. No comma, letter or digit may come before it on its line.
// After it anything may follow when it ends a sentence itself, with . ! ? or :
// before any closing marks. Otherwise, past any spaces and closing marks, only
// the end of the line, a |, a <br tag or the end of a sentence may follow.
func alone(page string, start, end int) bool {
	inLine := func(r rune) bool { return r != '\n' && unicode.IsSpace(r) }
	wordly := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }
	before, _ := utf8.DecodeLastRuneInString(strings.TrimRightFunc(page[:start], inLine))
	if before == ',' || wordly(before) {
		return false
	}
	last, _ := utf8.DecodeLastRuneInString(strings.TrimRight(page[start:end], closingMarks))
	if strings.ContainsRune(".!?:", last) {
		return true
	}
	rest := strings.TrimLeftFunc(page[end:], func(r rune) bool { return inLine(r) || strings.ContainsRune(closingMarks, r) })
	switch {
	case rest == "", rest[0] == '\n', rest[0] == '|', strings.HasPrefix(rest, "<br"):
		return true
	case strings.IndexByte(".!?", rest[0]) >= 0:
		next, _ := utf8.DecodeRuneInString(rest[1:])
		return !wordly(next)
	}
	return false
}
