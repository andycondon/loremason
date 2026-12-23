package check

// acks warns about an `acked` on a link that no longer follows an outside
// source. The warning names mason sync, which drops it.
func (c *checker) acks() {
	for _, e := range c.g.Edges {
		if !e.State.Acked.IsZero() && !e.Watches() {
			c.ds.Warnf(e.At.Pos, "`acked` on %s records nothing: it doesn't follow %s's outside source; run mason sync to drop it", e.Item.Path, e.To)
		}
	}
}
