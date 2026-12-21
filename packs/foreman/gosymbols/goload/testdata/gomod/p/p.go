// Package p is the module the go toolset's tests read.
package p

// Run adds n to itself through step.
func Run(n int) int {
	return step(n, n)
}

func step(a, b int) int {
	return a + b
}
