package registry

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The agents name the task sections they read as `## Name`. This test keeps
// those names in agreement with the task type's sections in schema/types.yaml.
var agentSectionName = regexp.MustCompile("`## ([^`]+)`")

// TestAgentsNameTheTaskSections fails if an agent names a section the task
// type doesn't have, or doesn't name the sections a task is specified by.
func TestAgentsNameTheTaskSections(t *testing.T) {
	sections := typ(t, "task").Sections
	for _, name := range []string{"implementer", "planner"} {
		t.Run(name, func(t *testing.T) {
			body, err := os.ReadFile(filepath.Join("..", "..", "plugins", "foreman", "agents", name+".md"))
			if err != nil {
				t.Fatal(err)
			}
			var named []string
			for _, m := range agentSectionName.FindAllStringSubmatch(string(body), -1) {
				section := strings.TrimSpace(m[1])
				named = append(named, section)
				if !slices.ContainsFunc(sections, func(s string) bool {
					return strings.EqualFold(strings.TrimSpace(s), section)
				}) {
					t.Errorf("plugins/foreman/agents/%s.md names %q, which the task type doesn't have (task sections: %s)", name, section, strings.Join(sections, ", "))
				}
			}
			if len(named) == 0 {
				t.Fatalf("plugins/foreman/agents/%s.md names no task sections", name)
			}
			for _, required := range []string{"Intent", "Scope", "Acceptance criteria"} {
				if !slices.ContainsFunc(named, func(s string) bool { return strings.EqualFold(s, required) }) {
					t.Errorf("plugins/foreman/agents/%s.md doesn't name the task's %q section", name, required)
				}
			}
		})
	}

	// The template writes Notes, but the task type doesn't require it.
	allowed := append([]string{"Notes"}, typ(t, "task").Sections...)
	for _, file := range []string{
		"plugins/foreman/agents/task-drafter.md",
		"plugins/foreman/agents/task-reviewer.md",
		"plugins/core/skills/new-task/SKILL.md",
		"plugins/foreman/skills/draft-task/SKILL.md",
		"plugins/foreman/skills/review-task/SKILL.md",
	} {
		t.Run(file, func(t *testing.T) {
			body, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(file)))
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range agentSectionName.FindAllStringSubmatch(string(body), -1) {
				section := strings.TrimSpace(m[1])
				if !slices.ContainsFunc(allowed, func(s string) bool {
					return strings.EqualFold(strings.TrimSpace(s), section)
				}) {
					t.Errorf("%s names %q, which the task type doesn't have (task sections: %s, plus Notes)", file, section, strings.Join(typ(t, "task").Sections, ", "))
				}
			}
		})
	}
}

// The part type's Ratings guide line is the one rule for the label on each
// Ratings value. The two agents that apply it state its label sentences
// word for word. This test checks that each agent contains the guide line's
// label sentences word for word; it can't catch a contradicting sentence
// added elsewhere.
func TestPartAgentsStateTheRatingsLabelRule(t *testing.T) {
	guide := typ(t, "part").Body
	start := strings.Index(guide, "The label is what the sheet prints")
	end := strings.Index(guide, "A note follows in brackets")
	if start < 0 || end < start {
		t.Fatal("the part type's Ratings guide line has no label sentences")
	}
	rule := strings.TrimSpace(guide[start:end])
	for _, name := range []string{"part-intake", "part-spot-check"} {
		t.Run(name, func(t *testing.T) {
			body, err := os.ReadFile(filepath.Join("..", "..", "plugins", "core", "agents", name+".md"))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(body), rule) {
				t.Errorf("plugins/core/agents/%s.md doesn't state the Ratings guide line's label sentences word for word:\n%s", name, rule)
			}
		})
	}
}

// agentFile returns the description and the body of foreman's
// agents/<name>.md. The frontmatter is the lines between the first two `---`
// lines.
func agentFile(t *testing.T, name string) (description, body string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "plugins", "foreman", "agents", name+".md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if !strings.HasPrefix(text, "---\n") {
		t.Fatalf("plugins/foreman/agents/%s.md has no frontmatter", name)
	}
	front, body, ok := strings.Cut(text[len("---\n"):], "\n---\n")
	if !ok {
		t.Fatalf("plugins/foreman/agents/%s.md has no end to its frontmatter", name)
	}
	for _, line := range strings.Split(front, "\n") {
		if value, ok := strings.CutPrefix(line, "description:"); ok {
			return strings.TrimSpace(value), body
		}
	}
	t.Fatalf("plugins/foreman/agents/%s.md has no description line", name)
	return "", ""
}

