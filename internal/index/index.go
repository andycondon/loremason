// Package index keeps a SQLite copy of the whole workspace, so a query
// reads one file instead of loading and checking every record. The copy
// holds the graph, what the checks found (as a count), and a signature of
// the files it was built from. It is rebuilt from graph/ whenever the files,
// the loremason version, the fingerprint method, the index's own table layout
// (SchemaVersion), the record types (every embedded schema file) or the
// content the provider holds (a tracked record's title or body) have changed, so
// there is no incremental update to get wrong. What the provider holds is read once
// per open: the graph is observed against it before the index is built, so
// what the checks say of a tracked record's copy is stored, and the copies'
// text is searchable. Several processes
// may open the same workspace at once: each builds into its own temporary
// file and renames it into place, and any of the results is as good as
// another. When .loremason can't be written to (a read-only checkout), the
// index is built in a temporary file outside the workspace, again on every
// open, and removed on Close. Whether a link is stale or reopens a
// commitment, a task's progress, whether a question is settled, and which
// records belong to an initiative are decided in package graph and stored;
// the queries here read what is stored, and walk the stored links to find
// dependents.
//
// The design is in docs/context-graph/03-implementation.md, section 6.
package index

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	_ "modernc.org/sqlite" // the pure-Go SQLite driver

	"github.com/andycondon/loremason/internal/check"
	"github.com/andycondon/loremason/internal/fingerprint"
	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/observe"
	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/workspace"
	"github.com/andycondon/loremason/schema"
)

const (
	dir      = ".loremason"
	fileName = "index.db"
	ignore   = "index.db*\nlock\ncache/\n" // the index and its temporary and journal files, the write lock, and the provider's cache
)

// SchemaVersion is the version of the index's own tables. Raise it whenever
// the tables or what is stored in them change, so older indexes are rebuilt.
// It isn't the loremason version in the workspace's config; that is
// Meta.Version.
const SchemaVersion = 14

// Index is an open index. Close it when done.
type Index struct {
	db         *sql.DB
	reg        *registry.Registry // the record types the index was opened with
	problems   int
	rebuilt    bool
	temp       string // an index built outside the workspace, removed on Close; "" otherwise
	observeErr error  // why the provider's snapshot couldn't be read (see ObserveErr)
}

// Meta is what an index records about how it was built.
type Meta struct {
	Version           string // the workspace config's loremason version
	Schema            int    // SchemaVersion, the version of the index's tables
	Types             string // a hash of every embedded schema file, types.yaml and the JSON schemas
	FingerprintMethod int    // fingerprint.Method
	Signature         string // of the files under graph/; see Signature
	Observed          string // what the provider holds (observe.Snapshot.Hash); "" when it holds no fetched copy
	Problems          int    // errors found loading and checking, not warnings
}

// Open returns the index of the workspace at root, building it first when
// there is none, it can't be read, or what it was built from differs from
// what is there now: the files under graph/, the loremason version, the
// fingerprint method, SchemaVersion, the record types (any embedded schema
// file) or what the provider holds. It also writes .loremason/.gitignore when that is missing, so the
// index isn't committed. When that file or the index can't be written in
// .loremason, the index is built in a temporary file outside the workspace
// instead, and Close removes it.
func Open(root string, reg *registry.Registry, allowed graph.Allowed, src observe.Source) (*Index, error) {
	sig, err := Signature(root, allowed)
	if err != nil {
		return nil, err
	}
	return openWith(root, reg, sig, src, nil, func() (*check.Result, error) { return check.Run(root, reg, allowed) })
}

// FromCheck opens the index of the workspace at root for a command that has
// already loaded and checked the graph, as Open does, but builds a stale
// index from res instead of loading the graph again; when it builds, it
// observes res.Graph against src's Snapshot, which changes the graph the
// caller holds, whether or not the index is built. sig is the Signature
// taken before the graph was loaded, so a file edited while the command runs
// makes the next open rebuild. res is only read when the index has to be
// built. reg is the registry res was checked with.
func FromCheck(root string, reg *registry.Registry, res *check.Result, sig string, src observe.Source) (*Index, error) {
	return openWith(root, reg, sig, src, res, nil)
}

