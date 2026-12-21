package symbols

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func mustParse(t *testing.T, symbols ...string) *Table {
	t.Helper()
	tbl, ds := Parse("t.json", []byte(table(symbols...)))
	require.Empty(t, ds)
	return tbl
}

const symB = `{"name": "example.com/p.B", "kind": "func", "signature": "func B()", "source_hash": "sha256:1177", "callers": []}`
const symH = `{"name": "example.com/p.H", "kind": "func", "signature": "func H()", "source_hash": "sha256:cc33", "callers": []}`

func TestCompareFindsNoDifferenceBetweenTheSameSymbols(t *testing.T) {
	old := mustParse(t, symF, symG)
	otherKind := `{"name": "example.com/p.G", "kind": "method", "signature": "func G()", "source_hash": "sha256:bb22", "callers": ["example.com/p.F"]}`
	sameF := `{"name": "example.com/p.F", "kind": "func", "signature": "func F(x int) error", "source_hash": "sha256:aa11", "callers": []}`
	next := mustParse(t, otherKind, sameF)

	assert.True(t, old.Compare(next).Empty())
}

func TestCompareListsAnAddedSymbol(t *testing.T) {
	d := mustParse(t, symF).Compare(mustParse(t, symF, symG))

	assert.Equal(t, []Symbol{{Name: "example.com/p.G", Kind: "func", Signature: "func G()", SourceHash: "sha256:bb22"}}, d.Added)
	assert.Empty(t, d.Removed)
	assert.Empty(t, d.Changed)
	assert.False(t, d.Empty())
}

func TestCompareListsARemovedSymbol(t *testing.T) {
	d := mustParse(t, symF, symG).Compare(mustParse(t, symF))

	assert.Equal(t, []Symbol{{Name: "example.com/p.G", Kind: "func", Signature: "func G()", SourceHash: "sha256:bb22"}}, d.Removed)
	assert.Empty(t, d.Added)
	assert.Empty(t, d.Changed)
}

func TestCompareListsASignatureChangeWithBothSignatures(t *testing.T) {
	changed := `{"name": "example.com/p.G", "kind": "func", "signature": "func G(n int)", "source_hash": "sha256:bb22", "callers": []}`
	d := mustParse(t, symF, symG).Compare(mustParse(t, symF, changed))

	require.Len(t, d.Changed, 1)
	assert.Equal(t, "func G()", d.Changed[0].Old.Signature)
	assert.Equal(t, "func G(n int)", d.Changed[0].New.Signature)
	assert.True(t, d.Changed[0].SignatureChanged())
	assert.False(t, d.Changed[0].SourceChanged())
	assert.Empty(t, d.Added)
	assert.Empty(t, d.Removed)
}

func TestCompareListsASourceChange(t *testing.T) {
	changed := `{"name": "example.com/p.G", "kind": "func", "signature": "func G()", "source_hash": "sha256:dd44", "callers": []}`
	d := mustParse(t, symG).Compare(mustParse(t, changed))

	require.Len(t, d.Changed, 1)
	assert.True(t, d.Changed[0].SourceChanged())
	assert.False(t, d.Changed[0].SignatureChanged())
}

func TestCompareSortsEachListByName(t *testing.T) {
	changedF := `{"name": "example.com/p.F", "kind": "func", "signature": "func F()", "source_hash": "sha256:aa11", "callers": []}`
	changedG := `{"name": "example.com/p.G", "kind": "func", "signature": "func G(n int)", "source_hash": "sha256:bb22", "callers": []}`
	symA := `{"name": "example.com/p.A", "kind": "func", "signature": "func A()", "source_hash": "sha256:ee55", "callers": []}`
	symZ := `{"name": "example.com/p.Z", "kind": "func", "signature": "func Z()", "source_hash": "sha256:ff66", "callers": []}`

	d := mustParse(t, symG, symF, symZ, symA).Compare(mustParse(t, changedG, changedF, symH, symB))

	names := func(syms []Symbol) []string {
		var out []string
		for _, s := range syms {
			out = append(out, s.Name)
		}
		return out
	}
	assert.Equal(t, []string{"example.com/p.B", "example.com/p.H"}, names(d.Added))
	assert.Equal(t, []string{"example.com/p.A", "example.com/p.Z"}, names(d.Removed))
	require.Len(t, d.Changed, 2)
	assert.Equal(t, "example.com/p.F", d.Changed[0].New.Name)
	assert.Equal(t, "example.com/p.G", d.Changed[1].New.Name)
}

func TestDiffFilesRefusesATableThatIsNotWellFormed(t *testing.T) {
	noKind := `{"name": "example.com/p.G", "signature": "func G()", "source_hash": "h", "callers": []}`
	good := []byte(table(symF))
	bad := []byte(table(symF, noKind))

	d, ds, failed := DiffFiles("old.json", good, "new.json", bad)
	assert.Equal(t, Diff{}, d)
	require.NotEmpty(t, ds)
	for _, x := range ds {
		assert.Equal(t, "new.json", x.Pos.Path)
	}
	assert.Equal(t, []string{"new.json"}, failed)

	d, ds, failed = DiffFiles("old.json", bad, "new.json", good)
	assert.Equal(t, Diff{}, d)
	require.NotEmpty(t, ds)
	for _, x := range ds {
		assert.Equal(t, "old.json", x.Pos.Path)
	}
	assert.Equal(t, []string{"old.json"}, failed)

	// The same bad table twice is reported once.
	_, ds, failed = DiffFiles("bad.json", bad, "bad.json", bad)
	assert.Equal(t, []string{"bad.json"}, failed)
	once, _ := Parse("bad.json", bad)
	_, onceDs := Parse("bad.json", bad)
	assert.Nil(t, once)
	assert.Equal(t, onceDs, ds)
}

func TestDiffFilesDiffsTwoWellFormedTables(t *testing.T) {
	d, ds, failed := DiffFiles("old.json", []byte(table(symF)), "new.json", []byte(table(symF, symG)))

	assert.Empty(t, ds)
	assert.Empty(t, failed)
	require.Len(t, d.Added, 1)
	assert.Equal(t, "example.com/p.G", d.Added[0].Name)
}
