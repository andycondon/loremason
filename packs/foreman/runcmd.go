package foreman

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/version"
	"github.com/andycondon/loremason/internal/words"
	"github.com/andycondon/loremason/packs/foreman/buildrun"
	"github.com/andycondon/loremason/packs/foreman/toolset"
)

// runStep is one step of `mason run`: its name and what declares its flags
// and returns what it does.
type runStep struct {
	name  string
	setup func(Mason, *flag.FlagSet) func(*cli.Env) error
}

// runSteps are the steps of `mason run`, in the order its help lists them.
var runSteps = []runStep{
	{"start", startStep},
	{"save-tasks", saveTasksStep},
	{"begin-task", beginTaskStep},
	{"save-plan", savePlanStep},
	{"begin-build", beginBuildStep},
	{"check-wave", checkWaveStep},
	{"check-task", checkTaskStep},
	{"save-review", saveReviewStep},
	{"finish-task", finishTaskStep},
	{"stop-task", stopTaskStep},
	{"log-pass", logPassStep},
	{"status", statusStep},
	{"end", endStep},
}

// runCmd is `run`: it keeps a build run's state (packs/foreman/buildrun).
func runCmd(m Mason) *cli.Command {
	names := make([]string, len(runSteps))
	for i, s := range runSteps {
		names[i] = s.name
	}
	return &cli.Command{
		Name:    "run",
		Summary: "keep a build run's state, and print it as JSON",
		Detail: "The steps are " + words.OrList(names) + ".\n" +
			"`start` makes a run, or takes up the unfinished one of the PRD and product.\n" +
			"The others act on the run folder --run names. `save-tasks` reads from standard\n" +
			"input {\"tasks\": [IDs], \"suite\": command, \"slowTests\": command}, `save-plan` a plan, `save-review` a code review,\n" +
			"`finish-task` and `stop-task` an array of open items, or nothing, and `check-wave` an array of\n" +
			"{\"brief\": ID, \"planMisfit\": words} for briefs whose plan didn't fit, or nothing.\n" +
			"Run `mason run <step> --help` for a step's flags.",
		Args: []string{"step"},
		SetupFor: func(fs *flag.FlagSet, first string) cli.Action {
			var action func(*cli.Env) error
			for _, s := range runSteps {
				if s.name == first {
					action = s.setup(m, fs)
				}
			}
			return func(env *cli.Env, args []string) error {
				if args[0] != first {
					return cli.Usagef("put the step before its flags: `run %s ...`, not `run ... %s`", args[0], args[0])
				}
				if action == nil {
					return cli.Usagef("%s isn't a step of a run; give %s", args[0], words.OrList(names))
				}
				return action(env)
			}
		},
	}
}

// ---- the steps ----

func startStep(m Mason, fs *flag.FlagSet) func(*cli.Env) error {
	prd := fs.String("prd", "", "the accepted `PRD` to build")
	product := fs.String("product", "", "the `product` to build it in, by its id in the config")
	from := fs.String("from-branch", "", "the `branch` a new run starts from, at its latest commit; "+
		"without it, the commit checked out in the product's folder, which must be on the default branch when git knows it")
	return func(env *cli.Env) error {
		if err := needFlags("start", "prd", *prd, "product", *product); err != nil {
			return err
		}
		given := false
		fs.Visit(func(f *flag.Flag) { given = given || f.Name == "from-branch" })
		if given && strings.TrimSpace(*from) == "" {
			return cli.Usagef("run start: --from-branch needs a branch")
		}
		w, err := m.Open(env)
		if err != nil {
			return err
		}
		main, ok := m.MainCheckout(w.Root)
		if !ok {
			main = w.Root
		}
		run, err := buildrun.Start(buildrun.StartRequest{
			PRD:          *prd,
			Product:      buildrun.ProductID(*product),
			FromBranch:   *from,
			Workspace:    w,
			Types:        m.Types(),
			MainCheckout: main,
			Version:      buildrun.Version(version.Loremason),
			Now:          m.Now(),
		}, m.Git)
		var off *buildrun.OffDefaultBranchError
		if errors.As(err, &off) {
			return fmt.Errorf("%w; name a branch to start from with --from-branch <branch>", err)
		}
		if err != nil {
			return err
		}
		records, err := run.Records(m.Types())
		if err != nil {
			return err
		}
		return printRun(env, run, records)
	}
}

