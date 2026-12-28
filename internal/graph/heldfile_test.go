package graph

import (
	"strconv"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/testws/coretypes"
	"github.com/andycondon/loremason/schema"
)

const goodSum = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func TestNodeHeldFile(t *testing.T) {
	g := load(t,
		file("art_2b4cdf", "kind: file", "path: sheets/a.pdf", "sha256: "+goodSum),
	)
	h, ok := g.Node("art_2b4cdf").HeldFile()
	if !ok {
		t.Fatal("an artifact with a path isn't held")
	}
	if h.Node != g.Node("art_2b4cdf") || h.Path != "sheets/a.pdf" || h.SHA256 != goodSum || !h.SumSet {
		t.Errorf("HeldFile = %+v", h)
	}
	if h.PathField != "path" || h.SumField != "sha256" {
		t.Errorf("fields = %q, %q", h.PathField, h.SumField)
	}
	if h.PathAt.Path != g.Node("art_2b4cdf").File.Path {
		t.Errorf("PathAt.Path = %q", h.PathAt.Path)
	}
	// file() writes id, title, kind, path, sha256: lines 2, 3, 4, 5, 6.
	if h.PathAt.Line != 5 || h.SumAt.Line != 6 {
		t.Errorf("PathAt line %d, SumAt line %d, want 5 and 6", h.PathAt.Line, h.SumAt.Line)
	}
	if h.SumAt.Path != h.PathAt.Path {
		t.Errorf("SumAt.Path = %q, PathAt.Path = %q", h.SumAt.Path, h.PathAt.Path)
	}
}

func TestHeldFileWithoutChecksum(t *testing.T) {
	g := load(t, file("art_2b4cdf", "kind: file", "path: sheets/a.pdf"))
	h, ok := g.Node("art_2b4cdf").HeldFile()
	if !ok || h.SumSet || h.SHA256 != "" {
		t.Fatalf("HeldFile = %+v, %v", h, ok)
	}
	if h.SumAt != h.PathAt {
		t.Errorf("SumAt = %+v, want PathAt %+v", h.SumAt, h.PathAt)
	}
}

func TestHeldFileWithEmptyChecksum(t *testing.T) {
	g := load(t, file("art_2b4cdf", "kind: file", "path: sheets/a.pdf", `sha256: ""`))
	h, ok := g.Node("art_2b4cdf").HeldFile()
	if !ok || !h.SumSet || h.SHA256 != "" {
		t.Fatalf("HeldFile = %+v, %v", h, ok)
	}
	if h.SumAt.Line != h.PathAt.Line+1 {
		t.Errorf("SumAt line %d, PathAt line %d", h.SumAt.Line, h.PathAt.Line)
	}
}

func TestHeldFileDependsOnlyOnThePath(t *testing.T) {
	g := load(t,
		file("art_2b4cdf", "kind: page", "url: https://example.com/a", "path: sheets/a.html"),
		file("art_7k3m9q", "kind: page", "url: https://example.com/b"),
	)
	if _, ok := g.Node("art_2b4cdf").HeldFile(); !ok {
		t.Error("a page artifact with a path isn't held")
	}
	if _, ok := g.Node("art_7k3m9q").HeldFile(); ok {
		t.Error("an artifact without a path is held")
	}
}

func TestHeldFileOfATypeWithNone(t *testing.T) {
	g := load(t, file("bel_7k3m9q"))
	if _, ok := g.Node("bel_7k3m9q").HeldFile(); ok {
		t.Error("a belief's type declares no held file, yet it is held")
	}
}

func TestHeldFileOfASubRecord(t *testing.T) {
	g := load(t,
		file("bel_7k3m9q", "support:", "  - {id: s1, evidence: ev_p4n2xa, direction: supports}"),
		file("ev_p4n2xa"),
	)
	bel := g.Node("bel_7k3m9q")
	ty := *bel.File.Type
	ty.HeldFile = &registry.HeldFileSpec{Path: "evidence", SHA256: "direction"}
	bel.File.Type = &ty
	sub := g.Node("bel_7k3m9q/s1")
	if sub == nil {
		t.Fatal("no sub-record")
	}
	if _, ok := sub.HeldFile(); ok {
		t.Error("a sub-record is held")
	}
}

// TestHeldFileFieldsComeFromTheType gives an artifact a type that names other
// fields, and expects those, not path and sha256, to be read.
func TestHeldFileFieldsComeFromTheType(t *testing.T) {
	g := load(t, file("art_2b4cdf", "kind: page", "url: sheets/a.html", "commit: abc1234", "path: ignored"))
	n := g.Node("art_2b4cdf")
	ty := *n.File.Type
	ty.HeldFile = &registry.HeldFileSpec{Path: "url", SHA256: "commit"}
	n.File.Type, n.File.Folder = &ty, &ty // Misplaced compares the two
	h, ok := n.HeldFile()
	if !ok {
		t.Fatal("not held")
	}
	if h.PathField != "url" || h.SumField != "commit" || h.Path != "sheets/a.html" || h.SHA256 != "abc1234" || !h.SumSet {
		t.Errorf("HeldFile = %+v", h)
	}
}

