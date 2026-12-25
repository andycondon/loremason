// Package claims holds the claims of a docs page and the lines that prove them,
// for foreman docs save, finds the claims that may no longer hold, for foreman
// docs due, and records each recheck of them, for foreman docs rechecked. It
// needs no loremason workspace. Departs from the testing method's disk-row
// adapter rule: Write and AddRecheck write the disk directly, without a port,
// because writing a claims file and the record of rechecks is all the package
// does to the disk.
package claims

// Saved is what a claims file holds: one page's claims.
type Saved struct {
	Page   string  `yaml:"page"` // the page, relative to the repo's top level, with slashes
	Claims []Claim `yaml:"claims"`
}

// Claim is one thing a page says, with what proves it.
type Claim struct {
	Text   string  `yaml:"text"` // the sentence as the page writes it, Markdown included
	Basis  Basis   `yaml:"basis"`
	Proofs []Proof `yaml:"proofs"`
}

// Basis is how strong a claim's proof is.
type Basis string

const (
	// Enforced is the basis of a claim that code makes so.
	Enforced Basis = "enforced"
	// Told is the basis of a claim that an agent's instructions say.
	Told Basis = "told"
	// Observed is the basis of a claim that somebody saw in a real run.
	Observed Basis = "observed"
)

// Proof is what makes a claim true: some lines of a file, or the whole of it.
type Proof struct {
	File  string `yaml:"file"`
	Name  string `yaml:"name,omitempty"`  // the function, type or heading around the lines
	Lines string `yaml:"lines,omitempty"` // the exact lines; empty means the whole file
	// Copies is how many places in the file have these lines under this name,
	// when there is more than one.
	Copies int    `yaml:"copies,omitempty"`
	Hash   string `yaml:"hash,omitempty"` // the file's hash, when the proof is the whole file
}
