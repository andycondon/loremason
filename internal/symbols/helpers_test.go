package symbols

import "strings"

const symF = `{"name": "example.com/p.F", "kind": "func", "signature": "func F(x int) error", "source_hash": "sha256:aa11", "callers": ["example.com/p.G"]}`
const symG = `{"name": "example.com/p.G", "kind": "func", "signature": "func G()", "source_hash": "sha256:bb22", "callers": []}`

// table lays out one symbol per line: the first symbol is on line 5.
func table(symbols ...string) string {
	return "{\n  \"format\": \"loremason-symbols/1\",\n  \"language\": \"go\",\n  \"symbols\": [\n    " +
		strings.Join(symbols, ",\n    ") + "\n  ]\n}\n"
}
