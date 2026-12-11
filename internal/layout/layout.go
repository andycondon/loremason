package layout

import "strings"

// packOf returns the pack a module folder belongs to (packs/<name> and below),
// or "" when it is in none. By whole path segments.
func packOf(pkg string) string {
	rest, ok := strings.CutPrefix(pkg, "packs/")
	if !ok || rest == "" {
		return ""
	}
	name, _, _ := strings.Cut(rest, "/")
	return name
}

// packTestSupport reports whether pkg is pack p's test-support package,
// packs/<p>/<p>test (and below).
func packTestSupport(pkg string) bool {
	p := packOf(pkg)
	if p == "" {
		return false
	}
	root := "packs/" + p + "/" + p + "test"
	return pkg == root || strings.HasPrefix(pkg, root+"/")
}

// TestSupport reports whether pkg (module-relative) is test support:
// internal/testws and below (testws/coretypes included),
// packs/foreman/issuecache/cachetest, or packTestSupport. The one place the
// pattern is named; coreParseCalls and cmd/mason's environment test
// both use it.
func TestSupport(pkg string) bool {
	for _, r := range []string{"internal/testws", "packs/foreman/issuecache/cachetest"} {
		if pkg == r || strings.HasPrefix(pkg, r+"/") {
			return true
		}
	}
	return packTestSupport(pkg)
}
