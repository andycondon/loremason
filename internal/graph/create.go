package graph

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/andycondon/loremason/internal/id"
	"github.com/andycondon/loremason/internal/record"
	"github.com/andycondon/loremason/internal/registry"
)

// ErrTitle is returned by Create when a title isn't one line of text.
var ErrTitle = errors.New("a title must be one line of text")

// Created is a record Create wrote.
type Created struct {
	ID   string
	Path string // relative to the root, slash-separated
}

// CreateOptions are extras for a new record: header links and a body. The
// zero value adds none.
type CreateOptions struct {
	GeneratedBy string   // the ID of the activity that produced the record
	About       []string // IDs the record is about; written as a block list
	Body        string   // replaces the type's body when set
}

// Create writes a new record of type t with a fresh ID, filled in from the
// type's template, and returns its ID and its path relative to root. Spaces
// around the title are dropped.
func Create(root string, t *registry.Type, title string, now time.Time, opts CreateOptions) (Created, error) {
	title, err := CleanTitle(title)
	if err != nil {
		return Created{}, err
	}
	for {
		rid := id.New(t.Prefix)
		rel := RecordPath(t, rid)
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return Created{}, err
		}
		f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, fs.ErrExist) {
			continue // another record has this ID; draw again
		}
		if err != nil {
			return Created{}, err
		}
		_, err = f.WriteString(render(t, rid, title, now, opts))
		if err := errors.Join(err, f.Close()); err != nil {
			return Created{}, err
		}
		return Created{ID: rid, Path: rel}, nil
	}
}

// CleanTitle applies the schemas' rule for a title, one line of text, and
// trims it. Commands call it before writing anything, so a bad title leaves
// no files behind.
func CleanTitle(s string) (string, error) {
	if !utf8.ValidString(s) {
		return "", fmt.Errorf("%w, and this one isn't valid UTF-8", ErrTitle)
	}
	s = strings.TrimSpace(s)
	if s == "" || strings.ContainsFunc(s, unicode.IsControl) {
		return "", ErrTitle
	}
	return s, nil
}

// render writes a new record: id, title, the type's template, created, and
// the type's body. A generated_by link is added after the template, as one
// value, since a record comes from one activity. The about links follow as a
// block list, and opts.Body replaces the type's body when set.
func render(t *registry.Type, rid, title string, now time.Time, opts CreateOptions) string {
	fill := strings.NewReplacer(
		"{title}", record.Quote(title),
		"{slug}", record.Quote(slug(title, rid)),
		"{today}", now.Format(time.DateOnly),
		"{now}", now.Format(time.RFC3339))
	header := fill.Replace(t.Template)
	if opts.GeneratedBy != "" {
		header += "generated_by: " + opts.GeneratedBy + "\n"
	}
	if len(opts.About) > 0 {
		header += "about:\n"
		for _, a := range opts.About {
			header += "  - " + a + "\n"
		}
	}
	body := t.Body
	if opts.Body != "" {
		body = strings.TrimRight(opts.Body, "\n") + "\n"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "---\nid: %s\ntitle: %s\n%screated: %s\n---\n", rid, record.Quote(title), header, now.Format(time.DateOnly))
	if body != "" {
		b.WriteString("\n" + body)
	}
	return b.String()
}

// slug turns a title into a kebab-case name for a template's {slug}. A
// title with no ASCII letters or digits uses the ID instead.
func slug(title, rid string) string {
	words := strings.FieldsFunc(strings.ToLower(title), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	})
	if len(words) == 0 {
		return strings.ReplaceAll(rid, "_", "-")
	}
	return strings.Join(words, "-")
}
