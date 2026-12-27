package circuit

// Drawing is a board's KiCad drawing, as KiCad reads it: which parts it has,
// what each says about itself and which of their pins share a net. It has no
// net names, on purpose: nets are compared by their pins. Package kicad reads
// it.
type Drawing struct {
	Parts []DrawnPart
	Nets  [][]DrawnPin // every drawn pin; one that nothing is wired to is alone on its net
}

// DrawnPart is one part of the drawing. A field other than Ref is "" when the
// drawing gives nothing.
type DrawnPart struct {
	Ref        string // the part's reference
	PartNumber string // the part's MPN field, never its value
	Footprint  string // as KiCad writes it, library included
	Datasheet  string // the datasheet link
	Value      string // as written in KiCad, without the space around it
}

// DrawnPin is one pin of the drawing.
type DrawnPin struct {
	Part   string // the part's reference
	Number string // the pin's number, as KiCad has it
}