func TestHeldFilePathProblem(t *testing.T) {
	const colon = "a colon before the first / names a product, and product ids are " + ProductIDForm + "; a workspace path can't have one there"
	for _, c := range []struct{ path, want string }{
		{"sheets/a.pdf", ""},
		{"a.pdf", ""},
		{"a/b/c.d.pdf", ""},
		{".hidden/..x/a...", ""},
		{" a.pdf", "remove the spaces around the path"},
		{"a.pdf ", "remove the spaces around the path"},
		{"\ta.pdf", "remove the spaces around the path"},
		{" /a.pdf", "remove the spaces around the path"},
		{"/etc/passwd", "write it relative to the workspace root, without the leading /"},
		{`sheets\a.pdf`, "use / between folders"},
		{`/sheets\a.pdf`, "write it relative to the workspace root, without the leading /"},
		{"../a.pdf", "it leads outside the workspace"},
		{"a/../b.pdf", "it leads outside the workspace"},
		{"a/..", "it leads outside the workspace"},
		{"./a.pdf", "write it without ./"},
		{"a/./b.pdf", "write it without ./"},
		{"a//b.pdf", "remove the extra /"},
		{"a/", "remove the extra /"},
		{"./../a", "it leads outside the workspace"},
		{"iot:a/b", ""},
		{"iot:", "name a file after the product's colon"},
		{"iot:/x", "write it relative to the iot checkout root, without the leading /"},
		{"iot:../x", "it leads outside the iot checkout"},
		{"iot://x", "this is a URL, not a file path"},
		{"https://example.com/a.pdf", "this is a URL, not a file path"},
		{"IoT:x", colon},
		{"C:/x.pdf", colon},
		{"c:/x.pdf", colon},
		{`c:\x.pdf`, colon},
		{"iot:docs/a:b.pdf", ""},
		{"notes:v2.pdf", ""},
	} {
		product, rel := splitProduct(c.path)
		if got := (HeldFile{Path: c.path, Product: product, Rel: rel}).PathProblem(); got != c.want {
			t.Errorf("PathProblem(%q) = %q, want %q", c.path, got, c.want)
		}
	}
}

// SumWellFormed and the schema's sha256 pattern must agree, or a sum could be
// accepted here that the schema rejects, or the other way round.
func TestSumWellFormedAgreesWithTheSchema(t *testing.T) {
	sumSchema := coretypes.Registry().SubschemaAt(schema.BaseURL + "common.json#/$defs/sha256")
	for _, s := range []string{
		"",
		goodSum[:63],
		goodSum,
		goodSum + "0",
		strings.ToUpper(goodSum),
		"g" + goodSum[1:],
		strings.Repeat("a", 64),
		strings.Repeat("0", 64),
		goodSum[:63] + "\n",
		" " + goodSum[1:],
	} {
		got := HeldFile{SHA256: s}.SumWellFormed()
		if schemaOK := sumSchema.Validate(s) == nil; schemaOK != got {
			t.Errorf("%q: the schema says %v, SumWellFormed says %v", s, schemaOK, got)
		}
	}
	if !(HeldFile{SHA256: goodSum}).SumWellFormed() {
		t.Error("a true sum isn't well formed")
	}
}

// HeldFile's judgement of a blank path and the schema's line rule must agree,
// or a whitespace-only path could be neither held nor reported.
func TestBlankPathAgreesWithTheSchema(t *testing.T) {
	lineSchema := coretypes.Registry().SubschemaAt(schema.BaseURL + "common.json#/$defs/line")
	for _, p := range []string{"", " ", "\t", "\u00a0", "\u2003", "\v", "\u0085", "a.pdf"} {
		g, _ := loadFiles(t, map[string]string{"artifact/art_2b4cdf.md": file("art_2b4cdf", "kind: file", "path: "+strconv.Quote(p))})
		_, held := g.Node("art_2b4cdf").HeldFile()
		if blank := !held; blank != (lineSchema.Validate(p) != nil) {
			t.Errorf("%q: HeldFile blank = %v, the schema rejects = %v", p, blank, lineSchema.Validate(p) != nil)
		}
	}
}

