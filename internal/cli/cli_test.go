package cli

import (
	"bytes"
	"errors"
	"flag"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// greet is a small app with a command of each shape: no arguments, one
// argument with a flag that takes a value, and one that fails.
func greet(got *[]string) *App {
	return &App{
		Name:    "greet",
		Version: "1.2.3",
		Summary: "greet says hello.",
		Footer:  "Set GREETING to change the word.",
		Commands: []*Command{
			{
				Name:    "hello",
				Summary: "say hello to someone",
				Args:    []string{"name"},
				Setup: func(fs *flag.FlagSet) Action {
					times := fs.Int("times", 1, "say it `n` times")
					loud := fs.Bool("loud", false, "shout")
					return func(env *Env, args []string) error {
						*got = append(*got, args[0], strconv.Itoa(*times), strconv.FormatBool(*loud))
						return nil
					}
				},
			},
			{
				Name:    "wave",
				Summary: "wave",
				Detail:  "Waving is friendly.\n\nIt takes no arguments.\n",
				Setup:   func(*flag.FlagSet) Action { return func(*Env, []string) error { return nil } },
			},
			{
				Name:    "fail",
				Summary: "fail in each way",
				Args:    []string{"how"},
				Setup: func(*flag.FlagSet) Action {
					return func(env *Env, args []string) error {
						switch args[0] {
						case "usage":
							return Usagef("that's not how")
						case "note":
							env.Notef("did %s", "it")
							return nil
						case "quiet":
							env.Warnf("about to fail")
							return ErrFailed
						}
						return errors.New("it broke")
					}
				},
			},
		},
	}
}

func run(args ...string) (code int, got []string, stdout, stderr string) {
	var out, errb bytes.Buffer
	code = greet(&got).Run(args, &out, &errb)
	return code, got, out.String(), errb.String()
}

func TestFlagsAnywhere(t *testing.T) {
	for _, args := range [][]string{
		{"hello", "--times", "3", "--loud", "ann"},
		{"hello", "ann", "--times", "3", "--loud"},
		{"hello", "--loud", "ann", "--times=3"},
	} {
		if code, got, _, errOut := run(args...); code != 0 || !slices.Equal(got, []string{"ann", "3", "true"}) {
			t.Errorf("%v: exit %d, got %v, %s", args, code, got, errOut)
		}
	}
}

func TestEverythingAfterDoubleDashIsAnArgument(t *testing.T) {
	if code, got, _, errOut := run("hello", "--", "--loud"); code != 0 || !slices.Equal(got, []string{"--loud", "1", "false"}) {
		t.Errorf("exit %d, got %v, %s", code, got, errOut)
	}
}

func TestMistakes(t *testing.T) {
	for want, args := range map[string][]string{
		"greet: hello takes one name; see `greet hello --help`":                                 {"hello"},
		"greet: hello takes one name (quote a value that has spaces); see `greet hello --help`": {"hello", "ann", "lee"},
		"greet: wave takes no arguments; see `greet wave --help`":                               {"wave", "now"},
		"greet: flag provided but not defined: -nope; see `greet hello --help`":                 {"hello", "ann", "--nope"},
		"greet: flag provided but not defined: -nope; see `greet --help`":                       {"--nope"},
		"greet: unknown command `helo`; did you mean `hello`?; see `greet --help`":              {"helo"},
		"greet: that's not how; see `greet fail --help`":                                        {"fail", "usage"},
	} {
		code, got, out, errOut := run(args...)
		if code != 2 || errOut != want+"\n" || out != "" || got != nil {
			t.Errorf("%v: exit %d, stdout %q, stderr %q", args, code, out, errOut)
		}
	}
}

func TestFailures(t *testing.T) {
	if code, _, _, errOut := run("fail", "error"); code != 1 || errOut != "greet: it broke\n" {
		t.Errorf("an error: exit %d, %q", code, errOut)
	}
	if code, _, _, errOut := run("fail", "quiet"); code != 1 || errOut != "greet: warning: about to fail\n" {
		t.Errorf("ErrFailed: exit %d, %q", code, errOut)
	}
}

func TestNotefWritesAfterTheProgramName(t *testing.T) {
	if code, _, out, errOut := run("fail", "note"); code != 0 || out != "" || errOut != "greet: did it\n" {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestVersion(t *testing.T) {
	if code, _, out, _ := run("--version"); code != 0 || out != "greet 1.2.3\n" {
		t.Errorf("exit %d, %q", code, out)
	}
}

const appHelp = "greet says hello.\n\nUsage:\n  greet <command> [arguments]\n\nCommands:\n" +
	"  hello   say hello to someone\n" +
	"  wave    wave\n" +
	"  fail    fail in each way\n" +
	"\nRun `greet <command> --help` for a command's arguments and flags.\n" +
	"\nSet GREETING to change the word.\n" +
	"\nFlags:\n" +
	"  --version   print the version and exit\n" +
	"  --help      show this help\n"

const helloHelp = "Usage:\n  greet hello <name> [flags]\n\nsay hello to someone\n" +
	"\nFlags:\n" +
	"  --loud        shout\n" +
	"  --times <n>   say it n times\n" +
	"  --help        show this help\n"

func TestHelp(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--help"}, appHelp},
		{nil, appHelp},
		{[]string{"hello", "--help"}, helloHelp},
		{[]string{"hello", "ann", "-h"}, helloHelp},
	} {
		if code, got, out, errOut := run(tc.args...); code != 0 || out != tc.want || errOut != "" || got != nil {
			t.Errorf("%v: exit %d, stderr %q, stdout:\n%s", tc.args, code, errOut, out)
		}
	}
}

func TestCommandHelpPrintsDetail(t *testing.T) {
	const want = "Usage:\n  greet wave [flags]\n\nwave\n\nWaving is friendly.\n\nIt takes no arguments.\n\nFlags:\n  --help   show this help\n"
	if code, got, out, errOut := run("wave", "--help"); code != 0 || out != want || errOut != "" || got != nil {
		t.Errorf("exit %d, stderr %q, stdout:\n%s\nwant:\n%s", code, errOut, out, want)
	}
	if _, _, out, _ := run("--help"); strings.Contains(out, "Waving") {
		t.Errorf("the app's help holds a command's detail:\n%s", out)
	}
}

// The package stays general: only the standard library and package suggest.
func TestImportsNothingFromLoremason(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, src, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range f.Imports {
			path, _ := strconv.Unquote(imp.Path.Value)
			if strings.Contains(strings.Split(path, "/")[0], ".") && path != "github.com/andycondon/loremason/internal/suggest" {
				t.Errorf("%s imports %s", name, path)
			}
		}
	}
}

// echo has a command that takes one or more words, and one that takes a
// name and then one or more words.
func echo(got *[]string) *App {
	setup := func(*flag.FlagSet) Action {
		return func(_ *Env, args []string) error { *got = append(*got, args...); return nil }
	}
	return &App{
		Name:    "echo",
		Version: "1",
		Summary: "echo repeats.",
		Commands: []*Command{
			{Name: "say", Summary: "say words", Args: []string{"words"}, Variadic: true, Setup: setup},
			{Name: "tell", Summary: "tell someone words", Args: []string{"name", "words"}, Variadic: true, Setup: setup},
		},
	}
}

func runEcho(args ...string) (code int, got []string, stdout, stderr string) {
	var out, errb bytes.Buffer
	code = echo(&got).Run(args, &out, &errb)
	return code, got, out.String(), errb.String()
}

func TestVariadicTakesOneOrMore(t *testing.T) {
	if code, got, _, _ := runEcho("say", "a"); code != 0 || !slices.Equal(got, []string{"a"}) {
		t.Errorf("one word: exit %d, got %v", code, got)
	}
	if code, got, _, _ := runEcho("say", "a", "b", "c"); code != 0 || !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Errorf("exit %d, got %v", code, got)
	}
	if code, got, _, _ := runEcho("tell", "ann", "x", "y"); code != 0 || !slices.Equal(got, []string{"ann", "x", "y"}) {
		t.Errorf("exit %d, got %v", code, got)
	}
}

