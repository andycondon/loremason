// Package mdlink writes records and files as Markdown links. The initiative
// pages and mason's --links output both use it, so a title or a path is
// escaped one way everywhere.
package mdlink

import (
	"net/url"
	"path/filepath"
	"strings"
)

// Text makes s safe to use as Markdown link text or a heading.
func Text(s string) string {
	var b strings.Builder
	for _, r := range s {
		if strings.ContainsRune("\\`*_[]<>!|~&", r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// Path writes a slash-separated path as a link target, with each segment
// escaped as a URL path segment, so a space, a bracket, a parenthesis or a %
// in a name can't end or change the link.
func Path(p string) string {
	segs := strings.Split(p, "/")
	for i, s := range segs {
		segs[i] = url.PathEscape(s)
	}
	return strings.Join(segs, "/")
}

// Rel returns file as a link target relative to the folder dir (both written
// with forward slashes), escaped as Path does.
func Rel(dir, file string) string {
	rel, err := filepath.Rel(filepath.FromSlash(dir), filepath.FromSlash(file))
	if err != nil {
		rel = file
	}
	return Path(filepath.ToSlash(rel))
}

// FileURL is the file: address of an absolute path, escaped as Path does.
func FileURL(abs string) string {
	p := filepath.ToSlash(abs)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p // a Windows drive: C:/x becomes /C:/x
	}
	return "file://" + Path(p)
}
