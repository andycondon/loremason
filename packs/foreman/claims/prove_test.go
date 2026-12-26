package claims_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/internal/symbols"
	"github.com/andycondon/loremason/packs/foreman/claims"
	"github.com/andycondon/loremason/packs/foreman/toolset"
)

const (
	proveGo = "package a\n\n// Run runs.\nfunc Run() {\n\tprintln(\"x\")  \n}\n\nfunc Stop() {}\n"
	proveMd = "# Top\n\n## Saving\n\nIt saves. \n\tTabbed.\n\n## Other\n\nNo.\n"
)

// sections is a stand-in for ctags: the sections of files, each a page, from
// its lines that start with # or ##.
func sections(files map[string]string) claims.ReadPlaces {
	return func(_ context.Context, names []string) (map[string][]symbols.Span, error) {
		spans := map[string][]symbols.Span{}
		for _, name := range names {
			lines := strings.Split(strings.TrimSuffix(files[name], "\n"), "\n")
			var found []symbols.Span
			for i, line := range lines {
				if !strings.HasPrefix(line, "#") {
					continue
				}
				if n := len(found); n > 1 {
					found[n-1].Last = i
				}
				found = append(found, symbols.Span{Name: line, First: i + 1, Last: len(lines)})
			}
			spans[name] = found
		}
		return spans, nil
	}
}

// prove proves claims about docs/page.md in a repo of the given files.
func prove(t *testing.T, files map[string]string, given ...claims.Given) (claims.Saved, error) {
	t.Helper()
	return proveWith(t, files, sections(files), given...)
}

func proveWith(t *testing.T, files map[string]string, readPlaces claims.ReadPlaces, given ...claims.Given) (claims.Saved, error) {
	t.Helper()
	repo := fstest.MapFS{"docs/page.md": {Data: []byte("# Page\n")}}
	for name, text := range files {
		repo[name] = &fstest.MapFile{Data: []byte(text)}
	}
	shipped, err := toolset.Shipped()
	require.NoError(t, err)
	return claims.Prove(t.Context(), "docs/page.md", given, repo, shipped, readPlaces)
}

func claim(proofs ...claims.Place) claims.Given {
	return claims.Given{Text: "It works.", Basis: "enforced", Proofs: proofs}
}

func lines(file string, first, last int) claims.Place {
	return claims.Place{File: file, First: first, Last: last}
}

// proofs proves one claim and returns its proofs.
func proofs(t *testing.T, files map[string]string, places ...claims.Place) []claims.Proof {
	t.Helper()
	saved, err := prove(t, files, claim(places...))
	require.NoError(t, err)
	require.Len(t, saved.Claims, 1)
	return saved.Claims[0].Proofs
}

func TestProveHoldsTheLinesAndTheNameAroundThem(t *testing.T) {
	files := map[string]string{"a.go": proveGo, "b.md": proveMd, "go.mod": "module x\n"}
	for name, tc := range map[string]struct {
		place       claims.Place
		lines, want string
	}{
		"a function in a Go file":                  {lines("a.go", 5, 5), "\tprintln(\"x\")  ", "Run"},
		"a section under a heading":                {lines("b.md", 5, 6), "It saves. \n\tTabbed.", "## Saving"},
		"blank lines at either end don't count":    {lines("a.go", 7, 8), "\nfunc Stop() {}", "Stop"},
		"nothing around the lines":                 {lines("a.go", 1, 4), "package a\n\n// Run runs.\nfunc Run() {", ""},
		"a file of the go toolset that isn't code": {lines("go.mod", 1, 1), "module x", ""},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, []claims.Proof{{File: tc.place.File, Name: tc.want, Lines: tc.lines}}, proofs(t, files, tc.place))
		})
	}
}

