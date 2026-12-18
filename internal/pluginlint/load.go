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
// can't be read. What is wrong in what it read is left to the checks.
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
// names none when, cleaned, it leaves the repo.
func readSource(raw json.RawMessage, pluginRoot string) Source {
	if len(raw) == 0 {
		return Source{}
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		src := Source{Written: s}
		switch {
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
// a name in any case; this finds what it would on one that doesn't.
func statExact(fsys fs.FS, dir, rel string) (fs.FileInfo, error) {
	names := strings.Split(rel, "/")
	for i, name := range names {
		es, err := fs.ReadDir(fsys, dir)
		if err != nil {
			return nil, err
		}
		j := slices.IndexFunc(es, func(e fs.DirEntry) bool { return e.Name() == name })
		if j < 0 || (i < len(names)-1 && !es[j].IsDir()) {
			break
		}
		if i == len(names)-1 {
			return es[j].Info()
		}
		dir = path.Join(dir, name)
	}
	return nil, &fs.PathError{Op: "stat", Path: path.Join(dir, rel), Err: fs.ErrNotExist}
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

// readManifest reads the plugin.json in dir. It returns nil when dir holds none.
func readManifest(fsys fs.FS, dir string) (*Manifest, error) {
	p := path.Join(dir, ManifestPath)
	if fi, err := statExact(fsys, ".", p); err != nil || fi.IsDir() {
		return nil, nil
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
		if !e.IsDir() {
			continue
		}
		sp := path.Join(dir, "skills", e.Name(), "SKILL.md")
		if fi, err := statExact(fsys, path.Join(dir, "skills", e.Name()), "SKILL.md"); err == nil && !fi.IsDir() {
			p.Skills = append(p.Skills, Item{Name: e.Name(), Path: sp})
		}
	}
	es, err = readDirExact(fsys, dir, "agents")
	if err != nil {
		return nil, err
	}
	for _, e := range es {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		n := strings.TrimSuffix(e.Name(), ".md")
		if n == "" {
			continue
		}
		p.Agents = append(p.Agents, Item{Name: n, Path: path.Join(dir, "agents", e.Name())})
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
		if fi, err := statExact(fsys, p, ManifestPath); err == nil && !fi.IsDir() {
			dirs = append(dirs, p)
		}
		return nil
	})
	slices.Sort(dirs)
	return dirs, err
}
