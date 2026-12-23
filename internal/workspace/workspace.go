// Package workspace finds or creates a loremason workspace and reads its configuration.
// Departs from the testing method's disk-row adapter rule: it reads and writes
// the workspace's config and lock files directly, without a port, because the
// workspace's files are the domain.
package workspace

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/andycondon/loremason/internal/graph"
	"go.yaml.in/yaml/v3"
)

// NotMarkedError is returned by Find when the override names a folder that
// isn't a workspace.
type NotMarkedError struct{ Path string }

func (e *NotMarkedError) Error() string {
	return fmt.Sprintf("%s, which has no %s folder", e.Path, marker)
}

const marker = ".loremason"

// The reasons Create refuses a folder.
var (
	ErrExists    = errors.New("already a workspace")    // the folder is a workspace
	ErrNested    = errors.New("inside the workspace")   // a folder above it is one
	ErrContains  = errors.New("contains the workspace") // a folder below it is one
	ErrNotFolder = errors.New("not a folder")           // a file is in the way
)

// Workspace is a folder with a .loremason marker.
type Workspace struct {
	Root   string
	Config Config
}

// Config is .loremason/config.yaml.
type Config struct {
	Version string        `yaml:"version"`          // the loremason version this workspace uses
	Allow   graph.Allowed `yaml:"allow,omitempty"`  // file name patterns allowed beside records; see graph.Allowed
	Review  string        `yaml:"review,omitempty"` // the command a person runs from the workspace root, with a record ID as its argument, to review that record
	Issues  IssuesConfig  `yaml:"issues,omitempty"` // how promoted tasks' issues are fetched; see IssuesConfig

	Products map[string]string       `yaml:"products,omitempty"` // each product's checkout folder, by product id; relative folders are from the workspace's main checkout
	Toolsets map[string][]ToolsetUse `yaml:"toolsets,omitempty"` // by product id, the toolsets that product's build uses; see ToolsetUse
}

// ToolsetUse is one toolset a product's build uses.
type ToolsetUse struct {
	Toolset  string            `yaml:"toolset"`            // the toolset's name, as foreman ships it
	Paths    []string          `yaml:"paths"`              // the folders or files it covers inside the product's checkout, slash-separated; . is the whole checkout
	Commands map[string]string `yaml:"commands,omitempty"` // by tool name, the command this product runs instead of the toolset's
	Fixers   []FixerUse        `yaml:"fixers,omitempty"`   // fixers this product runs besides the toolset's
	Skip     []string          `yaml:"skip,omitempty"`     // the toolset's tools this product's build doesn't run; only mutate can be skipped
	Measure  string            `yaml:"measure,omitempty"`  // the product's slow measurement, such as a mutation run, written for the whole checkout with ./...; `mason toolset` lists it, and ./<folder> in place of ./... narrows it to one package
}

// FixerUse is a fixer a product runs besides its toolset's.
type FixerUse struct {
	Name string `yaml:"name"` // the fixer's name
	Run  string `yaml:"run"`  // the command that runs it
}

// Product is where a product's checkout is, as the config says.
type Product struct {
	Folder string // absolute
	Given  string // as written in the config, for messages
}

// Products returns each configured product, its folder resolved from base
// (an absolute folder as written). base is the workspace's main checkout.
func (w *Workspace) Products(base string) map[string]Product {
	out := make(map[string]Product, len(w.Config.Products))
	for id, given := range w.Config.Products {
		folder := filepath.Clean(given)
		if !filepath.IsAbs(given) {
			folder = filepath.Join(base, given)
		}
		out[id] = Product{Folder: folder, Given: given}
	}
	return out
}

// checkProducts returns an error for the first product, by id, that has an
// id that isn't a graph.ProductID, an empty folder, a folder with spaces around it, or a folder starting with ~.
func checkProducts(products map[string]string) error {
	ids := make([]string, 0, len(products))
	for id := range products {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		given := products[id]
		folder := strings.TrimSpace(given)
		switch {
		case !graph.ProductID(id):
			return fmt.Errorf("products: %q isn't a product id; use %s", id, graph.ProductIDForm)
		case folder == "":
			return fmt.Errorf("products.%s is empty; give the product's checkout folder", id)
		case folder != given:
			return fmt.Errorf("products.%s has spaces around it; remove them", id)
		case strings.HasPrefix(folder, "~"):
			return fmt.Errorf("products.%s starts with ~; write an absolute folder, or one relative to the workspace's main checkout", id)
		}
	}
	return nil
}

