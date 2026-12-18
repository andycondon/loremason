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
// each folder the marketplace names, and the skills and agents in each plugin
// folder. It also finds every plugin folder outside hidden folders. It returns ErrNoMarketplace when fsys has no marketplace.json, and
// an error when marketplace.json, or the plugin.json of a listed folder, isn't
// JSON it can read, or a folder can't be read. What is wrong in what it read
// is left to the checks.
func Load(fsys fs.FS) (*Repo, error) {
	raw, err := fs.ReadFile(fsys, MarketplacePath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNoMarketplace
	}
	if err != nil {
		return nil, err
	}
	entries, err := readMarketplace(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", MarketplacePath, err)
	}
	r := &Repo{Marketplace: Marketplace{Path: MarketplacePath, Entries: entries}}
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

// readMarketplace reads the entries of a marketplace.json. Fields it does not
// use are ignored.
func readMarketplace(raw []byte) ([]Entry, error) {
	var m struct {
		Plugins []struct {
			Name   string          `json:"name"`
			Source json.RawMessage `json:"source"`
		} `json:"plugins"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	lines, err := entryLines(raw)
	if err != nil {
		return nil, err
	}
	if len(lines) != len(m.Plugins) {
		return nil, fmt.Errorf("placed %d of %d plugin entries", len(lines), len(m.Plugins))
	}
	entries := make([]Entry, len(m.Plugins))
	for i, el := range m.Plugins {
		entries[i] = Entry{Name: el.Name, Source: readSource(el.Source), Line: lines[i]}
	}
	return entries, nil
}

// entryLines returns the line each element of the top-level "plugins" array
// starts on. The last "plugins" key wins, as it does for json.Unmarshal.
func entryLines(raw []byte) ([]int, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if _, err := dec.Token(); err != nil { // the opening {
		return nil, err
	}
	var lines []int
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return nil, err
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, err
		}
		if key != "plugins" || len(value) == 0 || value[0] != '[' {
			continue
		}
		start := int(dec.InputOffset()) - len(value)
		lines = nil
		sub := json.NewDecoder(bytes.NewReader(value))
		if _, err := sub.Token(); err != nil {
			return nil, err
		}
		for sub.More() {
			off := int(sub.InputOffset())
			for off < len(value) && strings.IndexByte(" \t\r\n,", value[off]) >= 0 {
				off++
			}
			lines = append(lines, lineAt(raw, start+off))
			var skip json.RawMessage
			if err := sub.Decode(&skip); err != nil {
				return nil, err
			}
		}
	}
	return lines, nil
}

// lineAt is the 1-based line of the byte at off.
func lineAt(raw []byte, off int) int { return 1 + bytes.Count(raw[:off], []byte("\n")) }

// readSource reads an entry's source as marketplace.json wrote it.
func readSource(raw json.RawMessage) Source {
	if len(raw) == 0 {
		return Source{}
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		src := Source{Written: s}
		if strings.HasPrefix(s, "./") {
			if c := path.Clean(s); c != ".." && !strings.HasPrefix(c, "../") {
				src.Dir = c
			}
		}
		return src
	}
	var b bytes.Buffer
	if json.Compact(&b, raw) == nil {
		return Source{Written: b.String()}
	}
	return Source{Written: string(raw)}
}

// readManifest reads the plugin.json in dir. It returns nil when dir holds none.
func readManifest(fsys fs.FS, dir string) (*Manifest, error) {
	p := path.Join(dir, ManifestPath)
	if _, err := fs.Stat(fsys, p); err != nil {
		return nil, nil
	}
	raw, err := fs.ReadFile(fsys, p)
	if err != nil {
		return nil, err
	}
	var pj struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(raw, &pj); err != nil {
		return nil, fmt.Errorf("%s: %w", p, err)
	}
	return &Manifest{Path: p, Name: pj.Name}, nil
}

// readPlugin lists the skills and agents in the plugin folder dir.
func readPlugin(fsys fs.FS, name, dir string) (*Plugin, error) {
	p := &Plugin{Name: name, Dir: dir}
	es, err := fs.ReadDir(fsys, path.Join(dir, "skills"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for _, e := range es {
		if !e.IsDir() {
			continue
		}
		sp := path.Join(dir, "skills", e.Name(), "SKILL.md")
		if fi, err := fs.Stat(fsys, sp); err == nil && !fi.IsDir() {
			p.Skills = append(p.Skills, Item{Name: e.Name(), Path: sp})
		}
	}
	es, err = fs.ReadDir(fsys, path.Join(dir, "agents"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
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
		if fi, err := fs.Stat(fsys, path.Join(p, ManifestPath)); err == nil && !fi.IsDir() {
			dirs = append(dirs, p)
		}
		return nil
	})
	slices.Sort(dirs)
	return dirs, err
}
