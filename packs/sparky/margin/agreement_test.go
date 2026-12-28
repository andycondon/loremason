package margin

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/andycondon/loremason/internal/ratingcell"
)

// Two readers take a Value cell apart: ratingcell.Claims, which a part's reread
// compares cells by, and cellValues here. Where Claims reads a value, both must
// give its number the same label. Some they read differently on purpose, always
// with Claims saying the more: it keeps a bound such as < in the value's text
// where cellValues makes it a label; calls the lower end of a range with a
// negative end its minimum, where cellValues goes by size or gives no label; and
// takes a range joined by a spaced ~, one with no unit on its second end, a + at
// both ends and a label before a dash or ~, which cellValues leaves unlabelled so
// that a margin isn't worked out from them.
func TestCellValuesAgreesWithRatingcell(t *testing.T) {
	var cells []string
	units := []string{"V", "mA", " mΩ", " volts", " A", " kΩ"}
	for _, u := range units {
		for _, join := range []string{" to ", "-", " - ", "–", " – ", "...", "…", ".."} {
			cells = append(cells, "4.5"+join+"5.5"+u, "4.5"+u+join+"5.5"+u, "5.5"+u+join+"4.5"+u)
		}
		for _, label := range []string{"min", "Min.", "minimum", "typ", "Typical", "nom", "nominal", "max", "MAX", "maximum", "unlabelled", "(typ)", "(max.)"} {
			cells = append(cells, label+" 4.5"+u, "4.5"+u+" "+label, label+" -4.5"+u, "min 4.5"+u+", "+label+" 5"+u,
				"4.5"+u+" "+label+", 5"+u+" max", label+" 4.5"+u+" (note 3)", label+" 4.5 to 5.5"+u, "4.5 to 5.5"+u+" "+label)
		}
		cells = append(cells, "4.5"+u, "-4.5"+u, "±4.5"+u, "min 4.5"+u+", typ 5"+u+", max 5.5"+u+" (read as 5.5: the point)")
	}

	for _, join := range []string{" to ", " - ", "..."} {
		cells = append(cells, "5.5 V"+join+"4500 mV", "4500 mV"+join+"5.5 V", "5.5 kΩ"+join+"900 Ω", "500 mV"+join+"0.1 V",
			"5.5 VDC"+join+"4.5 V", "4.5 V"+join+"5.5 VDC", "0.3 V"+join+"300 mV")
	}
	// A ~ can mean "about", and never makes a label.
	for _, cell := range []string{"5 A ~6 A", "12 V ~14 V", "4.5 ~ 5.5 V", "channel 3 ~5 A"} {
		values, _, _ := cellValues(cell)
		for _, v := range values {
			assert.Equal(t, unlabelled, v.label, cell)
		}
	}

	read := 0
	for _, cell := range cells {
		values, _, _ := cellValues(cell)
		labels := map[string]bool{}
		for _, v := range values {
			labels[fmt.Sprintf("%g %d %s", v.Number, v.Unit, v.label)] = true
		}
		for _, c := range ratingcell.Claims(cell) {
			if c.Kind != ratingcell.Value {
				continue
			}
			alone, _, _ := cellValues(c.Text)
			for _, v := range alone {
				read++
				assert.True(t, labels[fmt.Sprintf("%g %d %s", v.Number, v.Unit, c.Label)],
					"%q: Claims gives %g the label %q, and cellValues %v", cell, v.Number, c.Label, labels)
			}
		}
	}
	assert.Greater(t, read, len(cells)/2, "most cells are read by both")
}
