package claims_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/andycondon/loremason/packs/foreman/claims"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const rechecks = ".loremason-rechecks.jsonl"

// pages is a folder holding a page at docs/guide.md and a file that is none.
func pages(t *testing.T) string {
	t.Helper()
	top := folder(t)
	for _, name := range []string{"docs/guide.md", "docs/notes.txt"} {
		require.NoError(t, os.WriteFile(filepath.Join(top, filepath.FromSlash(name)), []byte("# Guide\n"), 0o644))
	}
	return top
}

func TestAddRecheckAddsALine(t *testing.T) {
	top := pages(t)
	first := `{"date":"2026-01-02","page":"docs/guide.md","listed":3,"changed":0,"tokens":1200}` + "\n"

	file, err := claims.AddRecheck(top, claims.Recheck{Date: "2026-01-02", Page: "docs/guide.md", Listed: 3, Tokens: 1200})
	require.NoError(t, err)
	assert.Equal(t, rechecks, file)
	data, err := os.ReadFile(filepath.Join(top, rechecks))
	require.NoError(t, err)
	assert.Equal(t, first, string(data))

	_, err = claims.AddRecheck(top, claims.Recheck{Date: "2026-01-03", Page: "docs/guide.md", Listed: 2, Changed: 2, Tokens: 1})
	require.NoError(t, err)
	data, err = os.ReadFile(filepath.Join(top, rechecks))
	require.NoError(t, err)
	assert.Equal(t, first+`{"date":"2026-01-03","page":"docs/guide.md","listed":2,"changed":2,"tokens":1}`+"\n", string(data))
}

func TestAddRecheckStartsANewLine(t *testing.T) {
	top := pages(t)
	require.NoError(t, os.WriteFile(filepath.Join(top, rechecks), []byte("{}"), 0o644))
	_, err := claims.AddRecheck(top, claims.Recheck{Date: "2026-01-02", Page: "docs/guide.md", Listed: 1, Tokens: 5})
	require.NoError(t, err)
	data, err := os.ReadFile(filepath.Join(top, rechecks))
	require.NoError(t, err)
	assert.Equal(t, "{}\n"+`{"date":"2026-01-02","page":"docs/guide.md","listed":1,"changed":0,"tokens":5}`+"\n", string(data))
}

func TestAddRecheckRefuses(t *testing.T) {
	good := claims.Recheck{Date: "2026-01-02", Page: "docs/guide.md", Listed: 2, Changed: 1, Tokens: 10}
	for name, row := range map[string]struct {
		change func(*claims.Recheck)
		want   string
	}{
		"no such page":         {func(r *claims.Recheck) { r.Page = "docs/gone.md" }, "the file isn't there"},
		"not a page":           {func(r *claims.Recheck) { r.Page = "docs/notes.txt" }, "isn't a .md file"},
		"outside the repo":     {func(r *claims.Recheck) { r.Page = "../guide.md" }, "isn't a path inside the repo"},
		"none listed":          {func(r *claims.Recheck) { r.Listed, r.Changed = 0, 0 }, "at least 1 listed claim"},
		"changed below zero":   {func(r *claims.Recheck) { r.Changed = -1 }, "from 0 to the 2 listed"},
		"changed above listed": {func(r *claims.Recheck) { r.Changed = 3 }, "from 0 to the 2 listed"},
		"no tokens":            {func(r *claims.Recheck) { r.Tokens = 0 }, "at least 1 token"},
	} {
		t.Run(name, func(t *testing.T) {
			top := pages(t)
			require.NoError(t, os.WriteFile(filepath.Join(top, rechecks), []byte("{}\n"), 0o644))
			r := good
			row.change(&r)
			_, err := claims.AddRecheck(top, r)
			require.ErrorContains(t, err, row.want)
			data, err := os.ReadFile(filepath.Join(top, rechecks))
			require.NoError(t, err)
			assert.Equal(t, "{}\n", string(data))
		})
	}
}

func TestAddRecheckRefusesARecordThatLeadsOutOfTheRepo(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "secret.txt")
	require.NoError(t, os.WriteFile(outside, []byte("key = 1\n"), 0o644))
	top := pages(t)
	require.NoError(t, os.Symlink(outside, filepath.Join(top, rechecks)))

	_, err := claims.AddRecheck(top, claims.Recheck{Date: "2026-01-02", Page: "docs/guide.md", Listed: 1, Tokens: 5})

	require.ErrorContains(t, err, rechecks)
	require.ErrorContains(t, err, "path escapes")
	data, err := os.ReadFile(outside)
	require.NoError(t, err)
	assert.Equal(t, "key = 1\n", string(data))
}