// checkToolsets returns an error for the first fault, by product id and then
// entry, in the toolsets setting: a product not under products, an entry with
// no toolset or a padded name, a toolset listed twice for one product, missing paths, a path
// that isn't a clean relative path inside the checkout, an empty command, a
// blank or padded skip, a bad fixer, a blank slow measurement, one with no ./..., or a second one for
// the same product. Commands are checked in sorted name order so the same fault is
// named on every run.
func checkToolsets(toolsets map[string][]ToolsetUse, products map[string]string) error {
	for _, id := range slices.Sorted(maps.Keys(toolsets)) {
		if _, ok := products[id]; !ok {
			return fmt.Errorf("toolsets.%s: %s isn't under products; add its checkout folder there first", id, id)
		}
		seen := map[string]bool{}
		measureAt := -1
		for i, use := range toolsets[id] {
			if err := checkToolsetName(fmt.Sprintf("toolsets.%s[%d].toolset", id, i), use.Toolset, "name a toolset foreman ships"); err != nil {
				return err
			}
			if seen[use.Toolset] {
				return fmt.Errorf("toolsets.%s[%d]: %s is listed twice for %s; list it once, with every path it covers", id, i, use.Toolset, id)
			}
			seen[use.Toolset] = true
			if len(use.Paths) == 0 {
				return fmt.Errorf("toolsets.%s[%d].paths is empty; give the folders or files it covers, or . for the whole checkout", id, i)
			}
			for j, p := range use.Paths {
				if err := CheckRelPath(fmt.Sprintf("toolsets.%s[%d].paths[%d]", id, i, j), p); err != nil {
					return err
				}
			}
			for _, name := range slices.Sorted(maps.Keys(use.Commands)) {
				if err := checkToolsetName(fmt.Sprintf("toolsets.%s[%d].commands key %q", id, i, name), name, "name a tool of the toolset"); err != nil {
					return err
				}
				if strings.TrimSpace(use.Commands[name]) == "" {
					return fmt.Errorf("toolsets.%s[%d].commands.%s is empty; give the command, or remove the key", id, i, name)
				}
			}
			for j, name := range use.Skip {
				if err := checkToolsetName(fmt.Sprintf("toolsets.%s[%d].skip[%d]", id, i, j), name, "name a tool of the toolset"); err != nil {
					return err
				}
			}
			fixers := map[string]bool{}
			for j, f := range use.Fixers {
				if err := checkToolsetName(fmt.Sprintf("toolsets.%s[%d].fixers[%d].name", id, i, j), f.Name, "name the fixer"); err != nil {
					return err
				}
				switch {
				case strings.TrimSpace(f.Run) == "":
					return fmt.Errorf("toolsets.%s[%d].fixers[%d].run is empty; give the fixer's command", id, i, j)
				case fixers[f.Name]:
					return fmt.Errorf("toolsets.%s[%d].fixers[%d]: a fixer named %s is listed already; give each fixer its own name", id, i, j, f.Name)
				}
				fixers[f.Name] = true
			}
			if use.Measure != "" {
				switch {
				case strings.TrimSpace(use.Measure) == "":
					return fmt.Errorf("toolsets.%s[%d].measure is empty; give the command, or remove the key", id, i)
				case !strings.Contains(use.Measure, "./..."):
					return fmt.Errorf("toolsets.%s[%d].measure has no ./...; write it for the whole checkout with ./..., so that ./<folder> in its place narrows it to one package", id, i)
				case measureAt >= 0:
					return fmt.Errorf("toolsets.%s[%d].measure: %s lists a slow measurement already, at [%d]; a product lists one", id, i, id, measureAt)
				}
				measureAt = i
			}
		}
	}
	return nil
}

// CheckRelPath returns an error naming key when p isn't a clean,
// slash-separated path inside a product's checkout: not empty, not padded
// with spaces, not starting with ~, not absolute, with no .. segment and in
// the form path.Clean gives.
func CheckRelPath(key, p string) error {
	switch {
	case p == "":
		return fmt.Errorf("%s is empty; give a folder or file inside the product's checkout", key)
	case strings.TrimSpace(p) != p:
		return fmt.Errorf("%s has spaces around it; remove them", key)
	case strings.HasPrefix(p, "~"):
		return fmt.Errorf("%s starts with ~; write a path inside the product's checkout, such as server", key)
	case strings.HasPrefix(p, "/") || filepath.IsAbs(p):
		return fmt.Errorf("%s: %s is absolute; write a path inside the product's checkout, such as server", key, p)
	}
	if slices.Contains(strings.Split(p, "/"), "..") {
		return fmt.Errorf("%s: %s leaves the product's checkout", key, p)
	}
	if path.Clean(p) != p {
		return fmt.Errorf("%s: %s isn't in clean form; write %s", key, p, path.Clean(p))
	}
	return nil
}

// checkToolsetName returns an error naming key when s is empty or padded
// with spaces.
func checkToolsetName(key, s, hint string) error {
	switch {
	case strings.TrimSpace(s) == "":
		return fmt.Errorf("%s is empty; %s", key, hint)
	case strings.TrimSpace(s) != s:
		return fmt.Errorf("%s has spaces around it; remove them", key)
	}
	return nil
}