func saveTasksStep(m Mason, fs *flag.FlagSet) func(*cli.Env) error {
	load := runFlag(fs)
	return func(env *cli.Env) error {
		run, err := load("save-tasks")
		if err != nil {
			return err
		}
		var written buildrun.Written
		if err := input(m, "the written tasks and test commands", &written); err != nil {
			return err
		}
		records, err := run.Records(m.Types())
		if err != nil {
			return err
		}
		if err := run.SaveTasks(records, written); err != nil {
			return err
		}
		return printRun(env, run, records)
	}
}

func beginTaskStep(m Mason, fs *flag.FlagSet) func(*cli.Env) error {
	return taskStep(fs, "begin-task", func(run *buildrun.Run, id buildrun.RecordID) (*buildrun.TaskState, error) {
		records, err := run.Records(m.Types())
		if err != nil {
			return nil, err
		}
		return run.BeginTask(m.Git, run.BlockersOf(records), id)
	})
}

func savePlanStep(m Mason, fs *flag.FlagSet) func(*cli.Env) error {
	return taskStep(fs, "save-plan", func(run *buildrun.Run, id buildrun.RecordID) (*buildrun.TaskState, error) {
		plan := &buildrun.Plan{}
		if err := input(m, "a plan", plan); err != nil {
			return nil, err
		}
		records, err := run.Records(m.Types())
		if err != nil {
			return nil, err
		}
		return run.SavePlan(records, id, plan)
	})
}

func beginBuildStep(m Mason, fs *flag.FlagSet) func(*cli.Env) error {
	return taskStep(fs, "begin-build", func(run *buildrun.Run, id buildrun.RecordID) (*buildrun.TaskState, error) {
		records, err := run.Records(m.Types())
		if err != nil {
			return nil, err
		}
		return run.BeginBuild(m.Git, run.BlockersOf(records), id)
	})
}

func saveReviewStep(m Mason, fs *flag.FlagSet) func(*cli.Env) error {
	return taskStep(fs, "save-review", func(run *buildrun.Run, id buildrun.RecordID) (*buildrun.TaskState, error) {
		var review buildrun.CodeReview
		if err := input(m, "a code review", &review); err != nil {
			return nil, err
		}
		return run.SaveReview(id, review)
	})
}

func finishTaskStep(m Mason, fs *flag.FlagSet) func(*cli.Env) error {
	return taskStep(fs, "finish-task", func(run *buildrun.Run, id buildrun.RecordID) (*buildrun.TaskState, error) {
		open, err := openItems(m)
		if err != nil {
			return nil, err
		}
		return run.FinishTask(m.Git, id, open)
	})
}

func stopTaskStep(m Mason, fs *flag.FlagSet) func(*cli.Env) error {
	reasons := make([]string, len(buildrun.StopReasons))
	for i, r := range buildrun.StopReasons {
		reasons[i] = string(r)
	}
	reason := fs.String("reason", "", "the `reason` it stopped, "+words.OrList(reasons))
	detail := fs.String("detail", "", "what happened, in `words`")
	return taskStep(fs, "stop-task", func(run *buildrun.Run, id buildrun.RecordID) (*buildrun.TaskState, error) {
		if err := needFlags("stop-task", "reason", *reason); err != nil {
			return nil, err
		}
		open, err := openItems(m)
		if err != nil {
			return nil, err
		}
		return run.StopTask(m.Git, id, buildrun.StopReason(*reason), *detail, open)
	})
}

func statusStep(m Mason, fs *flag.FlagSet) func(*cli.Env) error {
	load := runFlag(fs)
	return func(env *cli.Env) error {
		run, err := load("status")
		if err != nil {
			return err
		}
		records, err := run.Records(m.Types())
		if err != nil {
			return err
		}
		return printRun(env, run, records)
	}
}

