package claims

import (
	"fmt"
	"strings"
)

// Update returns s changed: the claims of the sentences in drop are taken out,
// and then each fresh claim takes the place of the claims with its text, or
// goes at the end when there is none. Two texts are the same when they have the
// same words in order. Every other claim stays as it was, with its saved
// proofs. s itself isn't changed. A sentence in drop that no claim of s has is
// an error.
func Update(s Saved, fresh []Claim, drop []string) (Saved, error) {
	has := map[string]bool{}
	for _, c := range s.Claims {
		has[wordsOf(c.Text)] = true
	}
	dropped := map[string]bool{}
	var unknown []string
	for _, sentence := range drop {
		if !has[wordsOf(sentence)] {
			unknown = append(unknown, fmt.Sprintf("%q", wordsOf(sentence)))
		}
		dropped[wordsOf(sentence)] = true
	}
	if unknown != nil {
		return Saved{}, fmt.Errorf("no claim to drop has the sentence %s", strings.Join(unknown, ", nor "))
	}
	// toPlace holds the fresh claims of each text until they have a place.
	toPlace := map[string][]Claim{}
	for _, c := range fresh {
		toPlace[wordsOf(c.Text)] = append(toPlace[wordsOf(c.Text)], c)
	}
	replaced := map[string]bool{}
	out := Saved{Page: s.Page, Claims: []Claim{}}
	for _, c := range s.Claims {
		text := wordsOf(c.Text)
		switch {
		case dropped[text]:
		case toPlace[text] != nil:
			out.Claims = append(out.Claims, toPlace[text]...)
			delete(toPlace, text)
			replaced[text] = true
		case !replaced[text]:
			out.Claims = append(out.Claims, c)
		}
	}
	for _, c := range fresh {
		if text := wordsOf(c.Text); toPlace[text] != nil {
			out.Claims = append(out.Claims, c)
		}
	}
	return out, nil
}

// wordsOf is text with one space between its words.
func wordsOf(text string) string {
	return strings.Join(strings.Fields(text), " ")
}