func TestVariadicNeedsAtLeastOne(t *testing.T) {
	for want, args := range map[string][]string{
		"echo: say takes one or more words; see `echo say --help`":                                        {"say"},
		"echo: tell takes 2 arguments, the last of them one or more: name, words; see `echo tell --help`": {"tell", "ann"},
	} {
		if code, got, out, errOut := runEcho(args...); code != 2 || errOut != want+"\n" || out != "" || got != nil {
			t.Errorf("%v: exit %d, stdout %q, stderr %q", args, code, out, errOut)
		}
	}
}

func TestVariadicHelpShowsTheRepeat(t *testing.T) {
	_, _, out, _ := runEcho("say", "--help")
	if !strings.Contains(out, "echo say <words>...") {
		t.Errorf("help:\n%s", out)
	}
}

// ---- flags that depend on the first argument ----

// paint takes a colour, and a colour adds flags: red has --shade, blue has
// --depth. The action reports the colour and the flags it read.
func paint(got *[]string) *App {
	return &App{
		Name:    "paint",
		Version: "1",
		Summary: "paint paints.",
		Commands: []*Command{{
			Name:    "mix",
			Summary: "mix a colour",
			Args:    []string{"colour"},
			SetupFor: func(fs *flag.FlagSet, first string) Action {
				name := fs.String("name", "", "the `name` of the mix")
				var extra *string
				switch first {
				case "red":
					extra = fs.String("shade", "", "the `shade`")
				case "blue":
					extra = fs.String("depth", "", "the `depth`")
				}
				return func(env *Env, args []string) error {
					*got = append(*got, args[0], *name)
					if extra != nil {
						*got = append(*got, *extra)
					}
					return nil
				}
			},
		}},
	}
}

