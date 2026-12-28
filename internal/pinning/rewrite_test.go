package pinning

import (
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/record"
	"github.com/andycondon/loremason/internal/testws"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---- Rewrite ----

const rewriteTask = `---
id: task_9w4hzd
# the title is what lists show
title: Report unreadable files # keep it short
status: accepted
part_of: [] # not placed yet
created: 2026-11-22
---

## Intent

Say which file could not be read.

## Scope

The reader.

## Value

Nobody hunts for the file.

## Acceptance criteria

- The error names the file.
`

const rest = "\n## Scope\n\nThe reader.\n\n## Value\n\nNobody hunts for the file.\n\n## Acceptance criteria\n\n- The error names the file.\n"

const newText = "## Intent\n\nSay which file, and why.\n" + rest

// rewriteWorkspace is a task that a plan pins, synced.
func rewriteWorkspace(t *testing.T) *testws.Workspace {
	t.Helper()
	w := testws.New(t, map[string]string{"task/task_9w4hzd.md": rewriteTask, "plan/plan_k2x8wd.md": hollowPlan})
	sync(t, w)
	return w
}

func tryRewrite(t *testing.T, w *testws.Workspace, id string, values map[string]record.Out, body string, breaking bool) (*Plan, error) {
	t.Helper()
	res := checked(t, w)
	n, err := res.Graph.Lookup(id)
	require.NoError(t, err)
	p, err := Rewrite(n, values, body, breaking, res.Broken(), today, "")
	if err != nil {
		return nil, err
	}
	require.NoError(t, Apply(w.Root, p))
	return p, nil
}

func said(p *Plan) string {
	var lines []string
	for _, a := range p.Actions {
		lines = append(lines, a.String())
	}
	return strings.Join(lines, "\n")
}

func TestRewriteOpensARevisionOnASealedRecord(t *testing.T) {
	for _, breaking := range []bool{false, true} {
		t.Run(revisionKind(breaking), func(t *testing.T) {
			w := rewriteWorkspace(t)
			values := map[string]record.Out{"title": record.Str("Report bad files"), "progress": record.Str("in_progress")}

			p, err := tryRewrite(t, w, "task_9w4hzd", values, newText, breaking)

			require.NoError(t, err)
			assert.Contains(t, said(p), "open revision 2 ("+revisionKind(breaking)+")")
			assert.Contains(t, said(p), "replace the text")
			got := w.Read("task/task_9w4hzd.md")
			for _, line := range []string{"# the title is what lists show\n", "title: Report bad files # keep it short\n", "status: accepted\n", "part_of: [] # not placed yet\n", "progress: in_progress\n", "---\n\n" + newText} {
				assert.Contains(t, got, line)
			}
			assert.NotContains(t, got, "could not be read")
			assert.True(t, strings.HasSuffix(got, newText), got)
			n := checked(t, w).Graph.Node("task_9w4hzd")
			require.Len(t, n.Revisions, 2)
			assert.Equal(t, breaking, n.Revisions[1].Breaking)
			sync(t, w)
			if !breaking {
				assert.Empty(t, problems(t, w))
			}
		})
	}
}

func TestRewriteOpensARevisionOnAQuotedRecord(t *testing.T) {
	w := testws.New(t, map[string]string{"finding/fnd_k3m9qx.md": quotedFinding, "evidence/ev_p4n2xa.md": quote})
	sync(t, w)

	p, err := tryRewrite(t, w, "fnd_k3m9qx", nil, "Second thoughts.\n", false)

	require.NoError(t, err)
	assert.Contains(t, said(p), "open revision 2 (non-breaking)")
	sync(t, w)
	assert.Len(t, checked(t, w).Graph.Node("fnd_k3m9qx").Revisions, 2)
	assert.Empty(t, problems(t, w))
}

func TestRewriteEditsAnUnsealedRecordInPlace(t *testing.T) {
	w := testws.New(t, map[string]string{"task/task_9w4hzd.md": strings.Replace(rewriteTask, "status: accepted", "status: proposed", 1)})
	sync(t, w)

	p, err := tryRewrite(t, w, "task_9w4hzd", nil, newText, true)

	require.NoError(t, err)
	assert.NotContains(t, said(p), "revision")
	assert.Contains(t, said(p), "replace the text")
	sync(t, w)
	assert.Len(t, checked(t, w).Graph.Node("task_9w4hzd").Revisions, 1)
	assert.Contains(t, w.Read("task/task_9w4hzd.md"), newText)
	assert.Empty(t, problems(t, w))
}

func TestRewriteMakesAnOpenRevisionBreakingAndNeverBack(t *testing.T) {
	w := rewriteWorkspace(t)
	_, err := tryRewrite(t, w, "task_9w4hzd", nil, newText, false)
	require.NoError(t, err)
	// Nothing syncs, so revision 2 stays open.

	p, err := tryRewrite(t, w, "task_9w4hzd", nil, "## Intent\n\nSay nothing.\n"+rest, true)

	require.NoError(t, err)
	assert.Contains(t, said(p), "make revision 2, still open, breaking")
	n := checked(t, w).Graph.Node("task_9w4hzd")
	require.Len(t, n.Revisions, 2)
	assert.True(t, n.Revisions[1].Breaking)

	_, err = tryRewrite(t, w, "task_9w4hzd", nil, newText, false)
	require.NoError(t, err)
	assert.True(t, checked(t, w).Graph.Node("task_9w4hzd").Revisions[1].Breaking)
}

func TestRewriteWithTheSameContentPlansNothing(t *testing.T) {
	w := rewriteWorkspace(t)
	before := w.Read("task/task_9w4hzd.md")
	values := map[string]record.Out{"title": record.Str("Report unreadable files"), "part_of": record.List()}

	p, err := tryRewrite(t, w, "task_9w4hzd", values, "## Intent\n\nSay which file could not be read.\n"+rest, true)

	require.NoError(t, err)
	assert.Empty(t, p.Actions)
	assert.Equal(t, before, w.Read("task/task_9w4hzd.md"))
}

func TestRewritePutsALockedRecordsStatusBack(t *testing.T) {
	w := prdWorkspace(t, "accepted")

	p, err := tryRewrite(t, w, "req_a1a1a1", map[string]record.Out{"statement": record.Str("Something else")}, "", false)

	require.NoError(t, err)
	assert.Contains(t, said(p), "status accepted -> proposed")
	assert.Equal(t, "proposed", w.Node("prd_a1a1a1").Status())
	sync(t, w)
	assert.Empty(t, problems(t, w))
}

func TestRewriteRefusesAndWritesNothing(t *testing.T) {
	for _, c := range []struct {
		name, old, new, want string
	}{
		{"a file with errors", "status: accepted", "status: nonsense", "has errors"},
		{"a meaning that changed under a pin", "could not be read", "was skipped", "has errors"},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := rewriteWorkspace(t)
			w.Edit("task/task_9w4hzd.md", c.old, c.new)
			before := w.Read("task/task_9w4hzd.md")

			_, err := tryRewrite(t, w, "task_9w4hzd", nil, newText, false)

			assert.ErrorContains(t, err, c.want)
			assert.Equal(t, before, w.Read("task/task_9w4hzd.md"))
		})
	}
}
