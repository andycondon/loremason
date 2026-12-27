package extraction_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/internal/extraction"
	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/testws"
)

// sheetArtifact is a datasheet's artifact whose header holds the lines given.
func sheetArtifact(t *testing.T, lines string) *graph.Node {
	t.Helper()
	w := testws.New(t, map[string]string{"artifact/art_7k3m9q.md": "---\nid: art_7k3m9q\ntitle: Sheet\nkind: page\n" +
		"url: https://example.com/a.pdf\n" + lines + "created: 2026-11-22\n---\n"})
	g, _, err := graph.Load(w.Root, w.Reg(), nil)
	require.NoError(t, err)
	n := g.Node("art_7k3m9q")
	require.NotNil(t, n)
	return n
}

const (
	pointSheet = "conventions: {decimal_marker: point}\n"
	commaSheet = "conventions: {decimal_marker: comma}\n"
)

func markerFile(marker string) *extraction.File {
	return &extraction.File{Datasheet: extraction.Datasheet{DecimalMarker: marker}}
}

func TestCheckMarkerRefusesADifferentMarker(t *testing.T) {
	const start = "datasheet.decimal_marker: the decimal marker differs: in the file it is "
	const onSheet = ", and on the datasheet's artifact art_7k3m9q it is "
	for name, c := range map[string]struct{ sheet, file, want string }{
		"a decimal point, and a decimal comma": {
			pointSheet, "comma", start + "a decimal comma" + onSheet + "a decimal point",
		},
		"no decimal marker recorded, and a decimal comma": {
			"", "comma", start + "a decimal comma" + onSheet + "not settled",
		},
		"a decimal comma, and a marker that isn't settled": {
			commaSheet, "", start + "not settled" + onSheet + "a decimal comma",
		},
	} {
		t.Run(name, func(t *testing.T) {
			assert.EqualError(t, markerFile(c.file).CheckMarker(sheetArtifact(t, c.sheet)), c.want)
		})
	}
}

func TestCheckMarkerLeavesAMarkerThatIsNeitherToCheck(t *testing.T) {
	for name, sheet := range map[string]string{"a point": pointSheet, "a comma": commaSheet, "none": ""} {
		t.Run(name, func(t *testing.T) {
			assert.NoError(t, markerFile("dot").CheckMarker(sheetArtifact(t, sheet)))
		})
	}
}

func TestCheckMarkerAcceptsTheSameMarker(t *testing.T) {
	for name, c := range map[string]struct{ sheet, file string }{
		"a point in both":            {pointSheet, "point"},
		"a comma in both":            {commaSheet, "comma"},
		"not settled in either":      {"", ""},
		"no marker in conventions":   {"conventions: {}\n", ""},
		"only white space in a file": {"", "  "},
	} {
		t.Run(name, func(t *testing.T) {
			assert.NoError(t, markerFile(c.file).CheckMarker(sheetArtifact(t, c.sheet)))
		})
	}
}
