// Package buildrun is a build run's state, kept by `mason run`: the run, each
// task's state and the plan it builds from, the transitions between a task's
// statuses, the order the tasks are built in, and the files of the run folder.
// docs/build/03-run-model.md describes the model.
//
// It asks git through the Git port, which gitrepo adapts and buildruntest
// fakes. It reads and writes the run folder's files itself, without a port
// (Store), as package graph does a workspace's, and its tests use temp
// folders.
package buildrun

// The names a run's values go by. Each is a string in the run folder's files.
type (
	// RunID names a run: its PRD's ID and the UTC time it was started.
	RunID string
	// RecordID is a record's ID, such as a task's or a PRD's.
	RecordID string
	// ProductID is a product's id in the workspace's config.
	ProductID string
	// Path is a file or folder.
	Path string
	// Commit is a git commit's hash.
	Commit string
	// Version is a loremason version.
	Version string
	// BriefID names a brief within its task.
	BriefID string
	// Command is a command line.
	Command string
	// Model names the model a brief is built with.
	Model string
)

// Run is one build run. Its JSON is run.json, without Tasks: each task's
// state has a file of its own.
type Run struct {
	ID            RunID     `json:"id"`
	PRD           RecordID  `json:"prd"`
	Product       ProductID `json:"product"`
	ProductFolder Path      `json:"productFolder"`
	// Workspace is the root of the workspace the run was first started in,
	// which holds its records.
	Workspace  Path   `json:"workspace"`
	Worktree   Path   `json:"worktree"`
	Branch     string `json:"branch"`
	BaseCommit Commit `json:"baseCommit"`
	// BaseBranch is the branch the run started from, not the run's own
	// Branch. It is "" when no branch was checked out, or when the run was
	// made before this was recorded.
	BaseBranch string  `json:"baseBranch,omitempty"`
	Loremason  Version `json:"loremason"`
	// Suite is the product's full test suite, and SlowTests its slow tests,
	// "" when it names none. SaveTasks sets them.
	Suite     Command `json:"suite"`
	SlowTests Command `json:"slowTests,omitempty"`
	// Passes are the folders the host keeps the transcripts of each pass's
	// agents in; a pass is one start of the workflow.
	Passes []Path `json:"passes,omitempty"`

	// Tasks are the run's tasks, by ID. Their build order comes from their
	// blockers (Order), not from here.
	Tasks []*TaskState `json:"-"`
	// Folder is the run folder the run was read from or is written to.
	Folder Path `json:"-"`
}

// Status is where a task stands.
type Status string

// A task's statuses. See TaskState's methods for the moves between them.
const (
	Waiting  Status = "waiting"
	Planning Status = "planning"
	Planned  Status = "planned"
	Building Status = "building"
	InReview Status = "in_review"
	Finished Status = "finished"
	Stopped  Status = "stopped"
)

// String is the status in words for people: planned reads "planned, waiting
// to be built", in_review reads "built, in review", and the others read as
// their value.
func (s Status) String() string {
	switch s {
	case Planned:
		return "planned, waiting to be built"
	case InReview:
		return "built, in review"
	}
	return string(s)
}

// StopReason is why a task stopped.
type StopReason string

// The reasons a task stops.
const (
	ContradictsAccepted StopReason = "contradicts_accepted"
	PastScope           StopReason = "past_scope"
	PublicInterface     StopReason = "public_interface"
	CodeBroken          StopReason = "code_broken"
	StepFailedTwice     StopReason = "step_failed_twice"
)

// StopReasons lists every StopReason.
var StopReasons = []StopReason{ContradictsAccepted, PastScope, PublicInterface, CodeBroken, StepFailedTwice}

// Op is what a plan does to a symbol.
type Op string

// What a plan does to a symbol.
const (
	Add             Op = "add"
	ChangeBody      Op = "change_body"
	ChangeSignature Op = "change_signature"
	Remove          Op = "remove"
)

// Source is where an open item came from.
type Source string

// Where an open item comes from.
const (
	FromPlan       Source = "plan"
	FromPlanReview Source = "plan_review"
	FromOwnCode    Source = "own_code" // code planned in place of an existing tool the PRD names
	FromBrief      Source = "brief"
	FromPlanMisfit Source = "plan_misfit"
	FromCodeReview Source = "code_review"
	FromSlowTests  Source = "slow_tests"
)

// Severity is how much an open item matters.
type Severity string

// How much an open item matters.
const (
	High   Severity = "high"
	Medium Severity = "medium"
	Low    Severity = "low"
)

// Layer is where a test proves its scenario.
type Layer string

// The layers a test proves a scenario in.
const (
	Domain      Layer = "domain"
	CommandTest Layer = "command"
	UserJourney Layer = "user_journey"
)