func TestGraphHeldFiles(t *testing.T) {
	g := load(t,
		file("art_p4n2xa", "kind: file", "path: c.pdf"),
		file("art_2b4cdf", "kind: file", "path: a.pdf"),
		file("art_7k3m9q", "kind: page", "url: https://example.com/b"),
		file("bel_7k3m9q"),
		file("art_9w4hzd", "kind: file", "path: b.pdf"),
	)
	var want []string
	for _, f := range g.Files {
		if h, ok := f.Node.HeldFile(); ok {
			want = append(want, h.Node.ID)
		}
	}
	var got []string
	for _, h := range g.HeldFiles() {
		got = append(got, h.Node.ID)
	}
	if len(got) != 3 || strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("HeldFiles = %v, want %v, three in file order", got, want)
	}
}

func TestGraphHeldWithSum(t *testing.T) {
	other := strings.Repeat("0", 64)
	g := load(t,
		file("art_p4n2xa", "kind: file", "path: c.pdf", `sha256: "`+goodSum+`"`),
		file("art_2b4cdf", "kind: file", "path: a.pdf", `sha256: "`+other+`"`),
		file("art_7k3m9q", "kind: file", "path: none.pdf"),
		file("art_5r8tqz", "kind: file", "path: bad.pdf", `sha256: "abc"`),
		file("art_9w4hzd", "kind: file", "path: iot:b.pdf", `sha256: "`+goodSum+`"`),
	)
	var want, got []string
	for _, h := range g.HeldFiles() {
		if h.SHA256 == goodSum {
			want = append(want, h.Node.ID)
		}
	}
	for _, h := range g.HeldWithSum(goodSum) {
		got = append(got, h.Node.ID)
	}
	if len(got) != 2 || strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("HeldWithSum = %v, want %v, two in file order", got, want)
	}
	for _, sum := range []string{"", "abc"} {
		if held := g.HeldWithSum(sum); len(held) != 0 {
			t.Errorf("HeldWithSum(%q) = %d files, want none", sum, len(held))
		}
	}
}

func TestHeldFileOfOnlyWhitespaceHoldsNothing(t *testing.T) {
	for _, path := range []string{`" "`, `"  "`, `"\t"`} {
		// The schema's line rule reports the blank; this test is about HeldFile.
		g, _ := loadFiles(t, map[string]string{"artifact/art_2b4cdf.md": file("art_2b4cdf", "kind: file", "path: "+path)})
		if _, ok := g.Node("art_2b4cdf").HeldFile(); ok {
			t.Errorf("path %s is held", path)
		}
	}
}

func TestGraphHeldFilesSkipsAMisplacedFile(t *testing.T) {
	g, _ := loadFiles(t, map[string]string{
		"artifact/art_2b4cdf.md": file("art_2b4cdf", "kind: file", "path: a.pdf"),
		"task/art_7k3m9q.md":     file("art_7k3m9q", "kind: file", "path: b.pdf"),
	})
	var got []string
	for _, h := range g.HeldFiles() {
		got = append(got, h.Node.ID)
	}
	if strings.Join(got, ",") != "art_2b4cdf" {
		t.Errorf("HeldFiles = %v, want only art_2b4cdf", got)
	}
}

func TestProductID(t *testing.T) {
	for s, want := range map[string]bool{"iot": true, "a-1": true, "9x": true, "": false, "-a": false, "IoT": false, "a_b": false, "a.b": false} {
		if got := ProductID(s); got != want {
			t.Errorf("ProductID(%q) = %v, want %v", s, got, want)
		}
	}
}

func TestNodeHeldFileSplitsTheProduct(t *testing.T) {
	for _, c := range []struct{ path, product, rel string }{
		{"iot:a/b", "iot", "a/b"},
		{"a/b", "", "a/b"},
		{"iot:docs/a:b.pdf", "iot", "docs/a:b.pdf"},
		{"c:/x.pdf", "", "c:/x.pdf"},
		{`c:\x.pdf`, "", `c:\x.pdf`},
		{"https://example.com/a.pdf", "", "https://example.com/a.pdf"},
		{"iot://x", "", "iot://x"},
		{"ab:/x", "ab", "/x"},
	} {
		g := load(t, file("art_2b4cdf", "kind: file", "path: "+c.path))
		h, ok := g.Node("art_2b4cdf").HeldFile()
		if !ok || h.Product != c.product || h.Rel != c.rel || h.Path != c.path {
			t.Errorf("%q: HeldFile = %+v, %v", c.path, h, ok)
		}
	}
}

func TestHeldFileExample(t *testing.T) {
	if got := (HeldFile{}).Example(); got != "datasheets/x.pdf" {
		t.Errorf("workspace example = %q", got)
	}
	if got := (HeldFile{Product: "iot"}).Example(); got != "iot:docs/x.pdf" {
		t.Errorf("product example = %q", got)
	}
}
