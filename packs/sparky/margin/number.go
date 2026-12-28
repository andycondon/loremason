package margin

import (
	"fmt"

	num "github.com/andycondon/loremason/internal/number"
)

// howToRewrite is a clause, for a number not in the one form, that quotes it and
// says how to write it. It speaks of the digits only, not of a sign or a unit.
// A number that could be two gets both readings; one with no sure reading, only
// the form.
func howToRewrite(number string) string {
	if decimal, grouped, ok := num.BothReadings(number); ok {
		return fmt.Sprintf("\"%s\" could be %s or %s: write %s if the comma marks the decimals, or %s if it groups thousands",
			number, decimal, grouped, decimal, grouped)
	}
	if as, ok := num.Rewritten(number); ok {
		return fmt.Sprintf("write \"%s\" as %s", number, as)
	}
	return fmt.Sprintf("write \"%s\" in digits, with a point for decimals, nothing between groups of digits and no exponent", number)
}
