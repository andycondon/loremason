package buildrun

// Report is a run as `mason run` prints it: the run, each task's state in
// words and as its value, in build order, the next task to build, the task to
// plan while that one is built and the tasks a stopped one holds back.
type Report struct {
	Run
	RunFolder Path         `json:"runFolder"`
	Tasks     []TaskReport `json:"tasks"`
	Next      RecordID     `json:"next"`  // "" when there is none
	Ahead     RecordID     `json:"ahead"` // "" when there is none
	HeldBack  []Held       `json:"heldBack"`
}

// BriefName is a brief as printed: enough to start its implementer, who reads
// the rest from the run folder.
type BriefName struct {
	ID    BriefID `json:"id"`
	Wave  int     `json:"wave"`
	Title string  `json:"title"`
	Model Model   `json:"model"`
}

// TaskReport is one task as printed.
type TaskReport struct {
	Task            RecordID    `json:"task"`
	Status          Status      `json:"status"`
	State           string      `json:"state"` // Status in words
	StartCommit     Commit      `json:"startCommit,omitempty"`
	BuildCommit     Commit      `json:"buildCommit,omitempty"`
	RemainingBriefs []BriefName `json:"remainingBriefs"`
	Changed         []Path      `json:"changed,omitempty"` // the files of a check that isn't done
	Stopped         *Halt       `json:"stop,omitempty"`
}

// Report returns the task as printed.
func (t *TaskState) Report() TaskReport {
	remaining := []BriefName{}
	for _, b := range t.Remaining() {
		remaining = append(remaining, BriefName{b.ID, b.Wave, b.Title, b.Model})
	}
	var changed []Path
	if t.checkDue() {
		changed = t.Check.Files
	}
	return TaskReport{
		Task:            t.Task,
		Status:          t.Status,
		State:           t.Status.String(),
		StartCommit:     t.StartCommit,
		BuildCommit:     t.BuildCommit,
		RemainingBriefs: remaining,
		Changed:         changed,
		Stopped:         t.Stopped,
	}
}

// Report returns the run as printed, with its tasks ordered by blockers.
func (r *Run) Report(blockers Blockers) (Report, error) {
	rep := Report{Run: *r, RunFolder: r.Folder, Tasks: []TaskReport{}, HeldBack: []Held{}}
	tasks, err := r.InOrder(blockers)
	if err != nil {
		return Report{}, err
	}
	for _, t := range tasks {
		rep.Tasks = append(rep.Tasks, t.Report())
	}
	next, err := r.Next(blockers)
	if err != nil {
		return Report{}, err
	}
	if next != nil {
		rep.Next = next.Task
	}
	ahead, err := r.Ahead(blockers)
	if err != nil {
		return Report{}, err
	}
	if ahead != nil {
		rep.Ahead = ahead.Task
	}
	held, err := r.HeldBack(blockers)
	if err != nil {
		return Report{}, err
	}
	rep.HeldBack = append(rep.HeldBack, held...)
	return rep, nil
}
