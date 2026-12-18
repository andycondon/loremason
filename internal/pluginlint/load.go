package pluginlint

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"syscall"
)

const (
	// MarketplacePath is where a repo's plugin marketplace is, relative to its root.
	MarketplacePath = ".claude-plugin/marketplace.json"
	// ManifestPath is where a plugin folder holds its manifest, relative to the folder.
	ManifestPath = ".claude-plugin/plugin.json"
)

// ErrNoMarketplace is Load's error for a folder with no marketplace.json.
var ErrNoMarketplace = errors.New("found no " + MarketplacePath)

// Load reads the repo at the root of fsys: its marketplace, the manifest of
// each folder the marketplace names, and the skills and agents of each
// listed folder that holds a plugin.json (Repo.Plugins). It also finds every
// plugin folder outside hidden folders, listed or not (Repo.Folders). Names
// of files and folders, and JSON keys, match only in their exact case, so
// what it reads is the same on every platform. It returns ErrNoMarketplace
// when fsys has no marketplace.json, and an error when marketplace.json, or
// the plugin.json of a listed folder, isn't JSON it can read, or a folder
// can't be read. It follows symlinks that stay inside the repo; a listed
// entry whose source is reached through a link that is absolute, leaves the
// repo or loops names no folder (resolveLinks), and a symlink anywhere that
// can't be followed counts as nothing there. It reads each listed plugin's
// skill and agent files for the references they hold (readItem), and returns
// an error when one can't be read. What is wrong in what it read is left to
// the checks.
func Load(fsys fs.FS) (*Repo, error) {
	raw, err := fs.ReadFile(fsys, MarketplacePath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNoMarketplace
	}
	if err != nil {
		return nil, err
	}
	mp, err := readMarketplace(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", MarketplacePath, err)
	}
	r := &Repo{Marketplace: mp}
	r.Folders, err = pluginFolders(fsys)
	if err != nil {
		return nil, err
	}
	for i := range r.Marketplace.Entries {
		e := &r.Marketplace.Entries[i]
		if !e.Source.IsPath() {
			continue
		}
		folder, ok := resolveLinks(fsys, e.Source.Dir)
		if !ok {
			continue
		}
		e.Folder = folder
		m, err := readManifest(fsys, e.Source.Dir)
		if err != nil {
			return nil, err
		}
		e.Manifest = m
		if m == nil {
			continue
		}
		p, err := readPlugin(fsys, e.Name, e.Source.Dir)
		if err != nil {
			return nil, err
		}
		r.Plugins = append(r.Plugins, p)
	}
	return r, nil
}

// member is one member of a JSON object: its value, and where the value
// starts in the text the object was read from.
type member struct {
	value json.RawMessage
	off   int // the byte offset of value in the text, counted from the object's start plus base
}

// members reads the JSON object raw, which starts at byte base of the text it
// came from, into its members by their exact key; a later key replaces an
// earlier one, as in json.Unmarshal. Unlike json.Unmarshal into a struct, a
// key differing only in case is a different key, as it is to Claude Code.
func members(raw []byte, base int) (map[string]member, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if tok != json.Delim('{') {
		return nil, errors.New("isn't a JSON object")
	}
	out := map[string]member{}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return nil, err
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, err
		}
		out[key.(string)] = member{value: value, off: base + int(dec.InputOffset()) - len(value)}
	}
	if _, err := dec.Token(); err != nil { // the closing }
		return nil, err
	}
	return out, nil
}

// elements returns the offset, from the array's start plus base, of each
// element of the JSON array raw, with its value.
func elements(raw []byte, base int) ([]member, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if _, err := dec.Token(); err != nil { // the opening [
		return nil, err
	}
	var out []member
	for dec.More() {
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, err
		}
		out = append(out, member{value: value, off: base + int(dec.InputOffset()) - len(value)})
	}
	return out, nil
}

// isNull reports whether a JSON value is null.
func isNull(v json.RawMessage) bool { return string(v) == "null" }

// stringMember reads the string member key of m, "" when it is missing or
// null, and an error naming key when it is another kind of value.
func stringMember(m map[string]member, key string) (string, error) {
	v, ok := m[key]
	if !ok || isNull(v.value) {
		return "", nil
	}
	var s string
	if err := json.Unmarshal(v.value, &s); err != nil {
		return "", fmt.Errorf("%s isn't a string", key)
	}
	return s, nil
}

