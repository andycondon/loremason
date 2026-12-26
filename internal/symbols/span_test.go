package symbols_test

import (
	"testing"

	"github.com/andycondon/loremason/internal/symbols"
	"github.com/stretchr/testify/assert"
)

func TestAroundNamesTheSmallestSpanThatHoldsTheLines(t *testing.T) {
	spans := []symbols.Span{
		{Name: "outer", First: 1, Last: 20},
		{Name: "inner", First: 5, Last: 8},
		{Name: "next", First: 9, Last: 12},
		{Name: "twin", First: 30, Last: 31},
		{Name: "other twin", First: 30, Last: 31},
	}
	for _, c := range []struct {
		what        string
		first, last int
		want        string
	}{
		{"nested spans", 6, 7, "inner"},
		{"a span's own first and last lines", 5, 8, "inner"},
		{"lines that cross two spans", 8, 9, "outer"},
		{"lines no span holds", 21, 22, ""},
		{"lines that run out of every span", 19, 21, ""},
		{"a tie", 30, 30, "twin"},
	} {
		t.Run(c.what, func(t *testing.T) { assert.Equal(t, c.want, symbols.Around(spans, c.first, c.last)) })
	}
}