// TestAgentsGateOnTheTaskStatus fails if the planner or implementer stops checking the task's status with mason gate before it plans or builds.
func TestAgentsGateOnTheTaskStatus(t *testing.T) {
	const noReread = "Don't read the task with `mason show` or `gh issue view`."
	for _, name := range []string{"planner", "implementer"} {
		t.Run(name, func(t *testing.T) {
			description, body := agentFile(t, name)
			for _, want := range []string{"mason gate", "### Refused"} {
				if !strings.Contains(body, want) {
					t.Errorf("plugins/foreman/agents/%s.md doesn't contain %q", name, want)
				}
			}
			for _, want := range []string{"Refuses a task that isn't accepted", "task record", "code model isn't accepted or needs a re-check"} {
				if !strings.Contains(description, want) {
					t.Errorf("plugins/foreman/agents/%s.md description doesn't contain %q", name, want)
				}
			}
			// The line after gate's message covers the code model, not only
			// "accepted and has a task record".
			_, refused, _ := strings.Cut(body, "### Refused\n")
			refusal := ""
			if rl := strings.SplitN(refused, "\n", 3); len(rl) > 1 {
				refusal = rl[1]
			}
			if !strings.Contains(refusal, "lets it through") || !strings.Contains(refusal, "code model") || !strings.Contains(refusal, "re-check") ||
				strings.HasSuffix(strings.TrimSpace(refusal), "only once it is accepted and has a task record.") {
				t.Errorf("plugins/foreman/agents/%s.md refusal line doesn't cover the code model: %q", name, refusal)
			}
			rest := strings.ReplaceAll(description+"\n"+body, noReread, "")
			if strings.Contains(rest, "gh issue view") {
				t.Errorf("plugins/foreman/agents/%s.md tells the agent to read the task with gh issue view", name)
			}
			if strings.Contains(body, "holds only a stub") {
				t.Errorf("plugins/foreman/agents/%s.md still has the promoted-task stub rule", name)
			}
			if name != "planner" {
				return
			}
			// The brief block: from the B1 id line to the next line of three backticks.
			lines := strings.Split(body, "\n")
			start := slices.Index(lines, "id:          B1")
			if start < 0 {
				t.Fatalf("plugins/foreman/agents/%s.md has no brief block starting at its id: B1 line", name)
			}
			end := slices.Index(lines[start:], "```")
			if end < 0 {
				t.Fatalf("plugins/foreman/agents/%s.md has no end to its brief block", name)
			}
			block := lines[start : start+end]
			for _, prefix := range []string{"task:", "workspace:", "may change:", "copy:", "check:"} {
				if !slices.ContainsFunc(block, func(line string) bool { return strings.HasPrefix(line, prefix) }) {
					t.Errorf("plugins/foreman/agents/%s.md brief block has no %q line", name, prefix)
				}
			}
		})
	}
}