// readMarketplace reads a marketplace.json: its metadata.pluginRoot and its
// plugins array, each entry placed at the line it starts on. Keys match only
// in their exact case, and the last of two equal keys counts. Fields it does
// not use are ignored.
func readMarketplace(raw []byte) (Marketplace, error) {
	mp := Marketplace{Path: MarketplacePath}
	top, err := members(raw, 0)
	if err != nil {
		return mp, err
	}
	if md, ok := top["metadata"]; ok && len(md.value) > 0 && md.value[0] == '{' {
		mm, err := members(md.value, md.off)
		if err != nil {
			return mp, err
		}
		if mp.PluginRoot, err = stringMember(mm, "pluginRoot"); err != nil {
			return mp, fmt.Errorf("metadata.%w", err)
		}
	}
	pl, ok := top["plugins"]
	if !ok || isNull(pl.value) {
		return mp, nil
	}
	if pl.value[0] != '[' {
		return mp, errors.New("plugins isn't an array")
	}
	els, err := elements(pl.value, pl.off)
	if err != nil {
		return mp, err
	}
	for i, el := range els {
		line := lineAt(raw, el.off)
		em, err := members(el.value, el.off)
		if err != nil {
			return mp, fmt.Errorf("plugins entry %d, line %d: %w", i, line, err)
		}
		name, err := stringMember(em, "name")
		if err != nil {
			return mp, fmt.Errorf("plugins entry %d, line %d: %w", i, line, err)
		}
		mp.Entries = append(mp.Entries, Entry{Name: name, Source: readSource(em["source"].value, mp.PluginRoot), Line: line})
	}
	return mp, nil
}

// lineAt is the 1-based line of the byte at off.
func lineAt(raw []byte, off int) int { return 1 + bytes.Count(raw[:off], []byte("\n")) }

// readSource reads an entry's source as marketplace.json wrote it. A string
// starting ./ names a folder from the repo's root; another string that isn't
// absolute names one under pluginRoot, when the marketplace sets it. Either
// names none when, cleaned, it leaves the repo, and a source with a ".."
// segment names none, as Claude Code refuses it.
func readSource(raw json.RawMessage, pluginRoot string) Source {
	if len(raw) == 0 {
		return Source{}
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		src := Source{Written: s}
		switch {
		case slices.Contains(strings.Split(s, "/"), ".."): // names no folder
		case strings.HasPrefix(s, "./"):
			src.Dir = inRepo(s)
		case pluginRoot != "" && s != "" && !strings.HasPrefix(s, "/"):
			src.Dir = inRepo(path.Join(pluginRoot, s))
		}
		return src
	}
	var b bytes.Buffer
	if json.Compact(&b, raw) == nil {
		return Source{Written: b.String()}
	}
	return Source{Written: string(raw)}
}

// inRepo is p cleaned, or "" when, cleaned, it leaves the repo's root.
func inRepo(p string) string {
	c := path.Clean(p)
	if c == ".." || strings.HasPrefix(c, "../") || strings.HasPrefix(c, "/") {
		return ""
	}
	return c
}

// statExact is fs.Stat of path.Join(dir, rel), dir a folder of fsys named
// in its exact case, except that each name in rel must match a directory
// entry in its exact case. On a file system that ignores case, fs.Stat finds
// a name in any case; this finds what it would on one that doesn't. Like
// fs.Stat it follows symlinks. It returns an error satisfying
// fs.ErrNotExist when nothing of that exact name is there, a symlink on the
// way that can't be followed (to nothing, or looping) included, and any
// other error when a folder on the way can't be read.
func statExact(fsys fs.FS, dir, rel string) (fs.FileInfo, error) {
	whole := path.Join(dir, rel)
	cur := dir
	link := false // whether cur was found in its folder as a symlink
	for _, name := range strings.Split(rel, "/") {
		fi, err := fs.Stat(fsys, cur)
		if err != nil {
			return nil, statError(whole, unfollowed(err, link))
		}
		if !fi.IsDir() {
			return nil, statError(whole, fs.ErrNotExist)
		}
		es, err := fs.ReadDir(fsys, cur)
		if err != nil {
			return nil, statError(cur, err)
		}
		i := slices.IndexFunc(es, func(e fs.DirEntry) bool { return e.Name() == name })
		if i < 0 {
			return nil, statError(whole, fs.ErrNotExist)
		}
		link = es[i].Type()&fs.ModeSymlink != 0
		cur = path.Join(cur, name)
	}
	fi, err := fs.Stat(fsys, cur)
	if err != nil {
		return nil, statError(whole, unfollowed(err, link))
	}
	return fi, nil
}

// errUnfollowedLink is the error for a symlink that leads to no file, loops,
// or runs through a file: it counts as nothing being there, so it satisfies
// errors.Is(err, fs.ErrNotExist).
var errUnfollowedLink = fmt.Errorf("a symlink that can't be followed: %w", fs.ErrNotExist)

// unfollowed is err, an error from fs.Stat, or errUnfollowedLink when the
// path stat followed ends in a symlink (link true) and err says it leads to
// no file, loops, or runs through a file: such a link counts as nothing
// being there. Any other error, such as permission denied, stays as it is.
func unfollowed(err error, link bool) error {
	if link && (errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ELOOP) || errors.Is(err, syscall.ENOTDIR)) {
		return errUnfollowedLink
	}
	return err
}

// statError is err as an error naming p, unless it already names a path.
func statError(p string, err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return err
	}
	return &fs.PathError{Op: "stat", Path: p, Err: err}
}

