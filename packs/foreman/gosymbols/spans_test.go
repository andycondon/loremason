package gosymbols_test

import (
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/symbols"
	"github.com/andycondon/loremason/packs/foreman/gosymbols"
	"github.com/stretchr/testify/assert"
)

// spansOf returns the spans of a file of these lines.
func spansOf(lines ...string) []symbols.Span {
	return gosymbols.Spans(strings.Join(lines, "\n") + "\n")
}

func TestSpansTakeUpAFuncWithItsDocComment(t *testing.T) {
	assert.Equal(t, []symbols.Span{{Name: "Run", First: 3, Last: 6}, {Name: "init", First: 8, Last: 8}}, spansOf(
		"package p",
		"",
		"// Run runs.",
		"func Run() {",
		"	println()",
		"}",
		"",
		"func init() {}",
		"func _() {}",
	))
}

func TestSpansNameAMethodByItsReceiverType(t *testing.T) {
	assert.Equal(t, []symbols.Span{
		{Name: "Pair", First: 2, Last: 2},
		{Name: "Pair.Swap", First: 3, Last: 4},
	}, spansOf(
		"package p",
		"type Pair[K, V any] struct{}",
		"func (p *Pair[K, V]) Swap() {",
		"}",
	))
}

func TestSpansPutAnInterfaceMethodInsideItsType(t *testing.T) {
	spans := spansOf(
		"package p",
		"",
		"// Store stores.",
		"type Store interface {",
		"	// Get gets.",
		"	Get() string",
		"}",
	)
	assert.Equal(t, []symbols.Span{{Name: "Store", First: 3, Last: 7}, {Name: "Store.Get", First: 5, Last: 6}}, spans)
	assert.Equal(t, "Store.Get", symbols.Around(spans, 6, 6))
}

func TestSpansGiveEachSpecOfAGroupItsOwnPlace(t *testing.T) {
	assert.Equal(t, []symbols.Span{
		{Name: "A", First: 4, Last: 5},
		{Name: "B", First: 6, Last: 6},
		{Name: "C", First: 6, Last: 6},
		{Name: "v", First: 9, Last: 12},
	}, spansOf(
		"package p",
		"// The group.",
		"const (",
		"	// A is first.",
		"	A = 1",
		"	B, C = 2, 3",
		")",
		"",
		"// v is alone.",
		"var v = []int{",
		"	1,",
		"}",
	))
}

func TestSpansGiveWhatCouldBeReadOfAFileWithASyntaxError(t *testing.T) {
	spans := spansOf(
		"package p",
		"func Good() {",
		"}",
		"func Bad() {",
		"	x := = 1",
		"}",
	)
	assert.Equal(t, "Good", symbols.Around(spans, 2, 3))
	assert.Equal(t, "Bad", symbols.Around(spans, 5, 5))
}

func TestSpansCountTheLinesOfTheTextWhateverALineCommentSays(t *testing.T) {
	assert.Equal(t, []symbols.Span{{Name: "Run", First: 4, Last: 4}}, spansOf(
		"package p",
		"//line other.go:100",
		"",
		"func Run() {}",
	))
}