func runPaint(args ...string) (code int, got []string, stdout, stderr string) {
	var out, errb bytes.Buffer
	code = paint(&got).Run(args, &out, &errb)
	return code, got, out.String(), errb.String()
}

func TestFlagsDependOnTheFirstArgument(t *testing.T) {
	for _, args := range [][]string{
		{"mix", "red", "--shade", "dark", "--name", "n"},
		{"mix", "--name", "n", "red", "--shade", "dark"}, // a known flag's value isn't the first argument
		{"mix", "--name=n", "red", "--shade=dark"},
	} {
		code, got, _, stderr := runPaint(args...)
		if code != 0 || !slices.Equal(got, []string{"red", "n", "dark"}) {
			t.Errorf("%v: exit %d, got %v, stderr %q", args, code, got, stderr)
		}
	}
	if code, got, _, _ := runPaint("mix", "blue", "--depth", "deep"); code != 0 || !slices.Equal(got, []string{"blue", "", "deep"}) {
		t.Errorf("blue: exit %d, got %v", code, got)
	}
}

func TestFlagsOfAnotherArgumentAreUnknown(t *testing.T) {
	code, _, _, stderr := runPaint("mix", "blue", "--shade", "dark")
	if code != 2 || !strings.Contains(stderr, "not defined: -shade") {
		t.Errorf("exit %d, stderr %q", code, stderr)
	}
}

func TestHelpListsTheFlagsOfTheFirstArgumentOnly(t *testing.T) {
	_, _, out, _ := runPaint("mix", "red", "--help")
	if !strings.Contains(out, "--shade <shade>") || !strings.Contains(out, "--name <name>") || strings.Contains(out, "--depth") {
		t.Errorf("red:\n%s", out)
	}
	for _, args := range [][]string{{"mix", "--help"}, {"mix", "purple", "--help"}} {
		code, _, out, _ := runPaint(args...)
		if code != 0 || !strings.Contains(out, "--name <name>") || strings.Contains(out, "--shade") || strings.Contains(out, "--depth") {
			t.Errorf("%v: exit %d\n%s", args, code, out)
		}
	}
}