// IssuesConfig is the issues section of .loremason/config.yaml.
type IssuesConfig struct {
	Expiry string `yaml:"expiry,omitempty"` // how long a fetched issue is used before GitHub is asked again, as a Go duration such as 5m; 5m when empty
	Fetch  string `yaml:"fetch,omitempty"`  // on (the default) or off; off means mason where, show, find, pages and gate never ask GitHub
}

// DefaultExpiry is the expiry when the config sets none.
const DefaultExpiry = 5 * time.Minute

// Check returns an error for an expiry that isn't a Go duration above zero, or a fetch other than on or off.
func (c IssuesConfig) Check() error {
	if c.Expiry != "" {
		if d, err := time.ParseDuration(c.Expiry); err != nil || d <= 0 {
			return fmt.Errorf("issues.expiry is %q; use a Go duration above zero, such as 5m or 1h", c.Expiry)
		}
	}
	if _, err := ParseFetch(c.Fetch); err != nil {
		return fmt.Errorf("issues.fetch: %w", err)
	}
	return nil
}

// ExpiryOrDefault returns the configured expiry, or DefaultExpiry when none is set. Call it only on a checked config.
func (c IssuesConfig) ExpiryOrDefault() time.Duration {
	if c.Expiry == "" {
		return DefaultExpiry
	}
	d, err := time.ParseDuration(c.Expiry)
	if err != nil {
		return DefaultExpiry
	}
	return d
}

// FetchOff reports whether the config turns fetching off.
func (c IssuesConfig) FetchOff() bool {
	off, _ := ParseFetch(c.Fetch)
	return off
}

// ParseFetch reads an on/off fetch setting, as the config key and LOREMASON_ISSUES_FETCH write it.
// off is true for "off"; "" and "on" give false; anything else is an error naming the value.
func ParseFetch(s string) (off bool, err error) {
	switch s {
	case "off":
		return true, nil
	case "", "on":
		return false, nil
	}
	return false, fmt.Errorf("%q isn't on or off", s)
}

// File returns the absolute path of the file at rel, a path relative to the
// workspace root written with forward slashes, as the index stores it.
func (w *Workspace) File(rel string) string {
	return filepath.Join(w.Root, filepath.FromSlash(rel))
}

// ErrNoReview is what ReviewCommand returns when the config sets no review
// command.
var ErrNoReview = errors.New("no review command is set: add `review: <command>` to .loremason/config.yaml")

// ReviewCommand returns the line a person runs in a shell to review the
// record with the given ID: it changes to the workspace root and runs the
// config's review command with the ID. The root and the ID are quoted when a
// shell would treat them specially; the command is the person's own and is
// written as configured. It returns ErrNoReview when no command is set.
func (w *Workspace) ReviewCommand(id string) (string, error) {
	if strings.TrimSpace(w.Config.Review) == "" {
		return "", ErrNoReview
	}
	return "cd " + shellQuote(w.Root) + " && " + strings.TrimSpace(w.Config.Review) + " " + shellQuote(id), nil
}