func TestProveCountsThePlacesOfTheLinesUnderTheirName(t *testing.T) {
	files := map[string]string{"a.go": "package a\n\nfunc Run() {\n\tone()\n\tone()\n\ttwo()\n}\n\nfunc Stop() {\n\ttwo()\n}\n"}
	assert.Equal(t, []claims.Proof{
		{File: "a.go", Name: "Run", Lines: "\tone()", Copies: 2},
		{File: "a.go", Name: "Run", Lines: "\ttwo()"},
	}, proofs(t, files, lines("a.go", 5, 5), lines("a.go", 6, 6)))
}

func TestProveKeepsEachProofOfAClaim(t *testing.T) {
	got := proofs(t, map[string]string{"a.go": proveGo, "b.md": proveMd}, lines("b.md", 10, 10), lines("a.go", 8, 8))
	assert.Equal(t, []claims.Proof{
		{File: "b.md", Name: "## Other", Lines: "No."},
		{File: "a.go", Name: "Stop", Lines: "func Stop() {}"},
	}, got)
}

func TestProveKeepsTheLinesOfAFileNoToolsetCovers(t *testing.T) {
	got := proofs(t, map[string]string{"run.sh": "a\nb\nc\n"}, lines("run.sh", 2, 3))
	assert.Equal(t, []claims.Proof{{File: "run.sh", Lines: "b\nc"}}, got)
}

func TestProveKeepsLineBreaksAsTheyAre(t *testing.T) {
	files := map[string]string{"a.go": "package a\r\n\r\nfunc Run() {\r\n}\r\n", "end.txt": "a\nlast"}
	assert.Equal(t, []claims.Proof{{File: "a.go", Name: "Run", Lines: "func Run() {\r\n}"}},
		proofs(t, files, lines("a.go", 3, 4)))
	assert.Equal(t, []claims.Proof{{File: "end.txt", Lines: "last"}}, proofs(t, files, lines("end.txt", 2, 2)))
}

func TestProveTakesAWholeFileAsProof(t *testing.T) {
	whole := claims.Place{File: "a.js", Whole: true}
	for _, text := range []string{"one\n", "two\n"} {
		sum := sha256.Sum256([]byte(text))
		assert.Equal(t, []claims.Proof{{File: "a.js", Hash: hex.EncodeToString(sum[:])[:16]}},
			proofs(t, map[string]string{"a.js": text}, whole))
	}
}

func TestProveKeepsHowStrongTheProofIs(t *testing.T) {
	for _, basis := range []claims.Basis{claims.Enforced, claims.Told, claims.Observed} {
		g := claim(lines("a.txt", 1, 1))
		g.Basis = string(basis)
		saved, err := prove(t, map[string]string{"a.txt": "a\n"}, g)
		require.NoError(t, err)
		assert.Equal(t, "docs/page.md", saved.Page)
		assert.Equal(t, basis, saved.Claims[0].Basis)
		assert.Equal(t, "It works.", saved.Claims[0].Text)
	}
}

func TestProveRefusesAFaultyClaim(t *testing.T) {
	files := map[string]string{"dir/a.txt": "a\n \n\t\nb\n", "empty.txt": ""}
	ok := lines("dir/a.txt", 1, 1)
	with := func(basis string) claims.Given {
		g := claim(ok)
		g.Basis = basis
		return g
	}
	for name, tc := range map[string]struct {
		given claims.Given
		want  string
	}{
		"no text":      {claims.Given{Text: " ", Basis: "told", Proofs: []claims.Place{ok}}, `claim 1 (""): the claim has no text`},
		"no proof":     {claim(), `claim 1 ("It works."): the claim has no proof`},
		"no basis":     {with(""), `claim 1 ("It works."): the basis is ""; write enforced, told or observed`},
		"wrong basis":  {with("sure"), `the basis is "sure"; write enforced, told or observed`},
		"no file":      {claim(lines("", 1, 1)), `claim 1 ("It works."): a proof names no file`},
		"not there":    {claim(lines("no.txt", 1, 1)), `claim 1 ("It works."), no.txt: the file isn't there`},
		"a folder":     {claim(claims.Place{File: "dir", Whole: true}), "dir: is a folder"},
		"outside":      {claim(lines("../a.txt", 1, 1)), "../a.txt: isn't a path inside the repo"},
		"absolute":     {claim(lines("/etc/hosts", 1, 1)), "/etc/hosts: isn't a path inside the repo"},
		"past the end": {claim(lines("dir/a.txt", 4, 5)), "dir/a.txt: it doesn't have lines 4-5; its lines count from 1 to 4"},
		"line 0":       {claim(lines("dir/a.txt", 0, 1)), "it doesn't have lines 0-1"},
		"empty file":   {claim(lines("empty.txt", 1, 1)), "it doesn't have lines 1-1"},
		"reversed":     {claim(lines("dir/a.txt", 4, 1)), "lines 4-1 are reversed"},
		"all blank":    {claim(lines("dir/a.txt", 2, 3)), "lines 2-3 are all blank"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := prove(t, files, tc.given)
			require.ErrorContains(t, err, tc.want)
		})
	}
}

