//go:build race

package index

// slowdown is how many seconds the timed test allows each step, with the
// race detector on.
const slowdown = 10
