package pluginlint

import (
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/andycondon/loremason/internal/record"
)

// ReadScan reads the Markdown files the profile names to scan, each as a Doc
// of the code-span references in its body, and returns the entries that
// matched no file, in the profile's order. LoadProfile has already refused an
// entry that leaves the repo or isn't a valid glob, so each entry here is
// cleaned with path.Clean and valid.
//
// An entry with no wildcard (none of * ? [ \ in any segment) is a path: it
// names the file at exactly that path, in its exact case, hidden folders
// included, or nothing. Any other entry is a glob, such as docs/**/*.md: its
// leading segments with no wildcard are its base folder (the root when
// there are none), and it matches each regular file below the base whose
// whole path matches it. A segment ** matches any number of folders, none
// included; any other segment matches one name as path.Match does. A glob
// doesn't enter a folder below its base whose name starts with a dot, and
// skips a link to nothing or to a folder.
//
// The files of all entries are read once each, in path order. A file that is
// a shipped skill's or agent's is left out, since Load reads its description and body. A
// file's body is what follows its frontmatter (record.Split), or the whole
// file when it has none: a leading --- block is skipped only when it parses
// as a YAML mapping, and otherwise the file is read from line 1. Lines are
// counted from the file's first. A nil profile, or one with no
// Scan, gives nil.
func ReadScan(fsys fs.FS, repo *Repo, profile *Profile) ([]Doc, []ScanEntry, error) {
	if profile == nil || len(profile.Scan) == 0 {
		return nil, nil, nil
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
	var unmatched []ScanEntry
	for _, entry := range profile.Scan {
		files, err := expand(fsys, entry.Path)
		if err != nil {
			return nil, nil, err
		}
		if len(files) == 0 {
			unmatched = append(unmatched, entry)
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
			return nil, nil, err
		}
		body, bodyLine := raw, 1
		if header, b, l, ok := record.Split(raw); ok {
			// Only real frontmatter is skipped: a leading --- that opens a
			// thematic break leaves its text to be read. A mapping with
			// fields a record can't hold, such as a key written twice, is
			// still frontmatter.
			if m, _, errs := record.ParseDocument(header); len(errs) == 0 || len(m.Fields()) > 0 {
				body, bodyLine = b, l
			}
		}
		docs = append(docs, Doc{Path: p, Spans: readSpans(p, body, bodyLine)})
	}
	return docs, unmatched, nil
}

// expand is the files one valid scan entry names, as ReadScan describes.
func expand(fsys fs.FS, entry string) ([]string, error) {
	clean := path.Clean(entry)
	segs := strings.Split(clean, "/")
	wild := false
	for _, seg := range segs {
		if seg == "**" || hasWildcard(seg) {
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
		if errors.Is(unfollowed(err, d.Type()&fs.ModeSymlink != 0), errUnfollowedLink) {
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
