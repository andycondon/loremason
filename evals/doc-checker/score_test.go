package main

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// caseOf is a made-up case with n answers, A1 to An.
func caseOf(name string, n int) evalCase {
	c := evalCase{Name: name, Prompt: "check " + name, Model: "model-of-" + name}
	for i := 1; i <= n; i++ {
		c.Answers = append(c.Answers, answer{ID: fmt.Sprintf("A%d", i), Truth: "it opens"})
	}
	return c
}

func foundReport(ids ...string) report {
	return report{Says: "a mistake", Verdict: verdictFound, Answers: ids}
}

func TestARealMistakeThatIsntInTheAnswers(t *testing.T) {
	s, err := scoreRun(caseOf("gates", 3), 10, []report{
		foundReport("A1"),
		{Says: "real, and not in the answers", Verdict: verdictUncounted},
		{Says: "not so", Verdict: verdictUntrue},
	})

	require.NoError(t, err)
	assert.Equal(t, score{Found: 1, Of: 3, Untrue: 1, Tokens: 10}, s)
}

func TestAnAnswerFoundTwiceCountsOnce(t *testing.T) {
	s, err := scoreRun(caseOf("gates", 3), 10, []report{foundReport("A1", "A2"), foundReport("A2")})

	require.NoError(t, err)
	assert.Equal(t, score{Found: 2, Of: 3, Tokens: 10}, s)
}

func TestScoreRunRefuses(t *testing.T) {
	for _, row := range []struct {
		scenario string
		report   report
		says     string
	}{
		{"an unknown verdict", report{Verdict: "maybe"}, `unknown verdict "maybe"`},
		{"no verdict", report{}, `unknown verdict ""`},
		{"found with no answer", foundReport(), "names no answer"},
		{"an answer the case doesn't have", foundReport("A1", "A9"), `no answer "A9"`},
		{"uncounted with answers", report{Verdict: verdictUncounted, Answers: []string{"A1"}}, "uncounted, but it names answers"},
		{"untrue with answers", report{Verdict: verdictUntrue, Answers: []string{"A1"}}, "untrue, but it names answers"},
	} {
		t.Run(row.scenario, func(t *testing.T) {
			_, err := scoreRun(caseOf("gates", 3), 10, []report{foundReport("A1"), row.report})

			require.ErrorContains(t, err, "report 2: ")
			assert.ErrorContains(t, err, row.says)
		})
	}
}