// openWith returns the index of the workspace at root for the files signed sig,
// building it when it is out of date. The graph to build from is res when
// that is set, else what load returns. Whenever it has a graph it observes it against
// what src's Snapshot holds (see observe.Snapshot.Observe); a nil src holds
// nothing. A Snapshot that can't be read counts as empty, and the Index keeps
// the error (see Index.ObserveErr).
func openWith(root string, reg *registry.Registry, sig string, src observe.Source, res *check.Result, load func() (*check.Result, error)) (*Index, error) {
	ws, err := workspace.Find(root, root)
	if err != nil {
		return nil, err
	}
	ignoreErr := writeIgnore(root)
	var snap observe.Snapshot
	var observeErr error
	if src != nil {
		if snap, observeErr = src.Snapshot(); observeErr != nil {
			snap = observe.Snapshot{}
		}
	}
	if res != nil {
		snap.Observe(res.Graph)
	}
	want := Meta{Version: ws.Config.Version, Schema: SchemaVersion, Types: typesHash(), FingerprintMethod: fingerprint.Method, Signature: sig, Observed: snap.Hash()}
	path := filepath.Join(root, dir, fileName)

	rebuilt, temp := false, ""
	got, ok := readMeta(path)
	if !ok || !got.sameBuild(want) {
		if res == nil {
			var err error
			if res, err = load(); err != nil {
				return nil, err
			}
			snap.Observe(res.Graph)
		}
		errs, _ := res.Diagnostics.Count()
		want.Problems = errs
		if ignoreErr == nil {
			err = Build(path, res.Graph, want, snap)
		}
		if ignoreErr != nil || notWritable(err) {
			path, err = buildOutside(res, want, snap)
			temp = path
		}
		if err != nil {
			return nil, err
		}
		got, rebuilt = want, true
	}
	db, err := openDB(path)
	if err != nil {
		if temp != "" {
			os.Remove(temp)
		}
		return nil, err
	}
	return &Index{db: db, reg: reg, problems: got.Problems, rebuilt: rebuilt, temp: temp, observeErr: observeErr}, nil
}

// notWritable reports whether err says a file couldn't be created because
// of permissions or a read-only file system.
func notWritable(err error) bool {
	return errors.Is(err, fs.ErrPermission) || errors.Is(err, syscall.EROFS)
}

// buildOutside builds the index in a new temporary file outside the
// workspace, and returns its path.
func buildOutside(res *check.Result, m Meta, snap observe.Snapshot) (string, error) {
	f, err := os.CreateTemp("", "loremason-index-*.db")
	if err != nil {
		return "", err
	}
	path := f.Name()
	f.Close()
	if err := Build(path, res.Graph, m, snap); err != nil {
		os.Remove(path)
		return "", err
	}
	return path, nil
}

// sameBuild reports whether an index with m was built the way want says,
// ignoring the problem count, which is a result of the build.
func (m Meta) sameBuild(want Meta) bool {
	m.Problems, want.Problems = 0, 0
	return m == want
}

// schemaFiles is where the record types are read from; a test stands in
// others.
var schemaFiles fs.FS = schema.FS

