package reread

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/internal/extraction"
	"github.com/andycondon/loremason/internal/partrecord"
)

const (
	ratingsHead = "## Ratings\n\n| Item | Value | Condition | Page | Read from |\n| --- | --- | --- | --- | --- |\n"
	packageHead = "## Package and pinout\n\n| Item | Value | Page | Read from |\n| --- | --- | --- | --- |\n"
	pinHead     = "## Package and pinout\n\n| Pin | Name | Function | Page | Read from |\n| --- | --- | --- | --- | --- |\n"
)

func matchBody(f *extraction.File, body string) matching {
	return match(f, partrecord.Body(body).Blocks())
}

func TestMatchTakesTheOneNumberForm(t *testing.T) {
	for _, c := range []struct{ filed, read, record string }{
		{"470 to 1,000 µF", "470 to 1000 µF", "470 to 1000 µF"},
		{"VCC = 5.0 V", "VCC = 5 V", "VCC = 5 V"},
	} {
		t.Run(c.filed, func(t *testing.T) {
			f := &extraction.File{Ratings: []extraction.Rating{{Item: "Ripple current multiplier", Condition: c.read}}}

			m := matchBody(f, ratingsHead+"| Ripple current multiplier | 1 | "+c.filed+" | 3 | text |\n")

			require.Len(t, m.ratings.pairs, 1)
			assert.Equal(t, c.record, m.file.Ratings[0].Condition)
			assert.Equal(t, c.record, m.ratings.pairs[0].read.Condition)
			assert.Empty(t, m.newRows())
			assert.Empty(t, m.filedRows())
			assert.Equal(t, c.read, f.Ratings[0].Condition, "f itself isn't changed")
		})
	}
}

func TestMatchPairsNeitherWhenARowCouldBeTwo(t *testing.T) {
	for name, c := range map[string]struct {
		filed       string
		read        []string
		pairs       int
		unreadFiled int
	}{
		"one new, one filed":                {"| A | 1 | 5 V |\n", []string{"5 V"}, 1, 0},
		"two filed candidates":              {"| A | 1 | 5 V |\n| A | 2 | 5.0 V |\n", []string{"5 V"}, 0, 2},
		"two new candidates":                {"| A | 1 | 5 V |\n", []string{"5 V", "5.0 V"}, 0, 1},
		"an exact copy among two":           {"| A | 1 | 1 V |\n| A | 2 | 1,000 V |\n", []string{"1 V"}, 0, 2},
		"neither value nor page decides it": {"| A | 1 | 5 V | 3 |\n| A | 2 | 5 V | 4 |\n", []string{"5 V"}, 0, 2},
	} {
		t.Run(name, func(t *testing.T) {
			f := &extraction.File{}
			for _, condition := range c.read {
				f.Ratings = append(f.Ratings, extraction.Rating{Item: "A", Condition: condition, Max: "2", Source: extraction.Source{Page: 4}})
			}

			m := matchBody(f, ratingsHead+c.filed)

			assert.Len(t, m.ratings.pairs, c.pairs)
			assert.Len(t, m.newRows(), len(c.read)-c.pairs)
			assert.Len(t, m.filedRows(), c.unreadFiled)
		})
	}
}

func TestMatchRowsWithinEachTable(t *testing.T) {
	f := &extraction.File{
		Ratings: []extraction.Rating{{Item: "Mass"}},
		Package: []extraction.Package{{Item: "Height 1.0 mm max", Value: "2"}, {Item: "Width", Value: "3"}},
		Pinout:  []extraction.Pin{{Pin: "1", Name: "IO 2"}, {Pin: "2", Name: "IO 3"}},
	}
	body := packageHead + "| Height 1 mm max | 9 | 1 | text |\n| Mass | 1 g | 1 | text |\n\n" +
		"| Pin | Name | Function |\n| --- | --- | --- |\n| 1 | IO 2 | in |\n| 2 | IO 3.0 | out |\n"

	m := matchBody(f, body)

	assert.Len(t, m.pkg.pairs, 1)
	require.Len(t, m.pinout.pairs, 1)
	assert.Equal(t, "Height 1 mm max", m.file.Package[0].Item)
	assert.Equal(t, "IO 2", m.pinout.pairs[0].filed.Name)
	assert.Len(t, m.newRows(), 3, "the rating, the width and the pin whose name's number differs")
	assert.Len(t, m.filedRows(), 2, "the mass among the package facts, and the pin IO 3.0")
}

func TestMatchKnowsATableByItsSectionAndColumns(t *testing.T) {
	f := &extraction.File{Ratings: []extraction.Rating{{Item: "Current"}}, Pinout: []extraction.Pin{{Pin: "1", Name: "EN"}}}
	body := "## Ratings\n\nAll at 25 °C.\n\n| Value | Item | Symbol |\n| --- | --- | --- |\n| 1 A | Current | I | extra |\n\n" +
		"| Curve | Page |\n| --- | --- |\n| derating | 3 |\n\n" +
		pinHead + "| 1 | EN | enable | 2 | text |\n\n## Summary\n\n| Item |\n| --- |\n| Current |\n"

	m := matchBody(f, body)

	require.Len(t, m.ratings.pairs, 1)
	assert.Len(t, m.pinout.pairs, 1)
	assert.Contains(t, m.ratings.pairs[0].filed.Other, partrecord.Cell{Text: "extra"})
	assert.Len(t, m.other, 3, "the prose, the table with no Item and the one in another section")
	assert.Empty(t, m.filedRows())
}
