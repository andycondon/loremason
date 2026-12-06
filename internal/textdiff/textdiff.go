// Package textdiff compares two texts line by line, by their longest common subsequence of lines.
package textdiff

import "strings"

// Diff returns the lines of old and new as one text: each line kept is written "  line",
// each line only in old "- line", each line only in new "+ line", in order, every line
// ending in "\n". Old and new are split on "\n"; a final empty line from a trailing
// newline is dropped. It is "" when both are empty. Where lines are removed and added at
// the same place, the removals come first. Line endings are not normalised.
func Diff(old, new string) string {
	a, b := lines(old), lines(new)

	// lcs[i][j] is the length of the longest common subsequence of a[i:] and b[j:].
	lcs := make([][]int, len(a)+1)
	for i := range lcs {
		lcs[i] = make([]int, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}

	var out strings.Builder
	i, j := 0, 0
	for i < len(a) || j < len(b) {
		switch {
		case i < len(a) && j < len(b) && a[i] == b[j]:
			out.WriteString("  " + a[i] + "\n")
			i++
			j++
		case i < len(a) && (j == len(b) || lcs[i+1][j] >= lcs[i][j+1]):
			out.WriteString("- " + a[i] + "\n")
			i++
		default:
			out.WriteString("+ " + b[j] + "\n")
			j++
		}
	}
	return out.String()
}

// lines splits text on "\n", dropping the empty last element a trailing newline leaves.
func lines(text string) []string {
	parts := strings.Split(text, "\n")
	if parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	return parts
}
