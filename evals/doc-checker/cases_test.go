package main

import (
	"maps"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	madeUpSettings = "title: a made-up case\npage: docs/gates.md\nversions: [aaa]\nprompt: check it\n"
	madeUpRecheck  = "title: a made-up case\npage: docs/gates.md\nversions: [aaa, bbb]\nprompt: check it\n"
	madeUpPage     = "A test page.\n" + pageSeparator + "\n# Gates\n"
	madeUpAnswers  = answersMark + "\nanswers:\n  - id: A1\n    truth: it opens\n"
)

// madeUp is the files of one whole case, gates, with changes made to them: an
// empty text removes the file.
func madeUp(changes map[string]string) fstest.MapFS {
	texts := map[string]string{caseFile: madeUpSettings, pageFile: madeUpPage, answersFile: madeUpAnswers}
	maps.Copy(texts, changes)
	files := fstest.MapFS{}
	for name, text := range texts {
		if text != "" {
			files["gates/"+name] = &fstest.MapFile{Data: []byte(text)}
		}
	}
	return files
}

func TestReadCasesRefuses(t *testing.T) {
	for _, row := range []struct {
		scenario   string
		file, text string // the file changed, and what it holds; "" removes it
		says       string
	}{
		{"a page without its separator", pageFile, "# Gates\n", "page.txt: no mark"},
		{"a page with nothing before the separator", pageFile, pageSeparator + "\n# Gates\n", "page.txt: no mark: nothing before"},
		{"a page with nothing after its mark", pageFile, "A test page.\n" + pageSeparator + "\n", "page.txt: no page after the mark"},
		{"no page file", pageFile, "", "page.txt: "},
		{"answers without their mark", answersFile, "answers:\n  - id: A1\n    truth: it opens\n", "answers.yaml: no mark"},
		{"an unknown key in the case", caseFile, madeUpSettings + "colour: red\n", "field colour not found"},
		{"an unknown key in the answers", answersFile, madeUpAnswers + "    colour: red\n", "field colour not found"},
		{"no title", caseFile, "page: docs/gates.md\nversions: [aaa]\nprompt: check it\n", "case.yaml: no title"},
		{"no page", caseFile, "title: a\nversions: [aaa]\nprompt: check it\n", "case.yaml: no page"},
		{"no prompt", caseFile, "title: a\npage: docs/gates.md\nversions: [aaa]\n", "case.yaml: no prompt"},
		{"no answer", answersFile, answersMark + "\n", "answers.yaml: no answer"},
		{"an answer with no id", answersFile, answersMark + "\nanswers:\n  - truth: it opens\n", "answers.yaml: answer 1 has no id"},
		{"an answer with no truth", answersFile, answersMark + "\nanswers:\n  - id: A1\n", "answers.yaml: answer A1 has no truth"},
		{"an id used twice", answersFile, madeUpAnswers + "  - id: A1\n    truth: it shuts\n", "answers.yaml: id A1 is used twice"},
		{"no version", caseFile, "title: a\npage: docs/gates.md\nprompt: check it\n", "case.yaml: 0 versions"},
		{"three versions", caseFile, "title: a\npage: docs/gates.md\nversions: [a, b, c]\nprompt: check it\n", "case.yaml: 3 versions"},
		{"two versions without claims", caseFile, madeUpRecheck, "claims.yaml: two versions need claims"},
		{"claims with one version", claimsFile, "claims: []\n", "claims.yaml: claims need two versions"},
	} {
		t.Run(row.scenario, func(t *testing.T) {
			_, err := readCases(madeUp(map[string]string{row.file: row.text}))

			require.Error(t, err)
			assert.Contains(t, err.Error(), "case gates: ")
			assert.Contains(t, err.Error(), row.says)
		})
	}
}

func TestReadCasesGivesAPageWithoutItsMark(t *testing.T) {
	page := "\n# Gates  \r\n\n" + pageSeparator + "\nshut\n\n"

	cases, err := readCases(madeUp(map[string]string{pageFile: "A test page.\nLeave it.\n" + pageSeparator + "\n" + page}))

	require.NoError(t, err)
	require.Len(t, cases, 1)
	assert.Equal(t, page, cases[0].PageText)
}