// typesHash returns a hash of the embedded record types: the name and bytes
// of every file in the schema folder (types.yaml and the JSON schemas), in
// name order. A field added to one record type's schema changes it as much
// as an edit to types.yaml.
func typesHash() string {
	h := sha256.New()
	err := fs.WalkDir(schemaFiles, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(schemaFiles, p)
		if err != nil {
			return err
		}
		fmt.Fprintf(h, "%s\t%d\n", p, len(data))
		h.Write(data)
		return nil
	})
	if err != nil {
		panic("the embedded schema can't be read: " + err.Error()) // the tests rule this out
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Close closes the index, and removes it when it was built outside the
// workspace.
func (x *Index) Close() error {
	err := x.db.Close()
	if x.temp != "" {
		os.Remove(x.temp)
	}
	return err
}

// Problems returns the number of errors found loading and checking the
// workspace when the index was built. A query warns when it isn't zero.
func (x *Index) Problems() int { return x.problems }

// ObserveErr returns why the provider's snapshot couldn't be read when the index was
// opened, in which case the index was built as if it held nothing; nil
// when it was read or is missing. A command warns when it isn't nil.
func (x *Index) ObserveErr() error { return x.observeErr }

// Rebuilt reports whether opening built the index (Open or FromCheck),
// rather than finding it current.
func (x *Index) Rebuilt() bool { return x.rebuilt }

// probeFTS5 reports why the SQLite build can't do full-text search, or nil.
// It's a variable so a test can stand in a build that can't.
var probeFTS5 = func(db *sql.DB) error {
	if _, err := db.Exec(`CREATE VIRTUAL TABLE temp.fts5_probe USING fts5(x)`); err != nil {
		return err
	}
	_, err := db.Exec(`DROP TABLE temp.fts5_probe`)
	return err
}

// errNoFTS5 is the error for a SQLite build without FTS5.
func errNoFTS5(cause error) error {
	return fmt.Errorf("full-text search (FTS5) is missing from this SQLite build, and mason needs it to find records by words (%v); install a mason release, which includes it, or rebuild mason with an SQLite driver that has FTS5", cause)
}

// busyTimeout is how long, in milliseconds, a connection waits for a lock
// another process holds before it gives up.
const busyTimeout = 10000

// connect opens an SQLite file that waits busyTimeout for locks. A relative
// path is made absolute first, since a file: URI can't hold one with "..".
func connect(path string) (*sql.DB, error) {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	u := url.URL{Scheme: "file", Path: path, RawQuery: "_pragma=busy_timeout(" + strconv.Itoa(busyTimeout) + ")"}
	return sql.Open("sqlite", u.String())
}

// openDB opens an SQLite file and checks that it can do full-text search. A
// probe that fails for another reason, such as a busy file, is returned as it
// is.
func openDB(path string) (*sql.DB, error) {
	db, err := connect(path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // the temp probe table and the queries share a connection
	if err := probeFTS5(db); err != nil {
		db.Close()
		if strings.Contains(err.Error(), "no such module: fts5") {
			return nil, errNoFTS5(err)
		}
		return nil, err
	}
	return db, nil
}

// readMeta returns what the index at path says about how it was built. ok is
// false when there is no index, or it can't be read.
func readMeta(path string) (m Meta, ok bool) {
	if _, err := os.Stat(path); err != nil {
		return Meta{}, false
	}
	db, err := connect(path)
	if err != nil {
		return Meta{}, false
	}
	defer db.Close()
	rows, err := db.Query(`SELECT key, value FROM meta`)
	if err != nil {
		return Meta{}, false
	}
	defer rows.Close()
	seen := 0
	for rows.Next() {
		var k, v string
		if rows.Scan(&k, &v) != nil {
			return Meta{}, false
		}
		var perr error
		switch k {
		case "version":
			m.Version = v
		case "schema":
			m.Schema, perr = strconv.Atoi(v)
		case "types":
			m.Types = v
		case "fingerprint_method":
			m.FingerprintMethod, perr = strconv.Atoi(v)
		case "signature":
			m.Signature = v
		case "observed":
			m.Observed = v
		case "problems":
			m.Problems, perr = strconv.Atoi(v)
		default:
			continue
		}
		if perr != nil {
			return Meta{}, false
		}
		seen++
	}
	return m, rows.Err() == nil && seen == 7
}

// Signature summarises every file under root's graph/ folder: its path,
// size and modification time. Files in a type folder whose names allowed
// matches are left out, as Load skips them; any other added, edited or
// deleted file changes it.
// It is "" when there is no graph/ folder.
func Signature(root string, allowed graph.Allowed) (string, error) {
	base, err := filepath.EvalSymlinks(filepath.Join(root, graph.Dir))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	} else if err != nil {
		return "", err
	}
	h := sha256.New()
	err = filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(base, p)
		if err != nil {
			return err
		}
		if allowed.Skips(filepath.ToSlash(rel), p, d) {
			return nil // a file the workspace allows beside its records
		}
		fmt.Fprintf(h, "%s\t%d\t%d\n", filepath.ToSlash(rel), info.Size(), info.ModTime().UnixNano())
		return nil
	})
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// writeIgnore makes .loremason/.gitignore cover the index, its temporary and
// journal files, the lock and the provider's cache, but not config.yaml. It writes the file when
// it is missing, and otherwise appends any of those lines it lacks, keeping
// the lines already there.
func writeIgnore(root string) error {
	p := filepath.Join(root, dir, ".gitignore")
	data, err := os.ReadFile(p)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	have := map[string]bool{}
	for _, l := range strings.Split(string(data), "\n") {
		have[strings.TrimSpace(l)] = true
	}
	var add string
	for _, l := range strings.Fields(ignore) {
		if !have[l] {
			add += l + "\n"
		}
	}
	if add == "" {
		return nil
	}
	if len(data) > 0 && data[len(data)-1] != '\n' {
		add = "\n" + add
	}
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	_, err = f.WriteString(add)
	return errors.Join(err, f.Close())
}