func TestUnknownFlagSuggestsTheNearestOne(t *testing.T) {
	code, _, _, stderr := runPaint("mix", "red", "--shaed", "dark")
	if code != 2 || !strings.Contains(stderr, "did you mean `--shade`?") {
		t.Errorf("exit %d, stderr %q", code, stderr)
	}
}

// ---- an optional last argument ----

// maybe has a command whose last argument may be left out, and one with two
// arguments where the second may be. The action records what it was given.
func maybe(got *[]string) *App {
	setup := func(*flag.FlagSet) Action {
		return func(_ *Env, args []string) error { *got = append(*got, args...); return nil }
	}
	return &App{
		Name:    "maybe",
		Version: "1",
		Summary: "maybe asks.",
		Commands: []*Command{
			{Name: "nap", Summary: "nap for someone", Args: []string{"name"}, Optional: true, Setup: setup},
			{Name: "call", Summary: "call someone", Args: []string{"who", "when"}, Optional: true, Setup: setup},
		},
	}
}

func runMaybe(args ...string) (code int, got []string, stdout, stderr string) {
	var out, errb bytes.Buffer
	code = maybe(&got).Run(args, &out, &errb)
	return code, got, out.String(), errb.String()
}

func TestOptionalMayBeLeftOut(t *testing.T) {
	if code, got, _, _ := runMaybe("nap"); code != 0 || got != nil {
		t.Errorf("no argument: exit %d, got %v", code, got)
	}
	if code, got, _, _ := runMaybe("nap", "ann"); code != 0 || !slices.Equal(got, []string{"ann"}) {
		t.Errorf("one argument: exit %d, got %v", code, got)
	}
	if code, got, _, _ := runMaybe("call", "bo"); code != 0 || !slices.Equal(got, []string{"bo"}) {
		t.Errorf("first of two: exit %d, got %v", code, got)
	}
	if code, got, _, _ := runMaybe("call", "bo", "noon"); code != 0 || !slices.Equal(got, []string{"bo", "noon"}) {
		t.Errorf("both: exit %d, got %v", code, got)
	}
}

func TestOptionalRefusesAWrongCount(t *testing.T) {
	for want, args := range map[string][]string{
		"maybe: nap takes at most one name; see `maybe nap --help`":              {"nap", "a", "b"},
		"maybe: call takes 1 or 2 arguments: who, when; see `maybe call --help`": {"call"},
	} {
		if code, got, out, errOut := runMaybe(args...); code != 2 || errOut != want+"\n" || out != "" || got != nil {
			t.Errorf("%v: exit %d, stdout %q, stderr %q", args, code, out, errOut)
		}
	}
}

func TestOptionalHelpShowsBrackets(t *testing.T) {
	_, _, out, _ := runMaybe("nap", "--help")
	if !strings.Contains(out, "maybe nap [name] [flags]") {
		t.Errorf("nap help:\n%s", out)
	}
	_, _, out, _ = runMaybe("call", "--help")
	if !strings.Contains(out, "maybe call <who> [when] [flags]") {
		t.Errorf("call help:\n%s", out)
	}
}

// ---- a command that checks it is ready ----

// ready has a command that checks something before it sets up, and one that
// doesn't. calls records what ran, in order.
func ready(broken bool, calls *[]string) *App {
	return &App{
		Name:    "ready",
		Version: "1",
		Summary: "ready checks.",
		Commands: []*Command{
			{
				Name:    "mix",
				Summary: "mix a colour",
				Args:    []string{"colour"},
				Ready: func() error {
					*calls = append(*calls, "ready")
					if broken {
						return errors.New("the paint is dry")
					}
					return nil
				},
				SetupFor: func(fs *flag.FlagSet, first string) Action {
					*calls = append(*calls, "setup")
					fs.String("name", "", "the `name`")
					return func(_ *Env, args []string) error {
						*calls = append(*calls, "run "+args[0])
						return nil
					}
				},
			},
			{
				Name:    "wipe",
				Summary: "wipe the palette",
				Setup: func(*flag.FlagSet) Action {
					*calls = append(*calls, "setup wipe")
					return func(*Env, []string) error {
						*calls = append(*calls, "run wipe")
						return nil
					}
				},
			},
		},
	}
}