// TaskState is where one of a run's tasks stands. Its JSON is state.json,
// without Plan, which is plan.json. Only its methods change Status and Check.
type TaskState struct {
	Task   RecordID `json:"task"`
	Status Status   `json:"status"`
	// StartCommit is where the task's planning began, and BuildCommit where
	// its building began, which its own work starts from.
	StartCommit Commit        `json:"startCommit,omitempty"`
	BuildCommit Commit        `json:"buildCommit,omitempty"`
	Plan        *Plan         `json:"-"`
	Check       *PlanCheck    `json:"planCheck,omitempty"` // the latest check the plan needed
	Briefs      []BriefResult `json:"briefs,omitempty"`    // of the plan's briefs and the review's fixes
	Suite       *SuiteResult  `json:"suite,omitempty"`     // the last full test suite
	// Mutation is the task's one mutation test, nil when none was run.
	Mutation  *MutationResult `json:"mutation,omitempty"`
	Review    *CodeReview     `json:"review,omitempty"`
	OpenItems []OpenItem      `json:"openItems,omitempty"`
	Stopped   *Halt           `json:"stop,omitempty"` // why it stopped, while it is stopped
	// Retried and Stops are what the run's stats need that a resume would
	// otherwise lose: the briefs a check has ever failed, and how many times
	// the task has stopped.
	Retried []BriefID `json:"retried,omitempty"`
	Stops   int       `json:"stops,omitempty"`
}

// PlanCheck is a planner's check of a plan some of whose files changed before
// its building began.
type PlanCheck struct {
	From  Commit `json:"from"`  // the commit the changes are counted from
	To    Commit `json:"to"`    // the branch's head when the changes were found
	Files []Path `json:"files"` // the files the plan names that changed, from the product's folder
	Done  bool   `json:"done"`  // whether a plan was saved since
}

// Plan is a task's reviewed design: what changes, the test of each scenario,
// the briefs that build it, and what it and its review left open.
type Plan struct {
	Symbols []Symbol       `json:"symbols"`
	Tests   []ScenarioTest `json:"tests"`
	Briefs  []Brief        `json:"briefs"`
	Open    []OpenItem     `json:"open"`
}

// Symbol is a symbol a plan changes, and the files that call it.
type Symbol struct {
	Name      string `json:"name"`
	File      Path   `json:"file"`
	Op        Op     `json:"op"`
	Signature string `json:"signature"`
	Callers   []Path `json:"callers"`
}

// ScenarioTest is the test that proves one of the task's scenarios.
type ScenarioTest struct {
	Scenario string `json:"scenario"`
	Test     string `json:"test"`
	Layer    Layer  `json:"layer"`
	// WhyNotDomain is why the domain can't prove the scenario, which a test
	// in a layer above it has to say.
	WhyNotDomain string `json:"whyNotDomain,omitempty"`
}

// Brief is what one implementer builds. Briefs of one wave are built at the
// same time, so no two of them list the same file.
type Brief struct {
	ID        BriefID  `json:"id"`
	Wave      int      `json:"wave"`
	Title     string   `json:"title"`
	Steps     string   `json:"steps"`
	Symbols   []string `json:"symbols"`
	Callers   []Path   `json:"callers"`
	ReadFirst []string `json:"readFirst"`
	Reuse     []string `json:"reuse"`
	Files     []Path   `json:"files"`
	Test      Command  `json:"test"`
	Model     Model    `json:"model"`
}

// BriefResult is how building a brief went.
type BriefResult struct {
	Brief      BriefID  `json:"brief"`
	Tries      int      `json:"tries"`
	Passed     bool     `json:"passed"`
	Commits    []Commit `json:"commits,omitempty"`
	Failure    string   `json:"failure,omitempty"`
	PlanMisfit string   `json:"planMisfit,omitempty"`
	// Warning is what a check that only warns found in this try of the brief.
	Warning string `json:"warning,omitempty"`
}

// triesAllowed is how many times a brief is built before its failure is
// final.
const triesAllowed = 2

// Final reports whether the brief is done with: it passed, or it failed on
// its second try.
func (r BriefResult) Final() bool { return r.Passed || r.Tries >= triesAllowed }

// OpenItem is something left for a person at the end of the run.
type OpenItem struct {
	From     Source   `json:"from"`
	Severity Severity `json:"severity"`
	Text     string   `json:"text"`
}

// Halt is why and where a task stopped: the model's Stop, named apart from
// the transition TaskState.Stop.
type Halt struct {
	Reason StopReason `json:"reason"`
	During Status     `json:"during"`
	Detail string     `json:"detail,omitempty"`
}

// CodeReview is the code review of a built task: how many findings it had,
// the briefs that fix them, and what it left open.
type CodeReview struct {
	Findings int        `json:"findings"`
	Fixes    []Brief    `json:"fixes"`
	Open     []OpenItem `json:"open"`
}

// SuiteResult is a run of the full test suite on a commit.
type SuiteResult struct {
	Commit  Commit `json:"commit"`
	Passed  bool   `json:"passed"`
	Failure string `json:"failure,omitempty"`
}

// MutationResult is the mutation test of what a task changed, for its code
// review to read. It never fails or stops the task.
type MutationResult struct {
	Commit Commit `json:"commit"`
	// Uncaught is what the tool printed, the mutants no test caught: only
	// some of them when Stopped, and "" when Failure says why it broke.
	Uncaught string `json:"uncaught"`
	Stopped  bool   `json:"stopped"` // at the time limit
	Failure  string `json:"failure,omitempty"`
}
