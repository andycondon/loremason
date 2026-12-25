package symbols

// Span is a named place in one file, such as a function or a section, and the
// lines it takes up, counted from 1, First and Last both included.
type Span struct {
	Name        string
	First, Last int
}

// Around returns the name of the smallest span that holds all the lines from
// first to last. When two are equally small, it is the one listed first. It is
// "" when no span holds them all.
func Around(spans []Span, first, last int) string {
	var best *Span
	for i, s := range spans {
		if s.First > first || s.Last < last {
			continue
		}
		if best == nil || s.Last-s.First < best.Last-best.First {
			best = &spans[i]
		}
	}
	if best == nil {
		return ""
	}
	return best.Name
}
