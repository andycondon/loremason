// Package q calls into p, so the table has a caller from another package.
package q

import "example.com/gomod/p"

// Main runs p.Run.
func Main() int {
	return p.Run(1)
}