// TestReviewerIsGenericAndLensesCarryTheChecks fails if the core reviewer
// holds a check for one domain, or a lens forks (a fork into a missing agent
// runs a general agent without a word), skips the core check (a pack's lens
// only; the core's own lens has the reviewer at hand), or drops a check of
// its checklist.
func TestReviewerIsGenericAndLensesCarryTheChecks(t *testing.T) {
	read := func(rel string) string {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	reviewer := read("plugins/core/agents/reviewer.md")
	for _, code := range []string{"types.yaml", "Doc comments", "**Tests:**", "Untyped data", "untyped data"} {
		if strings.Contains(reviewer, code) {
			t.Errorf("the core reviewer still holds the code check %q", code)
		}
	}
	if !strings.Contains(reviewer, "If the brief gives a checklist, check every item and report each one, found or clean.") {
		t.Error("the core reviewer has no checklist rule")
	}
	for lens, l := range map[string]struct {
		inPack bool // a pack's lens says the core is missing and how to install it
		checks []string
	}{
		"plugins/foreman/skills/review-change/SKILL.md": {true, []string{"Untyped data past the boundary", "callers reaching through types", "where `types.yaml` could declare it", "would a test still pass without its rule", "true of today's code", "Each acceptance criterion of the task has a verification"}},
		"plugins/sparky/skills/review-design/SKILL.md":  {true, []string{"Every value cites its source", "the worst case is used, not the typical"}},
		"plugins/foreman/skills/review-code-model/SKILL.md": {true, []string{
			"Each scenario of the task, and each row of a Scenario Outline's examples, is proven by a test",
			"Cite file:line for each claim checked",
			"Each test the model names would fail without its change",
			"compiles and leaves the test suite passing",
			"Golden output the model adds or changes is deterministic",
			"no judgment call left",
			"follows the product repo's development guide",
			"mark that finding and its entry under Fixes `Contradicts <decision ID>`, give no text to paste in that entry",
		}},
		"plugins/core/skills/review-prd/SKILL.md": {false, []string{
			"Each accepted decision is covered by a requirement under the PRD",
			"covers nothing here, since it isn't accepted with the PRD",
			"Each requirement holds one outcome",
			"Each requirement's outcome can be tested",
			"Each requirement lands at one build step",
			"report this item as not checked, saying no build steps are named",
			"Each term is defined in one place",
			"Nothing commits to more than an accepted decision says",
			"No requirement contradicts an accepted decision",
			"No two accepted decisions conflict",
			"No requirement rests only on proposed or leaning decisions",
			"not taken in by the PRD",
			"Don't report a requirement the tech spec doesn't elaborate",
		}},
	} {
		body := read(lens)
		if strings.Contains(body, "context: fork") {
			t.Errorf("%s forks; a lens runs in the session", lens)
		}
		want := append([]string{"`loremason:reviewer`"}, l.checks...)
		if l.inPack {
			want = append(want, "claude plugin install loremason@loremason")
		}
		for _, w := range want {
			if !strings.Contains(body, w) {
				t.Errorf("%s doesn't contain %q", lens, w)
			}
		}
	}
}

// TestReviewPRDIsTheCoresLens checks what is particular to review-prd: the
// core ships it; it names nothing from a pack, not even a pack's skill (which
// the shared reference rules allow in the core), so it works with the core
// alone; it settles the round, refusing a fourth or one with no previous
// report, before it reads a record or starts the reviewer; and it carries the
// rules on which decisions count, the round-3 fixes and what it couldn't
// review. It proves the text is there and in that order, not how a session
// follows it.
func TestReviewPRDIsTheCoresLens(t *testing.T) {
	root := filepath.Join("..", "..")
	plugins := loadPlugins(t, root)
	i := slices.IndexFunc(plugins, func(p shippedPlugin) bool { return p.core })
	if i < 0 {
		t.Fatal("the marketplace marks no plugin as the core")
	}
	core := plugins[i]
	if !slices.Contains(core.skills, "review-prd") {
		t.Fatalf("the core ships the skills %q, want review-prd among them", core.skills)
	}
	raw, err := os.ReadFile(filepath.Join(core.dir, "skills", "review-prd", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	for _, r := range refs(body) {
		if r.owner != core.name {
			t.Errorf("review-prd names %s:%s, from a pack; it must work with the core alone", r.owner, r.name)
		}
	}
	// The round is settled, refusals and all, before the first record is read
	// and before the reviewer starts.
	order := []string{
		"## 1. Which round",
		"The cap of three review rounds is reached",
		"needs round <n - 1>'s report",
		"## 2. Gather the records",
		"`mason where <slug>`",
		"## 3. Run the reviewer",
		"`loremason:reviewer` agent on Opus",
	}
	at, prev := 0, "the start"
	for _, want := range order {
		j := strings.Index(body[at:], want)
		if j < 0 {
			t.Errorf("review-prd has no %q after %q; the round must be settled before any record is read or the reviewer starts", want, prev)
			continue
		}
		at, prev = at+j+len(want), want
	}
	for _, want := range []string{
		"nothing about why the author made their choices",
		"the accepted decisions its PRD or its initiative record `mentions`",
		"the exact text to paste in",
		"the fix names that choice, the records it touches and each option",
		"Verdict: ready",
		"Verdict: needs changes",
		"has no PRD",
		"`loremason:draft-prd`",
		"has no accepted decisions",
		"puts the PRD back to proposed",
		"say nothing about it",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("review-prd doesn't contain %q", want)
		}
	}
}

// TestDraftTechSpecIsCore checks what is particular to draft-tech-spec: the
// core ships it and its drafter; it names nothing from a pack, so it works
// with the core alone; it runs in the session, not as a fork, so it can refuse,
// warn and wait for the person before the drafter starts; it settles the
// initiative, refuses one with no PRD or with two tech specs, treats a tech
// spec in force that isn't proposed as settled, and confirms a revision of a
// sealed one before the drafter starts; and it records questions and decisions
// through the core's skills only once the person agrees, under the initiative
// drafted, without touching a settled tech spec. The drafter keeps the tech spec
// to what is shared, free of questions and options, and leaves the product
// repo unchanged. It proves the text is there and in that order, not how a
// session follows it.
func TestDraftTechSpecIsCore(t *testing.T) {
	root := filepath.Join("..", "..")
	plugins := loadPlugins(t, root)
	i := slices.IndexFunc(plugins, func(p shippedPlugin) bool { return p.core })
	if i < 0 {
		t.Fatal("the marketplace marks no plugin as the core")
	}
	core := plugins[i]
	if !slices.Contains(core.skills, "draft-tech-spec") {
		t.Fatalf("the core ships the skills %q, want draft-tech-spec among them", core.skills)
	}
	if !slices.Contains(core.agents, "tech-spec-drafter") {
		t.Fatalf("the core ships the agents %q, want tech-spec-drafter among them", core.agents)
	}
	read := func(rel string) string {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(core.dir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	skill := read("skills/draft-tech-spec/SKILL.md")
	agent := read("agents/tech-spec-drafter.md")
	for name, body := range map[string]string{"draft-tech-spec": skill, "tech-spec-drafter": agent} {
		for _, r := range refs(body) {
			if r.owner != core.name {
				t.Errorf("%s names %s:%s, from a pack; it must work with the core alone", name, r.owner, r.name)
			}
		}
	}
	if strings.Contains(skill, "context: fork") {
		t.Error("draft-tech-spec forks; it runs in the session so it can ask before the drafter starts")
	}
	order := []string{
		"## 1. Find the initiative",
		"ask the user which initiative",
		"no initiative has the slug `<slug>`",
		"## 2. Check what the initiative has",
		"has no PRD for a tech spec to elaborate",
		"isn't accepted yet",
		"Go on.",
		"**Two or more tech specs in force:** name them and stop",
		"**An accepted tech spec, or any other in force that isn't proposed**",
		"**With any pinned link in:**",
		"propose whether it is breaking",
		"Wait for the person to confirm",
		"**No tech spec in force:** the mode is `new`",
		"## 3. Run the drafter",
		"`loremason:tech-spec-drafter` agent on Opus",
		"## 4. Record what the person agrees to",
		"If the agent wrote nothing because the tech spec is sealed",
		"run the drafter again with that flag",
		"`loremason:capture-question`",
		"`loremason:record-decision`",
		"with `--part-of <slug>`",
		"**In `accepted` mode:** leave the tech spec unchanged",
		"## 5. Report",
		"for a tech spec written or revised, that it is `proposed`",
	}
	at, prev := 0, "the start"
	for _, want := range order {
		j := strings.Index(skill[at:], want)
		if j < 0 {
			t.Errorf("draft-tech-spec has no %q after %q", want, prev)
			continue
		}
		at, prev = at+j+len(want), want
	}
	for _, want := range []string{
		"model: opus",
		"disallowedTools: Write",
		"Only what two or more of the initiative's tasks share",
		"name each such thing in your report, with the task it belongs to",
		"at least one dense diagram",
		"`## Next steps`",
		"no open questions, no answers to questions, no options weighed and no \"Decided:\" labels",
		"a relative folder is read from the workspace root instead",
		"its product id isn't configured",
		"its product repo isn't on this machine",
		"its path doesn't exist in the product repo",
		"Change nothing in any product repo.",
		"Leave the status `proposed`.",
		"never write a second tech spec",
		"write nothing and run nothing that writes",
		"undo your edit and report it",
	} {
		if !strings.Contains(agent, want) {
			t.Errorf("tech-spec-drafter doesn't contain %q", want)
		}
	}
	conventions, err := os.ReadFile(filepath.Join(root, "docs", "conventions.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(conventions), "with the [`draft-tech-spec`](../plugins/core/skills/draft-tech-spec/SKILL.md) skill") {
		t.Error("the conventions' Tech spec bullet doesn't name the draft-tech-spec skill")
	}
}

// TestDraftPRDIsCore checks what is particular to draft-prd: the core ships it
// and its drafter; it names nothing from a pack, so it works with the core
// alone; it runs in the session, not as a fork, so it can refuse and ask before
// the drafter starts; it refuses an empty brief, a missing or unknown slug, two
// PRDs and an initiative with no accepted decisions before any agent starts,
// counts the decisions the PRD or initiative record mentions, asks about each
// requirement filed on the initiative, and records questions and choices
// through the core's skills only once the person agrees. The drafter rests each
// requirement on an accepted decision, leaves the PRD's list to mason, writes no
// requirement on a contradicted or conflicting point, revises a proposed PRD in
// place, leaves a dropped requirement alone, and leaves the product repo
// unchanged. It proves the text is there and in that order, not how a session
// follows it.
func TestDraftPRDIsCore(t *testing.T) {
	root := filepath.Join("..", "..")
	plugins := loadPlugins(t, root)
	i := slices.IndexFunc(plugins, func(p shippedPlugin) bool { return p.core })
	if i < 0 {
		t.Fatal("the marketplace marks no plugin as the core")
	}
	core := plugins[i]
	if !slices.Contains(core.skills, "draft-prd") {
		t.Fatalf("the core ships the skills %q, want draft-prd among them", core.skills)
	}
	if !slices.Contains(core.agents, "prd-drafter") {
		t.Fatalf("the core ships the agents %q, want prd-drafter among them", core.agents)
	}
	read := func(rel string) string {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(core.dir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	skill := read("skills/draft-prd/SKILL.md")
	agent := read("agents/prd-drafter.md")
	for name, body := range map[string]string{"draft-prd": skill, "prd-drafter": agent} {
		for _, r := range refs(body) {
			if r.owner != core.name {
				t.Errorf("%s names %s:%s, from a pack; it must work with the core alone", name, r.owner, r.name)
			}
		}
	}
	if strings.Contains(skill, "context: fork") {
		t.Error("draft-prd forks; it runs in the session so it can refuse and ask before the drafter starts")
	}
	order := []string{
		"## 1. Check the brief",
		"The brief has no account of the work",
		"The initiative slug is missing",
		"no initiative has the slug `<slug>`",
		"## 2. Check what the initiative has",
		"the accepted decisions its PRD or its initiative record `mentions`",
		"**Two or more PRDs in force:** name them and stop",
		"has no accepted decisions, so no PRD is drafted",
		"list the choices",
		"start no agent",
		"**An accepted PRD, or any other in force that isn't proposed**",
		"**A proposed PRD:** the mode is `revise <prd>`",
		"writes no second PRD",
		"**No PRD in force:** the mode is `new`",
		"**Requirements filed on the initiative:**",
		"Wait for the answers",
		"## 3. Run the drafter",
		"`loremason:prd-drafter` agent on Opus",
		"## 4. Record what the person agrees to",
		"Record one only when the person agrees",
		"`loremason:record-decision`",
		"`loremason:capture-question`",
		"with `--part-of <slug>`",
		"## 5. Report",
		"each requirement the new draft drops",
		"each tech spec left for a re-check",
		"each design doc read, and each not read with why",
		"## Rules",
		"never answer a question",
	}
	at, prev := 0, "the start"
	for _, want := range order {
		j := strings.Index(skill[at:], want)
		if j < 0 {
			t.Errorf("draft-prd has no %q after %q", want, prev)
			continue
		}
		at, prev = at+j+len(want), want
	}
	for _, want := range []string{
		"model: opus",
		"disallowedTools: Write",
		"the accepted decisions its PRD or its initiative record `mentions`",
		"Only this becomes a requirement.",
		"It goes in no requirement and nowhere in the PRD; report it.",
		"Write no requirement that contradicts the decision",
		"Write no requirement on that point",
		"mentions the accepted decision it rests on",
		"leave the list between them to `mason sync`",
		"Set no status on a requirement",
		"`--draws-on <idea>`",
		"`mason new requirement --title \"<the sentence>\" --part-of <prd> --mentions <accepted decision>`",
		"replace the initiative's ID in its `part_of` list with the PRD's ID",
		"`mason revise <prd> --breaking`",
		"`mason revise <requirement> --breaking`",
		"If `mason revise` says nothing seals the record and no new revision is needed, edit it in place",
		"a requirement nothing seals yet is edited in place",
		"set no status on it, edit nothing in it, and list it in your report",
		"Don't re-check a dropped requirement",
		"never write a second PRD",
		"write nothing and run nothing that writes",
		"a relative folder is read from the workspace root instead",
		"its product id isn't configured",
		"its product repo isn't on this machine",
		"its path doesn't exist in the product repo",
		"the PRD is still drafted",
		"Change nothing in any product repo.",
	} {
		if !strings.Contains(agent, want) {
			t.Errorf("prd-drafter doesn't contain %q", want)
		}
	}
	conventions, err := os.ReadFile(filepath.Join(root, "docs", "conventions.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(conventions), "with the [`draft-prd`](../plugins/core/skills/draft-prd/SKILL.md) skill") {
		t.Error("the conventions' PRD stage doesn't name the draft-prd skill")
	}
}

// TestDraftCodeModelIsForemans fails if foreman stops shipping draft-code-model
// and its drafter, or their text loses a rule the skill's runs rest on: the
// gate on the task's record before the tracker, the refusals and stops before
// the agent, the ask for a product, the plan that opens with two diagrams,
// the re-draft revised in place with its evidence record, the rule for when
// a code model is worth writing, and the product repo left unchanged. It
// also holds the guides to naming the skill without stating its rule. It
// proves the text is there and in that order, not how a session follows it.
func TestDraftCodeModelIsForemans(t *testing.T) {
	root := filepath.Join("..", "..")
	foreman, ok := findPlugin(loadPlugins(t, root), "foreman")
	if !ok {
		t.Fatal("the marketplace lists no foreman plugin")
	}
	if !slices.Contains(foreman.skills, "draft-code-model") {
		t.Fatalf("foreman ships the skills %q, want draft-code-model among them", foreman.skills)
	}
	if !slices.Contains(foreman.agents, "code-model-drafter") {
		t.Fatalf("foreman ships the agents %q, want code-model-drafter among them", foreman.agents)
	}
	read := func(path string) string {
		t.Helper()
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	skill := read(filepath.Join(foreman.dir, "skills", "draft-code-model", "SKILL.md"))
	agent := read(filepath.Join(foreman.dir, "agents", "code-model-drafter.md"))
	if strings.Contains(skill, "context: fork") {
		t.Error("draft-code-model forks; it runs in the session so it can refuse and ask before the drafter starts")
	}
	order := []string{
		"a code model is worth writing:** when a task adds or changes types or interfaces worth seeing before the code",
		"## 1. Check the task",
		"No task is named, so no code model is drafted.",
		"Run `mason gate <task>`",
		"never from the tracker",
		"stop as for an issue that couldn't be read",
		"a task needs accepting before it is modelled",
		"Write no plan, start no agent and change nothing in the product repo.",
		"has no acceptance criteria to model",
		"## 2. Check the task's code models",
		"**An accepted plan:** refuse, naming it",
		"`loremason:recheck`",
		"**A proposed plan:** the mode is `revise <plan>`",
		"no second plan is written",
		"**No plan in force**",
		"Plans out of force are left as they are.",
		"## 3. Find the product repo",
		"**A workspace inside its product's repo**",
		"`git rev-parse --show-toplevel`",
		"where the path holds a `/` or ends in a file extension",
		"Plugin-qualified names (`foreman:planner`, `loremason:new-task`), fingerprints (`fp1:3a9c0e1b77d2`) and URLs",
		"ask the person which product the task is for, and wait for the answer",
		"isn't in the workspace's products, so no code model is drafted.",
		"repo couldn't be read at <folder>",
		"leave their lines out of the `status` output",
		"## 4. Run the drafter",
		"`foreman:code-model-drafter` agent on Opus",
		"## 5. After the drafter",
		"`mason new evidence --title \"Code-model re-draft of <plan>@r<rev>, <count + 1>\" --about <plan>`",
		"leaving out the workspace's own folders",
		"drafting must change nothing there",
		"## 6. Review the code model",
		"before anything is handed over, run the `foreman:review-code-model` skill on the plan",
		"## 7. Report",
		"Hand the model over only now, after the review.",
		"after a re-draft, how many rounds earlier drafts had",
		"from the issue at its new address, naming it",
		"by setting `status: accepted` in its header",
		"## Rules",
		"Never accept a plan",
	}
	at, prev := 0, "the start"
	for _, want := range order {
		j := strings.Index(skill[at:], want)
		if j < 0 {
			t.Errorf("draft-code-model has no %q after %q", want, prev)
			continue
		}
		at, prev = at+j+len(want), want
	}
	for _, want := range []string{
		"model: opus",
		"disallowedTools: Write",
		"mason gate <task ID>",
		"### Refused",
		"mason new plan --title \"Code model: <the task's title>\" --derived-from <task ID> --part-of <slug>`",
		"a proposed plan isn't sealed, so no `mason revise`. Write no second plan",
		"The body opens with the two diagrams",
		"before any prose",
		"Mark new ones green",
		"changed ones amber",
		"those used as they are grey",
		"with each point where it refuses",
		"For a task with no command, show one run of the skill or process instead",
		"`## Typed model`",
		"`## Tests per scenario`",
		"`## Files touched`",
		"`## Overlaps with other plans`",
		"Run nothing there that writes",
		"Change nothing in the product repo",
		"`fix <plan ID>`",
		"its revision stays the one the round reviewed",
		"**A fix marked `Contradicts <decision ID>`:** leave it unapplied",
	} {
		if !strings.Contains(agent, want) {
			t.Errorf("code-model-drafter doesn't contain %q", want)
		}
	}

	// The guides name the skill and say what counts in loremason, but
	// leave the general rule to the skill; the conventions say nothing on
	// code models.
	dev := read(filepath.Join(root, "docs", "development.md"))
	_, steps, _ := strings.Cut(dev, "## Building a task")
	steps, _, _ = strings.Cut(steps, "\n## ")
	for _, want := range []string{"`foreman:draft-code-model`", "In loremason, that is"} {
		if !strings.Contains(steps, want) {
			t.Errorf("the development guide's build steps don't contain %q", want)
		}
	}
	lowerSteps := strings.ToLower(steps)
	for _, unwanted := range []string{"code model first", "worth seeing before the code", "every task"} {
		if strings.Contains(lowerSteps, unwanted) {
			t.Errorf("the development guide's build steps say %q; the rule lives with draft-code-model", unwanted)
		}
	}
	if conventions := strings.ToLower(read(filepath.Join(root, "docs", "conventions.md"))); strings.Contains(conventions, "code model") || strings.Contains(conventions, "draft-code-model") {
		t.Error("the conventions mention code models; the rule lives with draft-code-model and mason gate")
	}
	if !strings.Contains(read(filepath.Join(root, "README.md")), "| `foreman:draft-code-model` |") {
		t.Error("the README's skills table has no row for foreman:draft-code-model")
	}
}

// TestReviewCodeModelIsForemans fails if foreman stops shipping
// review-code-model, or its text loses a rule its runs rest on: the refusals
// before any agent starts, the round count read from evidence titles since the
// latest re-draft, so a fourth round is refused in a later session too; the
// reproduction in a scratch clone; a review that couldn't reach the repo never
// saying ready; each round saved as evidence; the drafter applying fixes
// between rounds but none of round 3's; and a hand-over that names no
// workspace command. It also holds the README and the development guide to
// naming it. It proves the text is there and in that order, not how a session
// follows it.
func TestReviewCodeModelIsForemans(t *testing.T) {
	root := filepath.Join("..", "..")
	foreman, ok := findPlugin(loadPlugins(t, root), "foreman")
	if !ok {
		t.Fatal("the marketplace lists no foreman plugin")
	}
	if !slices.Contains(foreman.skills, "review-code-model") {
		t.Fatalf("foreman ships the skills %q, want review-code-model among them", foreman.skills)
	}
	read := func(path string) string {
		t.Helper()
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	skill := read(filepath.Join(foreman.dir, "skills", "review-code-model", "SKILL.md"))
	if strings.Contains(skill, "context: fork") {
		t.Error("review-code-model forks; it runs in the session so it can start the reviewer and the drafter in turn")
	}
	// The refusals and the count come before the first agent starts.
	order := []string{
		"## 1. Check the core is installed",
		"## 2. Check the plan",
		"No code model is named, so no review runs.",
		"isn't a code model: it is derived from no task",
		"Refused: <plan> is <status>. Only a proposed code model is reviewed",
		"Each stop here starts no agent, writes no record and leaves the plan as it is.",
		"## 3. Count the rounds",
		"`Code-model re-draft of <plan>@r<rev>, <n>`",
		"`Code-model review round <n> of <plan>@r<rev>`",
		"observed after the latest re-draft record",
		"has had three review rounds on r<rev> since its latest draft, so no fourth round runs.",
		"**Resuming in a later session**",
		"before step 6, apply them as step 7.4 says, with the previous round's report",
		"## 4. Find the product repo",
		"by the same rules as `foreman:draft-code-model`'s step 3",
		"the review still runs, by reading alone, for one round only",
		"that round can't say the model is ready",
		"## 5. Gather the decisions",
		"## 6. Run a round",
		"`loremason:reviewer` agent on Opus",
		"nothing about why the author made their choices",
		"The reviewer changes no file outside its scratch clone.",
		"into a scratch directory",
		"never in the product repo or the workspace",
		"keeping the plan, the task and each decision with its `mason show` line; instead of Where to reproduce",
		"`Verdict: not reproduced`",
		"mark that finding and its entry under Fixes `Contradicts <decision ID>`, give no text to paste in that entry",
		"the exact text to paste in",
		"`Verdict: ready` when there are no findings and the claims were reproduced in a clone",
		"say which of the previous round's findings are fixed, and which are still open",
		"## 7. After each round",
		"Check the reviewer changed nothing.",
		"`mason new evidence --title \"Code-model review round <n> of <plan>@r<rev>\" --about <plan>`",
		"a round in a review whose repo couldn't be reached is never ready",
		"**The repo couldn't be reached:** hand over after this one round",
		"The drafter applies none of round 3's fixes",
		"`foreman:code-model-drafter` agent on Opus with the mode `fix <plan>`",
		"If it differs from the revision the round reviewed, stop",
		"## 8. Hand over",
		"the last round's number and its verdict",
		"each finding still open",
		"how many rounds earlier drafts had",
		"Name no command for viewing or reviewing the record",
		"## Rules",
		"Write no record but one evidence record per round",
		"Never run a fourth round",
	}
	at, prev := 0, "the start"
	for _, want := range order {
		j := strings.Index(skill[at:], want)
		if j < 0 {
			t.Errorf("review-code-model has no %q after %q", want, prev)
			continue
		}
		at, prev = at+j+len(want), want
	}
	// The round titles are read here and the re-draft title is written by
	// draft-code-model; the two must agree.
	draft := read(filepath.Join(foreman.dir, "skills", "draft-code-model", "SKILL.md"))
	if !strings.Contains(draft, "Code-model re-draft of <plan>@r<rev>, ") {
		t.Error("draft-code-model no longer writes the re-draft title review-code-model counts from")
	}
	// The product is found by the same rules in both skills: these
	// sentences are copied word for word, and must stay so.
	for _, shared := range []string{
		"The workspace's products are under `products` in `.loremason/config.yaml`, each id with its checkout's folder. A relative folder is read from the workspace's main checkout (the parent of the folder `git rev-parse --path-format=absolute --git-common-dir` prints), or from the workspace root when git can't give it; an absolute one is used as written.",
		"**A workspace inside its product's repo** (`products` is absent or empty, and the workspace root is in a git repository): that repository is the product, and its folder is what `git rev-parse --show-toplevel` prints from the workspace root; use the folder's name as the product id. Name no product and ask nothing, unless $ARGUMENTS names an id, which then goes through the rules below.",
		"Otherwise the product is the id $ARGUMENTS names, or the product the task names in its content. A reference to a product is `<product>:<path>`, where the path holds a `/` or ends in a file extension, such as `shop:internal/cart/cart.go` or `shop:README.md`. Plugin-qualified names (`foreman:planner`, `loremason:new-task`), fingerprints (`fp1:3a9c0e1b77d2`) and URLs (a scheme followed by `//`) aren't product references.",
		"- **None named, or more than one:** ask the person which product the task is for, and wait for the answer.",
	} {
		if !strings.Contains(draft, shared) {
			t.Errorf("draft-code-model doesn't find the product by %q", shared)
		}
		if !strings.Contains(skill, shared) {
			t.Errorf("review-code-model doesn't find the product by %q, as draft-code-model does", shared)
		}
	}
	// The drafter skips a contradicting fix by its marker on the fix, which
	// the checklist tells the reviewer to put there, and in fix mode drafts
	// nothing new.
	agent := read(filepath.Join(foreman.dir, "agents", "code-model-drafter.md"))
	for _, want := range []string{
		"**A fix marked `Contradicts <decision ID>`:** leave it unapplied",
		"Change nothing beyond the fixes. Then go to Finish.",
	} {
		if !strings.Contains(agent, want) {
			t.Errorf("code-model-drafter doesn't contain %q", want)
		}
	}
	if !strings.Contains(read(filepath.Join(root, "README.md")), "at most three rounds on the plan's revision since its latest re-draft") {
		t.Error("the README's review-code-model row doesn't say the three rounds count since the latest re-draft")
	}

	if !strings.Contains(read(filepath.Join(root, "README.md")), "| `foreman:review-code-model` |") {
		t.Error("the README's skills table has no row for foreman:review-code-model")
	}
	dev := read(filepath.Join(root, "docs", "development.md"))
	_, steps, _ := strings.Cut(dev, "## Building a task")
	step1, _, _ := strings.Cut(steps, "\n2. ")
	if !strings.Contains(step1, "`foreman:review-code-model` then reviews the code model before a person does") {
		t.Error("the development guide's step 1 doesn't say foreman:review-code-model reviews the code model before a person does")
	}
}