func runReady(broken bool, args ...string) (code int, calls []string, stdout, stderr string) {
	var out, errb bytes.Buffer
	code = ready(broken, &calls).Run(args, &out, &errb)
	return code, calls, out.String(), errb.String()
}

func TestReadyRunsBeforeSetup(t *testing.T) {
	code, calls, _, stderr := runReady(false, "mix", "red", "--name", "n")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if len(calls) < 2 || calls[0] != "ready" || calls[len(calls)-1] != "run red" {
		t.Fatalf("calls %v", calls)
	}
	for _, c := range calls[1 : len(calls)-1] {
		if c != "setup" {
			t.Errorf("between ready and the action, want only setup: %v", calls)
		}
	}
}

func TestReadyStopsTheCommand(t *testing.T) {
	for _, args := range [][]string{
		{"mix", "red"},
		{"mix", "red", "--name", "n"},
		{"mix", "--help"},
		{"mix"}, // too few arguments: Ready still wins over the usage error
	} {
		code, calls, out, stderr := runReady(true, args...)
		if code != 1 || out != "" || stderr != "ready: the paint is dry\n" || !slices.Equal(calls, []string{"ready"}) {
			t.Errorf("%v: exit %d, stdout %q, stderr %q, calls %v", args, code, out, stderr, calls)
		}
	}
}

func TestReadyIsPerCommand(t *testing.T) {
	code, calls, _, stderr := runReady(true, "wipe")
	if code != 0 || stderr != "" || !slices.Equal(calls, []string{"setup wipe", "run wipe"}) {
		t.Errorf("wipe: exit %d, stderr %q, calls %v", code, stderr, calls)
	}
	code, calls, out, _ := runReady(true, "--help")
	if code != 0 || calls != nil || !strings.Contains(out, "mix") || !strings.Contains(out, "wipe") {
		t.Errorf("app help: exit %d, calls %v, stdout %q", code, calls, out)
	}
}

func TestMovedCommandRunsNothingAndNamesTheNewOne(t *testing.T) {
	ran := false
	app := greet(new([]string))
	app.Commands = append(app.Commands, &Command{
		Name: "kept", Summary: "kept",
		Setup: func(*flag.FlagSet) Action { return func(*Env, []string) error { ran = true; return nil } },
	})
	app.Moved = map[string]string{"old": "other old", "kept": "elsewhere"}
	for _, args := range [][]string{{"old"}, {"old", "x", "--y"}, {"old", "--help"}, {"old", "--", "a"}} {
		var out, errb bytes.Buffer
		code := app.Run(args, &out, &errb)
		if code != 2 || out.Len() != 0 || errb.String() != "greet: `greet old` is now `other old`\n" {
			t.Errorf("%v: code %d, out %q, err %q", args, code, out.String(), errb.String())
		}
	}
	// A command the app still has wins over Moved.
	var out, errb bytes.Buffer
	if code := app.Run([]string{"kept"}, &out, &errb); code != 0 || !ran {
		t.Errorf("kept: code %d, ran %v, err %q", code, ran, errb.String())
	}
	// A mistyped moved command still gets a hint.
	out.Reset()
	errb.Reset()
	if code := app.Run([]string{"ol"}, &out, &errb); code != 2 || !strings.Contains(errb.String(), "did you mean `old`?") {
		t.Errorf("ol: code %d, err %q", code, errb.String())
	}
	out.Reset()
	app.Run([]string{"--help"}, &out, &errb)
	if strings.Contains(out.String(), "old") {
		t.Errorf("help lists a moved command:\n%s", out.String())
	}
}
