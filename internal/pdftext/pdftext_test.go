package pdftext

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCut(t *testing.T) {
	for name, c := range map[string]struct {
		out   string
		first int
		want  []Page
	}{
		"each page ends in a form feed":       {"  one\n\n\ftwo\n\f", 1, []Page{{1, "  one\n\n"}, {2, "two\n"}}},
		"a page with no text keeps its place": {"one\n\f\fthree\n\f", 1, []Page{{1, "one\n"}, {2, ""}, {3, "three\n"}}},
		"a last page with no text":            {"one\n\f\f", 1, []Page{{1, "one\n"}, {2, ""}}},
		"only a page with no text":            {"\f", 1, []Page{{1, ""}}},
		"one page asked for":                  {"three\n\f", 3, []Page{{3, "three\n"}}},
		"no pages":                            {"", 1, nil},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, c.want, cut(c.out, c.first))
		})
	}
}

func TestPageBlank(t *testing.T) {
	assert.True(t, Page{}.Blank())
	assert.True(t, Page{Text: "  \n\n\t\n"}.Blank())
	assert.False(t, Page{Text: "\n   5\n"}.Blank())
}
