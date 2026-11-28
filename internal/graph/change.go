package graph

import "github.com/andycondon/loremason/internal/record"

// Change is what a re-check of a link needs to judge: how its target moved
// since the pin, and why the link is a concern.
type Change struct {
	Concerns  Concern
	From, To  int                   // the pinned revision and the target's current one; both 0 when the link isn't pinned
	Between   []Revision            // the target's revisions after From, up to To, oldest first
	Before    map[string]record.Out // the target's meaning fields at From, when its type keeps them inline and From < To
	After     map[string]record.Out // the target's meaning fields now (Node.Wording)
	Commit    string                // for a long record, the commit holding From's text, when From < To
	DoubtedBy []*Node               // when Concerns has Doubted: the target's DoubtedBy
}

// Change describes how the link's target has moved since the link was pinned,
// and why the link is a concern (see Concerns).
func (e *Edge) Change() Change {
	ch := Change{Concerns: e.Concerns()}
	if e.Target == nil {
		return ch
	}
	ch.After = e.Target.Wording()
	if ch.Concerns.Has(Doubted) {
		ch.DoubtedBy = e.Target.DoubtedBy()
	}
	cur := e.Target.Current()
	if e.Pin == nil || cur == nil {
		return ch
	}
	ch.From, ch.To = e.Pin.Rev, cur.Rev
	if ch.From >= ch.To {
		return ch
	}
	for _, r := range e.Target.Revisions {
		if r.Rev > ch.From && r.Rev <= ch.To {
			ch.Between = append(ch.Between, r)
		}
	}
	if old := e.Target.Revision(ch.From); old != nil {
		if e.Target.KeepsWordingInline() {
			ch.Before = old.Kept
		} else {
			ch.Commit = old.Commit
		}
	}
	return ch
}