// waveReport is what `check-wave` prints.
type waveReport struct {
	buildrun.TaskReport
	Wave    int                    `json:"wave"`
	Results []buildrun.BriefResult `json:"results"`
}

func checkWaveStep(m Mason, fs *flag.FlagSet) func(*cli.Env) error {
	on := taskFlags(fs, "check-wave")
	wave := fs.Int("wave", 0, "the `wave` to check")
	try := fs.Int("try", 0, "which `try` of the wave's briefs this is, from 1")
	return func(env *cli.Env) error {
		if *wave < 1 || *try < 1 {
			return cli.Usagef("run check-wave needs --wave and --try, each a number from 1")
		}
		run, id, err := on()
		if err != nil {
			return err
		}
		var reports []buildrun.ImplementerReport
		if err := input(m, "an array of implementers' reports", &reports); err != nil && !errors.Is(err, errNoInput) {
			return err
		}
		tools, err := toolsOf(m, run)
		if err != nil {
			return err
		}
		ctx, stop := untilInterrupted()
		defer stop()
		t, results, err := run.CheckWave(ctx, checker(m), tools, id, buildrun.WaveTry{Wave: *wave, Try: *try}, reports)
		if err != nil {
			return err
		}
		return printJSON(env, waveReport{t.Report(), *wave, results})
	}
}

// taskCheckReport is what `check-task` prints.
type taskCheckReport struct {
	buildrun.TaskReport
	Suite     *buildrun.SuiteResult `json:"suite"`
	SlowTests buildrun.SlowResult   `json:"slowTests"`
}

func checkTaskStep(m Mason, fs *flag.FlagSet) func(*cli.Env) error {
	on := taskFlags(fs, "check-task")
	suite := fs.Duration("suite-limit", 20*time.Minute, "how long the full test suite may run, as a `duration` such as 20m")
	mutation := fs.Duration("mutation-limit", 2*time.Minute, "how long the mutation test may run, as a `duration` such as 2m")
	slow := fs.Duration("slow-limit", 20*time.Minute, "how long the slow tests may run, as a `duration` such as 20m")
	return func(env *cli.Env) error {
		if *suite <= 0 || *mutation <= 0 || *slow <= 0 {
			return cli.Usagef("--suite-limit, --mutation-limit and --slow-limit must each be a time, such as 20m")
		}
		run, id, err := on()
		if err != nil {
			return err
		}
		tools, err := toolsOf(m, run)
		if err != nil {
			return err
		}
		ctx, stop := untilInterrupted()
		defer stop()
		t, result, err := run.CheckTask(ctx, checker(m), tools, id, buildrun.Limits{Suite: *suite, Mutation: *mutation, Slow: *slow})
		if err != nil {
			return err
		}
		return printJSON(env, taskCheckReport{t.Report(), t.Suite, result})
	}
}

func logPassStep(m Mason, fs *flag.FlagSet) func(*cli.Env) error {
	load := runFlag(fs)
	folder := fs.String("transcripts", "", "the `folder` the host keeps the pass's agent transcripts in")
	return func(env *cli.Env) error {
		if err := needFlags("log-pass", "transcripts", *folder); err != nil {
			return err
		}
		run, err := load("log-pass")
		if err != nil {
			return err
		}
		abs, err := filepath.Abs(*folder)
		if err != nil {
			return err
		}
		if err := run.LogPass(buildrun.Path(abs)); err != nil {
			return err
		}
		return printJSON(env, map[string][]buildrun.Path{"passes": run.Passes})
	}
}

func endStep(m Mason, fs *flag.FlagSet) func(*cli.Env) error {
	load := runFlag(fs)
	return func(env *cli.Env) error {
		run, err := load("end")
		if err != nil {
			return err
		}
		records, err := run.Records(m.Types())
		if err != nil {
			return err
		}
		ending, err := run.End(records, m.Now())
		if err != nil {
			return err
		}
		return printJSON(env, ending)
	}
}

