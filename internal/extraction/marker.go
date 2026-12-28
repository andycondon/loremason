package extraction

import (
	"fmt"
	"slices"

	"github.com/andycondon/loremason/internal/graph"
)

// CheckMarker reports whether the file's decimal marker is the one on sheet,
// the datasheet's artifact. A marker that is empty in the file, or that the
// artifact doesn't record, is not settled; not settled in both is the same. A
// difference is an error that gives both. It doesn't say which is right: that
// takes the sheet. A marker in the file that is neither point nor comma is for
// Check to report, so it returns nil for one.
func (f *File) CheckMarker(sheet *graph.Node) error {
	v, _ := sheet.Fields.Get("conventions")
	conventions, _ := v.Map()
	inFile, onSheet := f.Datasheet.DecimalMarker, conventions.Text("decimal_marker")
	if blank(inFile) {
		inFile = ""
	}
	if inFile == onSheet || inFile != "" && !slices.Contains(decimalMarkers, inFile) {
		return nil
	}
	say := func(marker string) string {
		if marker == "" {
			return "not settled"
		}
		return "a decimal " + marker
	}
	return fmt.Errorf("datasheet.decimal_marker: the decimal marker differs: in the file it is %s, "+
		"and on the datasheet's artifact %s it is %s", say(inFile), sheet.ID, say(onSheet))
}
