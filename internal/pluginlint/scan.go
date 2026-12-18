package pluginlint

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// ReadScan reads the Markdown files the profile names to scan, each as a Doc
// of the code-span references in it. Each entry of the profile's Scan is
// cleaned with path.Clean. An entry that, cleaned, isn't a valid fs path
// (absolute, or leaving the repo) is an error, as is one with a segment other
// than ** that isn't a valid glob.
//
// An entry with no wildcard (none of * ? [ \ in any segment) is a path: it
// names the file at exactly that path, in its exact case, hidden folders
// included, or nothing. Any other entry is a glob, such as docs/**/*.md: its
// leading segments with no wildcard are its base folder (the root when
// there are none), and it matches each regular file below the base whose
// whole path matches it. A segment ** matches any number of folders, none
// included; any other segment matches one name as path.Match does. A glob
// doesn't enter a folder below its base whose name starts with a dot, and
// skips a link to nothing or to a folder. An entry that matches nothing adds
// nothing.
//
// The files of all entries are read once each, in path order. A file that is
// a shipped skill's or agent's is left out, since Load reads its body. A file
// is read whole: its own frontmatter, if any, is not stripped, and its first
// line is line 1. A nil profile, or one with no Scan, gives nil.
func ReadScan(fsys fs.FS, repo *Repo, profile *Profile) ([]Doc, error) {
	if profile == nil || len(profile.Scan) == 0 {
		return nil, nil
	}
	shipped := map[string]bool{}
	for _, p := range repo.Plugins {
		for _, it := range p.Skills {
			shipped[it.Path] = true
		}
		for _, it := range p.Agents {
			shipped[it.Path] = true
		}
	}
	var paths []string
	for _, entry := range profile.Scan {
		files, err := expand(fsys, entry)
		if err != nil {
			return nil, err
		}
		paths = append(paths, files...)
	}
	slices.Sort(paths)
	paths = slices.Compact(paths)
	var docs []Doc
	for _, p := range paths {
		if shipped[p] {
			continue
		}
		raw, err := fs.ReadFile(fsys, p)
		if err != nil {
			return nil, err
		}
		docs = append(docs, Doc{Path: p, Spans: readSpans(p, raw, 1)})
	}
	return docs, nil
}

// expand is the files one scan entry names, as ReadScan describes.
func expand(fsys fs.FS, entry string) ([]string, error) {
	clean := path.Clean(entry)
	if !fs.ValidPath(clean) {
		return nil, fmt.Errorf("%s: the scan entry %q is outside the repo", ProfilePath, entry)
	}
	segs := strings.Split(clean, "/")
	wild := false
	for _, seg := range segs {
		if seg == "**" {
			wild = true
			continue
		}
		if _, err := path.Match(seg, ""); err != nil {
			return nil, fmt.Errorf("%s: the scan entry %q isn't a valid glob", ProfilePath, entry)
		}
		if hasWildcard(seg) {
			wild = true
		}
	}
	if !wild {
		ok, err := fileExact(fsys, ".", clean)
		if err != nil || !ok {
			return nil, err
		}
		return []string{clean}, nil
	}
	n := 0
	for n < len(segs) && !hasWildcard(segs[n]) {
		n++
	}
	base := "."
	if n > 0 {
		base = strings.Join(segs[:n], "/")
		fi, err := statExact(fsys, ".", base)
		if errors.Is(err, fs.ErrNotExist) || (err == nil && !fi.IsDir()) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
	}
	var out []string
	err := fs.WalkDir(fsys, base, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != base && strings.HasPrefix(d.Name(), ".") {
				return fs.SkipDir
			}
			return nil
		}
		if !matchSegs(segs, strings.Split(p, "/")) {
			return nil
		}
		fi, err := fs.Stat(fsys, p)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if fi.Mode().IsRegular() {
			out = append(out, p)
		}
		return nil
	})
	return out, err
}

// hasWildcard reports whether the path segment seg holds a glob wildcard.
func hasWildcard(seg string) bool { return strings.ContainsAny(seg, "*?[\\") }

// matchSegs reports whether the path segments name match the glob segments
// pat: ** matches any number of segments, none included; any other segment
// matches one, as path.Match does.
func matchSegs(pat, name []string) bool {
	if len(pat) == 0 {
		return len(name) == 0
	}
	if pat[0] == "**" {
		for i := 0; i <= len(name); i++ {
			if matchSegs(pat[1:], name[i:]) {
				return true
			}
		}
		return false
	}
	if len(name) == 0 {
		return false
	}
	ok, _ := path.Match(pat[0], name[0])
	return ok && matchSegs(pat[1:], name[1:])
}
