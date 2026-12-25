package docscheck_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/andycondon/loremason/packs/foreman/docscheck"
	"github.com/stretchr/testify/assert"
)

var repoFiles = []string{"README.md", "cmd/app/main.go", "docs/a.md", "docs/img/x.png", "docs/my file.md", "packs/one/cmd/run.sh"}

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
		"an anchor":                    "docs/a.md#ids",
		"an anchor of a line":          "cmd/app/main.go#L12",
		"a number, then an anchor":     `"cmd/app/main.go:12#top".`,
	} {
		t.Run(name, func(t *testing.T) {
			assert.Empty(t, pathsOn("See `"+word+"`.\n"))
		})
	}
}

func TestPathsLooksFromThePagesFolder(t *testing.T) {
	files := []string{"cmd/main.go", "packs/one/cmd/run.sh"}
	pages := []docscheck.Page{{Name: "packs/one/README.md", Text: "`cmd/run.sh`\n"}}
	assert.Empty(t, docscheck.Paths(pages, files, nil))
}

func TestPathsDoesntReadAWordThatMayBeElsewhere(t *testing.T) {
	for _, word := range []string{
		"/docs/gone", "~/docs/gone", "../docs/gone", "https://example.com/docs/gone",
		"other:docs/gone", "srv/gone", "gone.go", "docs",
		"docs/<name>.md", "docs/*.md", "docs/{a,b}", "docs/$NAME", "cmd/...", "docs/…",
		"docs/[slug]", "docs/?.md", "name>docs/gone",
	} {
		assert.Empty(t, pathsOn("Run `x "+word+"`.\n"), "Paths on `%s`", word)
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
	assert.Equal(t, want, docscheck.Paths(pages, files, nil))
}

func TestPathsPassesOverAWholeText(t *testing.T) {
	page := "`docs/gone.md:3`, `docs/gone` and `./docs/gone.md`\n"
	want := []docscheck.Finding{{From: "paths", Text: "docs/a.md:1: `docs/gone` doesn't exist\n" +
		"docs/a.md:1: `./docs/gone.md` doesn't exist\n"}}
	assert.Equal(t, want, pathsOn(page, "docs/gone.md"))
}

func TestPathsReadsAPathWithASpace(t *testing.T) {
	for name, code := range map[string]string{
		"double quotes":          `cat "docs/my file.md"`,
		"single quotes":          `cat 'docs/my file.md'`,
		"escaped":                `cat docs/my\ file.md`,
		"round the quotes":       `(cat "docs/my file.md:3#top").`,
		"from the page's folder": `cat "./my file.md"`,
		"quotes in quotes":       `sh -c 'cat "docs/my file.md"'`,
	} {
		t.Run(name, func(t *testing.T) {
			assert.Empty(t, pathsOn("`"+code+"`\n"))
		})
	}
}

func TestPathsReportsAMissingPathByASpace(t *testing.T) {
	for name, c := range map[string]struct{ code, missing string }{
		"escaped":                     {`cat docs/no\ file.md:2`, `docs/no\ file.md`},
		"a quoted sentence":           {`echo "docs/gone.md is missing"`, "docs/gone.md"},
		"a sentence after an anchor":  {`echo "docs/a.md#ids or docs/gone.md"`, "docs/gone.md"},
		"a sentence that is a remark": {`echo "# see docs/gone.md"`, "docs/gone.md"},
		"a quote never closed":        {`cat "docs/gone.md`, "docs/gone.md"},
		"after a quoted path":         {`cp "docs/my file.md" docs/gone.md`, "docs/gone.md"},
	} {
		t.Run(name, func(t *testing.T) {
			want := []docscheck.Finding{{From: "paths", Text: "docs/a.md:1: `" + c.missing + "` doesn't exist\n"}}
			assert.Equal(t, want, pathsOn("`"+c.code+"`\n"))
		})
	}
}

func TestPathsReportsAMissingPathWithoutItsAnchor(t *testing.T) {
	want := []docscheck.Finding{{From: "paths", Text: "docs/a.md:1: `docs/gone.md` doesn't exist\n"}}
	assert.Equal(t, want, pathsOn("`docs/gone.md#ids`\n"))
	assert.Empty(t, pathsOn("`docs/gone.md#ids`\n", "docs/gone.md"))
}

func TestPathsNotChecked(t *testing.T) {
	want := []docscheck.Finding{{From: "paths", Text: "the paths weren't checked: git failed"}}
	assert.Equal(t, want, docscheck.PathsNotChecked(errors.New("git failed")))
}