func TestProveReportsAllFaultyClaimsTogether(t *testing.T) {
	files := map[string]string{"a.txt": "a\n"}
	_, err := prove(t, files, claim(), claim(lines("a.txt", 1, 1)), claim(lines("no.txt", 1, 1)))
	require.Error(t, err)
	assert.Equal(t, `claim 1 ("It works."): the claim has no proof`+"\n"+
		`claim 3 ("It works."), no.txt: the file isn't there`, err.Error())
}

func TestProveRefusesAPageThatIsNotAMarkdownFile(t *testing.T) {
	shipped, err := toolset.Shipped()
	require.NoError(t, err)
	repo := fstest.MapFS{"docs/a.txt": {Data: []byte("a\n")}}
	for page, want := range map[string]string{
		"docs/no.md": "page docs/no.md: the file isn't there",
		"docs/a.txt": "page docs/a.txt: isn't a .md file",
		"docs":       "page docs: is a folder",
		"../a.md":    "page ../a.md: isn't a path inside the repo",
	} {
		_, err := claims.Prove(t.Context(), page, nil, repo, shipped, nil)
		assert.ErrorContains(t, err, want, page)
	}
}

func TestProveReadsTheFilesThatNeedANameOnce(t *testing.T) {
	files := map[string]string{"a.js": "function a() {\n  go()\n}\n", "b.md": "# B\n", "c.js": "x\n", "d.go": proveGo}
	var calls [][]string
	saved, err := proveWith(t, files,
		func(_ context.Context, names []string) (map[string][]symbols.Span, error) {
			calls = append(calls, names)
			return map[string][]symbols.Span{"a.js": {{Name: "a", First: 1, Last: 3}}, "b.md": {{Name: "# B", First: 1, Last: 1}}}, nil
		},
		claim(lines("a.js", 2, 2), lines("b.md", 1, 1), lines("d.go", 5, 5)),
		claim(lines("a.js", 1, 1), claims.Place{File: "c.js", Whole: true}),
	)
	require.NoError(t, err)
	assert.Equal(t, [][]string{{"a.js", "b.md"}}, calls)
	assert.Equal(t, "a", saved.Claims[0].Proofs[0].Name)
	assert.Equal(t, "# B", saved.Claims[0].Proofs[1].Name)
	assert.Equal(t, "Run", saved.Claims[0].Proofs[2].Name)
	assert.Equal(t, "a", saved.Claims[1].Proofs[0].Name)
}

func TestProveReturnsTheErrorOfReadingPlaces(t *testing.T) {
	broken := errors.New("no ctags")
	_, err := proveWith(t, map[string]string{"a.js": "a\n"},
		func(context.Context, []string) (map[string][]symbols.Span, error) { return nil, broken },
		claim(lines("a.js", 1, 1)))
	require.ErrorIs(t, err, broken)
}
