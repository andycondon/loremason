package docscheck_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/andycondon/loremason/packs/foreman/docscheck"
)

var repoFiles = []string{"README.md", "cmd/app/main.go", "docs/a.md", "docs/img/x.png", "packs/one/cmd/run.sh"}

// pathsOn is what the check of paths finds on the page docs/a.md.
func pathsOn(page string, passOver ...string) []docscheck.Finding {
	return docscheck.Paths([]docscheck.Page{{Name: "docs/a.md", Text: page}}, repoFiles, passOver)
}

func TestPathsPassesAPathThatExists(t *testing.T) {
	for name, word := range map[string]string{
		"a file":                       "cmd/app/main.go",
		"a folder":                     "cmd/app",
		"a folder with a slash":        "cmd/app/",
		"a step back":                  "cmd/../README.md",
		"a leading dot":                "./cmd/app/main.go",
		"quotes":                       `"cmd/app/main.go"`,
		"punctuation":                  "(cmd/app/main.go),",
		"a line number":                "cmd/app/main.go:12",
		"a range of lines":             "cmd/app/main.go:12-20.",
		"a line and a column":          "cmd/app/main.go:12:5:",
		"quotes, a number and a comma": `'cmd/app/main.go:12',`,
	} {
		t.Run(name, func(t *testing.T) {
			if got := pathsOn("See `" + word + "`.\n"); got != nil {
				t.Errorf("Paths on `%s` = %+v, want nothing", word, got)
			}
		})
	}
}

func TestPathsLooksFromThePagesFolder(t *testing.T) {
	files := []string{"cmd/main.go", "packs/one/cmd/run.sh"}
	pages := []docscheck.Page{{Name: "packs/one/README.md", Text: "`cmd/run.sh`\n"}}
	if got := docscheck.Paths(pages, files, nil); got != nil {
		t.Errorf("Paths = %+v, want nothing", got)
	}
}

func TestPathsDoesntReadAWordThatMayBeElsewhere(t *testing.T) {
	for _, word := range []string{
		"/docs/gone", "~/docs/gone", "../docs/gone", "https://example.com/docs/gone",
		"other:docs/gone", "srv/gone", "gone.go", "docs",
		"docs/<name>.md", "docs/*.md", "docs/{a,b}", "docs/$NAME", "cmd/...", "docs/…",
		"docs/[slug]", "docs/?.md", "name>docs/gone",
	} {
		if got := pathsOn("Run `x " + word + "`.\n"); got != nil {
			t.Errorf("Paths on `%s` = %+v, want nothing", word, got)
		}
	}
}

func TestPathsReportsEachMissingPath(t *testing.T) {
	pages := []docscheck.Page{
		{Name: "README.md", Text: "one\nSee `docs/gone.md` and `docs/gone.md`.\n\n" +
			"Run `go test ./cmd/gone/` or `CMD/app/main.go`.\n\n" +
			"```sh\ncat \"cmd/app/Main.go:3\", docs/gone.md\n```\n"},
		{Name: "docs/b.md", Text: "`docs/gone.md`, `cmd/app/gone.go:12-20`.\n"},
	}
	files := append(slices.Clone(repoFiles), "CMD/other")
	want := []docscheck.Finding{{From: "paths", Text: "README.md:2: `docs/gone.md` doesn't exist\n" +
		"README.md:4: `./cmd/gone/` doesn't exist\n" +
		"README.md:4: `CMD/app/main.go` doesn't exist\n" +
		"README.md:7: `cmd/app/Main.go` doesn't exist\n" +
		"README.md:7: `docs/gone.md` doesn't exist\n" +
		"docs/b.md:1: `docs/gone.md` doesn't exist\n" +
		"docs/b.md:1: `cmd/app/gone.go` doesn't exist\n"}}
	if got := docscheck.Paths(pages, files, nil); !slices.Equal(got, want) {
		t.Errorf("Paths = %+v, want %+v", got, want)
	}
}

func TestPathsPassesOverAWholeText(t *testing.T) {
	page := "`docs/gone.md:3`, `docs/gone` and `./docs/gone.md`\n"
	got := pathsOn(page, "docs/gone.md")
	want := []docscheck.Finding{{From: "paths", Text: "docs/a.md:1: `docs/gone` doesn't exist\n" +
		"docs/a.md:1: `./docs/gone.md` doesn't exist\n"}}
	if !slices.Equal(got, want) {
		t.Errorf("Paths = %+v, want %+v", got, want)
	}
}

func TestPathsNotChecked(t *testing.T) {
	got := docscheck.PathsNotChecked(errors.New("git failed"))
	want := []docscheck.Finding{{From: "paths", Text: "the paths weren't checked: git failed"}}
	if !slices.Equal(got, want) {
		t.Errorf("PathsNotChecked = %+v, want %+v", got, want)
	}
}