// shellQuote returns s as one shell word: unchanged when every character is
// ordinary, otherwise in single quotes.
func shellQuote(s string) string {
	plain := s != ""
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("_-./:@%+=,", r)) {
			plain = false
		}
	}
	if plain {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// Find opens the workspace that override names, or, when override is empty,
// the nearest one at or above dir.
func Find(dir, override string) (*Workspace, error) {
	if override != "" {
		if !isMarked(override) {
			return nil, &NotMarkedError{Path: override}
		}
		root, err := filepath.Abs(override)
		if err != nil {
			return nil, err
		}
		return open(root)
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	root, err := Nearest(abs)
	if err != nil {
		return nil, err
	}
	if root == "" {
		return nil, fmt.Errorf("no workspace here: no %s folder in %s or any folder above it", marker, abs)
	}
	return open(root)
}

// FindFrom is Find with the override a setting gave. setting is the setting's
// name, such as an environment variable, for the error when the override isn't
// a workspace.
func FindFrom(dir, setting, override string) (*Workspace, error) {
	w, err := Find(dir, override)
	var unmarked *NotMarkedError
	if errors.As(err, &unmarked) {
		return nil, fmt.Errorf("%s is %w", setting, err)
	}
	return w, err
}

// Nearest returns the root of the nearest workspace at or above dir, or "" when
// there is none. Unlike Find, it doesn't read the config, so a broken
// workspace still counts.
func Nearest(dir string) (string, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for d := dir; ; {
		if isMarked(d) {
			return d, nil
		}
		parent := filepath.Dir(d)
		if parent == d {
			return "", nil
		}
		d = parent
	}
}

// Create makes dir a workspace whose config names version, creating dir and its
// parents as needed. It follows symlinks when looking for an outer workspace.
// It refuses a dir that is already a workspace (ErrExists), one inside another
// (ErrNested, naming the outer root) or around one (ErrContains, naming the
// inner root) unless nested is set, and a dir or
// .loremason that is a file or a broken symlink (ErrNotFolder). A refused dir
// is left unchanged.
func Create(dir, version string, nested bool) (*Workspace, error) {
	if version == "" {
		return nil, errors.New("no version given")
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if !folderOrAbsent(dir) {
		return nil, fmt.Errorf("%s is %w", dir, ErrNotFolder)
	}
	markerPath := filepath.Join(dir, marker)
	if !folderOrAbsent(markerPath) {
		return nil, fmt.Errorf("%s is %w", markerPath, ErrNotFolder)
	}
	resolved, err := realPath(dir)
	if err != nil {
		return nil, err
	}
	var outers []string
	for _, d := range []string{dir, resolved} {
		outer, err := Nearest(d)
		if err != nil {
			return nil, err
		}
		if outer == d {
			if _, why := open(dir); why != nil {
				return nil, fmt.Errorf("%s is %w (%v)", dir, ErrExists, why)
			}
			return nil, fmt.Errorf("%s is %w", dir, ErrExists)
		}
		if outer != "" {
			outers = append(outers, outer)
		}
	}
	if len(outers) > 0 && !nested {
		return nil, fmt.Errorf("%s is %w %s", dir, ErrNested, outers[0])
	}
	if !nested {
		found, err := inner(resolved)
		if err != nil {
			return nil, err
		}
		if found != "" {
			return nil, fmt.Errorf("%s %w %s", dir, ErrContains, found)
		}
	}
	if err := os.MkdirAll(markerPath, 0o755); err != nil {
		return nil, err
	}
	data, err := yaml.Marshal(Config{Version: version})
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(markerPath, "config.yaml"), data, 0o644); err != nil {
		return nil, err
	}
	return open(dir)
}

// inner returns the first workspace root below dir (not dir itself), or "" when
// there is none or dir doesn't exist. It doesn't follow symlinks, doesn't look
// inside .git, node_modules, a .loremason folder or a folder it can't read,
// and stops at the first workspace it finds.
func inner(dir string) (string, error) {
	found := ""
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path == dir && errors.Is(err, fs.ErrNotExist) {
				return filepath.SkipAll
			}
			if path != dir && errors.Is(err, fs.ErrPermission) {
				return filepath.SkipDir
			}
			return err
		}
		if !d.IsDir() || path == dir {
			return nil
		}
		switch d.Name() {
		case ".git", "node_modules", marker:
			return filepath.SkipDir
		}
		if isMarked(path) {
			found = path
			return filepath.SkipAll
		}
		return nil
	})
	return found, err
}

// folderOrAbsent reports whether path is absent or a folder (after following
// symlinks). A file, or a symlink that leads nowhere, is neither.
func folderOrAbsent(path string) bool {
	if _, err := os.Lstat(path); err != nil {
		return true
	}
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// realPath resolves symlinks in dir, which needn't exist: it resolves the
// deepest existing ancestor and joins the missing parts back on.
func realPath(dir string) (string, error) {
	var rest []string
	d := dir
	for {
		if _, err := os.Lstat(d); err == nil {
			break
		}
		parent := filepath.Dir(d)
		if parent == d {
			break
		}
		rest = append([]string{filepath.Base(d)}, rest...)
		d = parent
	}
	resolved, err := filepath.EvalSymlinks(d)
	if err != nil {
		return "", err
	}
	return filepath.Join(append([]string{resolved}, rest...)...), nil
}

// CheckVersion returns an error when the workspace's config names a
// loremason version other than running, which is program's.
func (w *Workspace) CheckVersion(program, running string) error {
	if w.Config.Version != running {
		return fmt.Errorf("this is %s %s, but the workspace uses %s", program, running, w.Config.Version)
	}
	return nil
}

func isMarked(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, marker))
	return err == nil && info.IsDir()
}

func open(root string) (*Workspace, error) {
	path := filepath.Join(root, marker, "config.yaml")
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%s is missing; it needs a line such as `version: 0.0.1`", path)
	}
	if err != nil {
		return nil, err
	}
	w := &Workspace{Root: root}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&w.Config); err != nil && err != io.EOF {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if w.Config.Version == "" {
		return nil, fmt.Errorf("%s: `version` is missing", path)
	}
	if err := w.Config.Allow.Check(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if err := w.Config.Issues.Check(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if err := checkProducts(w.Config.Products); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if err := checkToolsets(w.Config.Toolsets, w.Config.Products); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return w, nil
}
