package main

import (
	"errors"
	"fmt"
)

// verdict is what the judge found a report to be.
type verdict string

const (
	verdictFound     verdict = "found"     // it reports one or more of the case's answers
	verdictUncounted verdict = "uncounted" // real, but not in the answers or not the checker's job, as wording
	verdictUntrue    verdict = "untrue"
)

// report is one thing a checker reported, as a judge read it.
type report struct {
	Says    string   `json:"says"`
	Verdict verdict  `json:"verdict"`
	Answers []string `json:"answers,omitempty"` // the IDs of the answers it found
}

// score is how one run of a case did.
type score struct {
	Found  int `json:"found"`  // the answers found
	Of     int `json:"of"`     // the answers the case has
	Untrue int `json:"untrue"` // the reports that aren't true
	Tokens int `json:"tokens"` // what the checker used, without the judge
}

// scoreRun scores the reports of one run of c, whose checker used tokens. An
// answer counts once however many reports found it, each untrue report counts,
// and an uncounted one changes nothing. It refuses a verdict it doesn't know, a
// found report that names no answer or one c doesn't have, and another report
// that names answers: a score made from a judge's mistake would be wrong
// unseen.
func scoreRun(c evalCase, tokens int, reports []report) (score, error) {
	has := map[string]bool{}
	for _, a := range c.Answers {
		has[a.ID] = true
	}
	s := score{Of: len(c.Answers), Tokens: tokens}
	found := map[string]bool{}
	for i, r := range reports {
		var err error
		switch r.Verdict {
		case verdictFound:
			if len(r.Answers) == 0 {
				err = errors.New("found, but it names no answer")
			}
			for _, id := range r.Answers {
				if !has[id] {
					err = fmt.Errorf("the case has no answer %q", id)
					break
				}
				found[id] = true
			}
		case verdictUncounted, verdictUntrue:
			if len(r.Answers) > 0 {
				err = fmt.Errorf("%s, but it names answers", r.Verdict)
			}
			if r.Verdict == verdictUntrue {
				s.Untrue++
			}
		default:
			err = fmt.Errorf("unknown verdict %q", r.Verdict)
		}
		if err != nil {
			return score{}, fmt.Errorf("report %d: %w", i+1, err)
		}
	}
	s.Found = len(found)
	return s, nil
}