// readDirExact is fs.ReadDir of path.Join(dir, name), dir a folder named in
// its exact case, and nil when dir holds no folder of exactly that name.
func readDirExact(fsys fs.FS, dir, name string) ([]fs.DirEntry, error) {
	fi, err := statExact(fsys, dir, name)
	if errors.Is(err, fs.ErrNotExist) || (err == nil && !fi.IsDir()) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return fs.ReadDir(fsys, path.Join(dir, name))
}

// isDir reports whether e, an entry of the folder dir, is a folder, as
// following a symlink shows it; a symlink that leads to no file, loops, or runs
// through a file is none, and any other error following it is returned.
func isDir(fsys fs.FS, dir string, e fs.DirEntry) (bool, error) {
	if e.Type()&fs.ModeSymlink == 0 {
		return e.IsDir(), nil
	}
	fi, err := fs.Stat(fsys, path.Join(dir, e.Name()))
	if err = unfollowed(err, true); errors.Is(err, errUnfollowedLink) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return fi.IsDir(), nil
}

// fileExact reports whether dir holds a file, not a folder, named rel in its
// exact case, and an error when one can't be told.
func fileExact(fsys fs.FS, dir, rel string) (bool, error) {
	fi, err := statExact(fsys, dir, rel)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return !fi.IsDir(), nil
}

// resolveLinks is dir with each symlink in it followed, relative to the
// repo's root, and true; or false when a link on the way is absolute, leaves
// the repo, or loops, since such a link isn't followed. A file system that
// doesn't report links has none.
func resolveLinks(fsys fs.FS, dir string) (string, bool) {
	cur := dir
	for range 40 {
		parts := strings.Split(cur, "/")
		moved := false
		for i := range parts {
			prefix := path.Join(parts[:i+1]...)
			target, err := fs.ReadLink(fsys, prefix)
			if err != nil {
				continue
			}
			if path.IsAbs(target) {
				return "", false
			}
			next := path.Join(append([]string{path.Dir(prefix), target}, parts[i+1:]...)...)
			if next == ".." || strings.HasPrefix(next, "../") {
				return "", false
			}
			cur, moved = next, true
			break
		}
		if !moved {
			return cur, true
		}
	}
	return "", false
}

// readManifest reads the plugin.json in dir. It returns nil when dir holds none.
func readManifest(fsys fs.FS, dir string) (*Manifest, error) {
	p := path.Join(dir, ManifestPath)
	if ok, err := fileExact(fsys, ".", p); err != nil || !ok {
		return nil, err
	}
	raw, err := fs.ReadFile(fsys, p)
	if err != nil {
		return nil, err
	}
	pj, err := members(raw, 0)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", p, err)
	}
	name, err := stringMember(pj, "name")
	if err != nil {
		return nil, fmt.Errorf("%s: %w", p, err)
	}
	return &Manifest{Path: p, Name: name}, nil
}

// readPlugin lists the skills and agents in the plugin folder dir, named in
// its exact case.
func readPlugin(fsys fs.FS, name, dir string) (*Plugin, error) {
	p := &Plugin{Name: name, Dir: dir}
	es, err := readDirExact(fsys, dir, "skills")
	if err != nil {
		return nil, err
	}
	for _, e := range es {
		isFolder, err := isDir(fsys, path.Join(dir, "skills"), e)
		if err != nil {
			return nil, err
		}
		if !isFolder {
			continue
		}
		folder := path.Join(dir, "skills", e.Name())
		ok, err := fileExact(fsys, folder, "SKILL.md")
		if err != nil {
			return nil, err
		}
		if ok {
			it := Item{Name: e.Name(), Path: path.Join(folder, "SKILL.md")}
			if err := readItem(fsys, &it, true); err != nil {
				return nil, err
			}
			p.Skills = append(p.Skills, it)
		}
	}
	es, err = readDirExact(fsys, dir, "agents")
	if err != nil {
		return nil, err
	}
	for _, e := range es {
		if !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		ok, err := fileExact(fsys, path.Join(dir, "agents"), e.Name())
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		n := strings.TrimSuffix(e.Name(), ".md")
		if n == "" {
			continue
		}
		it := Item{Name: n, Path: path.Join(dir, "agents", e.Name())}
		if err := readItem(fsys, &it, false); err != nil {
			return nil, err
		}
		p.Agents = append(p.Agents, it)
	}
	return p, nil
}

// pluginFolders returns every folder of fsys, outside hidden folders, that holds ManifestPath, sorted.
func pluginFolders(fsys fs.FS) ([]string, error) {
	var dirs []string
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		if p != "." && strings.HasPrefix(d.Name(), ".") {
			return fs.SkipDir
		}
		ok, err := fileExact(fsys, p, ManifestPath)
		if err != nil {
			return err
		}
		if ok {
			dirs = append(dirs, p)
		}
		return nil
	})
	slices.Sort(dirs)
	return dirs, err
}
