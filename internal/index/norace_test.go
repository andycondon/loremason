//go:build !race

package index

// slowdown is how many seconds the timed test allows each step. A shared
// CI runner can be several times slower than a laptop.
const slowdown = 5
