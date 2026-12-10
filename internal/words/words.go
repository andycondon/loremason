// Package words holds wording helpers shared across packages, check included.
package words

import "strings"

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