// ---- what the steps share ----

// openItems reads the open items on standard input, which may be empty.
func openItems(m Mason) ([]buildrun.OpenItem, error) {
	var open []buildrun.OpenItem
	if err := input(m, "an array of open items", &open); err != nil && !errors.Is(err, errNoInput) {
		return nil, err
	}
	return open, nil
}

// toolsOf resolves the toolsets the run's product lists.
func toolsOf(m Mason, run *buildrun.Run) (toolset.Product, error) {
	cat, err := m.Toolsets()
	if err != nil {
		return toolset.Product{}, fmt.Errorf("the shipped toolsets are broken: %w", err)
	}
	return run.Toolsets(cat)
}

func checker(m Mason) buildrun.Checker { return buildrun.Checker{Git: m.Git, Shell: m.Shell} }

// untilInterrupted is a context that an interrupt ends, so a check stops its
// commands and removes its checkout.
func untilInterrupted() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}

// runFlag declares --run, and returns what reads the run it names.
func runFlag(fs *flag.FlagSet) func(step string) (*buildrun.Run, error) {
	folder := fs.String("run", "", "the run `folder`")
	return func(step string) (*buildrun.Run, error) {
		if err := needFlags(step, "run", *folder); err != nil {
			return nil, err
		}
		abs, err := filepath.Abs(*folder)
		if err != nil {
			return nil, err
		}
		return buildrun.Store{Folder: abs}.Load()
	}
}

// taskFlags declares --run and --task for a step that acts on one task, and
// returns what reads them.
func taskFlags(fs *flag.FlagSet, step string) func() (*buildrun.Run, buildrun.RecordID, error) {
	load := runFlag(fs)
	task := fs.String("task", "", "the `task`'s ID")
	return func() (*buildrun.Run, buildrun.RecordID, error) {
		if err := needFlags(step, "task", *task); err != nil {
			return nil, "", err
		}
		run, err := load(step)
		return run, buildrun.RecordID(*task), err
	}
}

// taskStep is a step that acts on one task and prints the task as act leaves
// it.
func taskStep(fs *flag.FlagSet, step string, act func(*buildrun.Run, buildrun.RecordID) (*buildrun.TaskState, error)) func(*cli.Env) error {
	on := taskFlags(fs, step)
	return func(env *cli.Env) error {
		run, id, err := on()
		if err != nil {
			return err
		}
		t, err := act(run, id)
		if err != nil {
			return err
		}
		return printJSON(env, t.Report())
	}
}

// needFlags is a usage error for the first of the named flags left empty;
// namesAndValues alternates a flag's name and its value.
func needFlags(step string, namesAndValues ...string) error {
	for i := 0; i+1 < len(namesAndValues); i += 2 {
		if strings.TrimSpace(namesAndValues[i+1]) == "" {
			return cli.Usagef("run %s needs --%s", step, namesAndValues[i])
		}
	}
	return nil
}

var errNoInput = errors.New("nothing on standard input")

// input reads the one JSON value on standard input into into. A field into
// has no place for is refused, so a misspelt one isn't dropped. what says
// what is wanted.
func input(m Mason, what string, into any) error {
	data, err := io.ReadAll(m.Stdin())
	if err != nil {
		return err
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return fmt.Errorf("%w: give %s as JSON", errNoInput, what)
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(into); err != nil {
		return fmt.Errorf("standard input isn't %s: %w", what, err)
	}
	if _, err := d.Token(); err != io.EOF {
		return fmt.Errorf("standard input holds more than %s", what)
	}
	return nil
}

func printRun(env *cli.Env, run *buildrun.Run, records *graph.Graph) error {
	report, err := run.Report(run.BlockersOf(records))
	if err != nil {
		return err
	}
	return printJSON(env, report)
}

func printJSON(env *cli.Env, v any) error {
	e := json.NewEncoder(env.Stdout)
	e.SetIndent("", "  ")
	return e.Encode(v)
}
