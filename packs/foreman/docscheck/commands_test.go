package docscheck_test

import (
	"context"
	"errors"
	"testing"

	"github.com/andycondon/loremason/packs/foreman/docscheck"
	"github.com/andycondon/loremason/packs/foreman/repoprofile"
	"github.com/andycondon/loremason/packs/foreman/toolset"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// cliHelp is help as internal/cli prints it.
const cliHelp = "tool does things.\n\n" +
	"Usage:\n  tool <command> [arguments]\n\n" +
	"Commands:\n" +
	"  new     create a record\n" +
	"  where   show where it stands\n" +
	"  wipe    delete all\n\n" +
	"Run `tool <command> --help` for a command's arguments and flags.\n\n" +
	"Flags:\n" +
	"  --dir <folder>   the folder\n" +
	"  --version        print the version and exit\n" +
	"  --help           show this help\n"

const newHelp = "Usage:\n  tool new <record type> [flags]\n\ncreate a record\n\nFlags:\n" +
	"  --title <title>   the title\n  --part-of <record>   a link\n  --m <reason>   why\n  --help   show this help\n"

const taskHelp = "Usage:\n  tool new <record type> [flags]\n\nFlags:\n  --blocked-by <record>   a link\n"

const whereHelp = "Usage:\n  tool where [flags]\n\nFlags:\n  --help   show this help\n"

// cobraHelp is help as cobra prints it.
const cobraHelp = "Kube does things.\n\n" +
	"Usage:\n  kube [command]\n\n" +
	"Available Commands:\n" +
	"  get         Display resources,\n" +
	"                 wrapped onto a second line\n" +
	"  help        Help about any command\n\n" +
	"Flags:\n" +
	"  -h, --help               help for kube\n" +
	"  -n, --namespace string   the namespace\n" +
	"  -v, --verbose            say more\n\n" +
	"Use \"kube [command] --help\" for more information about a command.\n"

const cobraGetHelp = "Usage:\n  kube get [flags]\n\nFlags:\n  -o, --output string   format\n"

var programs = []repoprofile.Program{{Name: "tool", Run: "go run ./cmd/tool"}, {Name: "kube", Run: "kube"}}

func helps() *shell {
	return &shell{results: map[toolset.Command]result{
		"go run ./cmd/tool --help":              {output: cliHelp},
		"go run ./cmd/tool 'new' --help":        {output: newHelp},
		"go run ./cmd/tool 'new' --help 'task'": {output: taskHelp},
		"go run ./cmd/tool 'where' --help":      {output: whereHelp},
		"go run ./cmd/tool 'wipe' --help":       {output: whereHelp},
		"kube --help":                           {output: cobraHelp},
		"kube 'get' --help":                     {output: cobraGetHelp},
	}}
}

func commands(t *testing.T, s *shell, text string, passOver ...string) []docscheck.Finding {
	t.Helper()
	found, err := docscheck.Commands(context.Background(), "/repo",
		[]docscheck.Page{{Name: "docs/a.md", Text: text}}, programs, passOver, s.make)
	require.NoError(t, err)
	return found
}

func code(lines string) string { return "```sh\n" + lines + "\n```\n" }

func faults(lines string) []docscheck.Finding {
	return []docscheck.Finding{{From: "commands", Text: lines}}
}

func ran(s *shell) []toolset.Command {
	var all []toolset.Command
	for _, r := range s.ran {
		all = append(all, r.command)
	}
	return all
}

func TestCommandsAndFlagsThatHelpShowsPass(t *testing.T) {
	for _, line := range []string{
		"tool where",
		"$ sudo A=1 B=<a folder> tool new thing --title \"a --bogus title\"",
		"tool new <type> --title=x [--part-of <a record>]... -m why",
		"tool new x --title|--part-of -- --bogus",
		"tool new x [--title | --part-of]",
		"tool --dir bogus where # tool bogus",
		"tool --version > out.txt 2>&1",
		"tool where && echo tool bogus",
		"tool <command> --bogus",
		"tool [pack] && tool bogus",
		"tool … bogus",
		"(cd x; tool where)",
		"kube -n bogus get pods -o wide",
		"kube -v get --output=json",
		"other bogus --bogus",
	} {
		assert.Empty(t, commands(t, helps(), code(line)), line)
	}
}

func TestACommandThatHelpDoesntShowIsReportedAndNeverRun(t *testing.T) {
	s := helps()
	found := commands(t, s, "# A\n\nRun `tool frobnicate --force`.\n")
	assert.Equal(t, faults("docs/a.md:3: `tool frobnicate` isn't a command `tool --help` shows\n"), found)
	assert.Equal(t, []run{{"/repo", "go run ./cmd/tool --help"}}, s.ran)
}

func TestACommandRunsAfterEachSeparator(t *testing.T) {
	found := commands(t, helps(), code("tool where && tool a || tool b; tool c | tool d"))
	require.Len(t, found, 1)
	for _, word := range []string{"a", "b", "c", "d"} {
		assert.Contains(t, found[0].Text, "`tool "+word+"`")
	}
}

func TestACommandIsReadPastWhatStandsBeforeIt(t *testing.T) {
	for _, before := range []string{"$ ", "sudo ", "A=1 ", "B=<a folder> "} {
		assert.Equal(t, faults("docs/a.md:2: `tool bogus` isn't a command `tool --help` shows\n"),
			commands(t, helps(), code(before+"tool bogus")), before)
	}
}

func TestOnlyThePromptedLinesOfABlockAreRead(t *testing.T) {
	assert.Empty(t, commands(t, helps(), code("$ tool where\ntool started on port 1")))
	assert.Equal(t, faults("docs/a.md:4: `tool bogus` isn't a command `tool --help` shows\n"),
		commands(t, helps(), code("$ tool where\ntool started on port 1\n  $ tool \\\nbogus")))
}

func TestALoneAmpersandEndsACommand(t *testing.T) {
	assert.Equal(t, faults("docs/a.md:2: `tool bogus` isn't a command `tool --help` shows\n"),
		commands(t, helps(), code("tool where & tool bogus")))
	for _, line := range []string{"tool where &", "(tool where &)", "tool new a -> b"} {
		assert.Empty(t, commands(t, helps(), code(line)), line)
	}
}

func TestARedirectionEndsTheWordBeforeIt(t *testing.T) {
	assert.Equal(t, faults("docs/a.md:2: `tool where --nope` isn't a flag `tool where --help` shows\n"),
		commands(t, helps(), code("tool where>out --nope")))
}

func TestAFlagThatNeitherHelpShowsNamesBoth(t *testing.T) {
	assert.Equal(t,
		faults("docs/a.md:2: `tool new --nope` isn't a flag `tool new --help` or `tool new --help task` shows\n"),
		commands(t, helps(), code("tool new task --nope")))
}

func TestAFlagWhoseSecondHelpFailsNamesTheFirst(t *testing.T) {
	s := helps()
	s.results["go run ./cmd/tool 'new' --help 'task'"] = result{err: errExit}
	assert.Equal(t, faults("docs/a.md:2: `tool new --nope` isn't a flag `tool new --help` shows\n"),
		commands(t, s, code("tool new task --nope")))
}

func TestAnApostropheOpensNoQuote(t *testing.T) {
	assert.Equal(t, faults("docs/a.md:1: `tool can't` isn't a command `tool --help` shows\n"),
		commands(t, helps(), "`tool can't reach it`"))
}

func TestOnlyEntriesAreCommands(t *testing.T) {
	assert.Equal(t, faults("docs/a.md:1: `kube wrapped` isn't a command `kube --help` shows\n"),
		commands(t, helps(), "`kube wrapped`"))
}

func TestAFlagThatHelpDoesntShowIsReportedInPageOrder(t *testing.T) {
	found := commands(t, helps(), code("tool new --part\ntool --colour where\nkube get -x\ntool new --part"))
	assert.Equal(t, faults("docs/a.md:2: `tool new --part` isn't a flag `tool new --help` shows\n"+
		"docs/a.md:3: `tool --colour` isn't a flag `tool --help` shows\n"+
		"docs/a.md:4: `kube get -x` isn't a flag `kube get --help` shows\n"+
		"docs/a.md:5: `tool new --part` isn't a flag `tool new --help` shows\n"), found)
	assert.Equal(t, faults("docs/a.md:2: `tool new --bogus` isn't a flag `tool new --help` shows\n"),
		commands(t, helps(), code("tool new [--title | --bogus]")))
}

func TestAFlagShownOnceTheCommandHasAnArgumentPasses(t *testing.T) {
	s := helps()
	assert.Empty(t, commands(t, s, code("tool new --title x task --blocked-by y")))
	assert.Equal(t, []toolset.Command{
		"go run ./cmd/tool --help",
		"go run ./cmd/tool 'new' --help",
		"go run ./cmd/tool 'new' --help 'task'",
	}, ran(s))
}

func TestAFlagPassesWhenAPlaceholderStandsForTheArgumentThatBringsIt(t *testing.T) {
	assert.Empty(t, commands(t, helps(), code("tool new <type> --blocked-by <record>")))
}

func TestAPlaceholderAfterAnUnknownFlagHidesNothing(t *testing.T) {
	assert.Len(t, commands(t, helps(), code("tool where --bogus <x>")), 1)
	assert.Len(t, commands(t, helps(), code("tool new task --bogus <x>")), 1)
}

func TestAFlagGivenBeforeTheArgumentThatBringsItPasses(t *testing.T) {
	assert.Empty(t, commands(t, helps(), code("tool new --blocked-by abc task")))
}

func TestEachHelpIsAskedForOnce(t *testing.T) {
	s := helps()
	assert.Empty(t, commands(t, s, "`tool where --help` `tool where y` `tool --help` `tool`"))
	assert.Equal(t, []toolset.Command{"go run ./cmd/tool --help", "go run ./cmd/tool 'where' --help"}, ran(s))
}

func TestAProgramNoPageNamesIsntRun(t *testing.T) {
	s := helps()
	assert.Empty(t, commands(t, s, "`other thing`"))
	assert.Empty(t, s.ran)
}

func TestAHelpThatFailsLeavesItsNamesUnchecked(t *testing.T) {
	s := helps()
	s.results["go run ./cmd/tool 'where' --help"] = result{"boom\nbang\n", errExit}
	s.results["kube --help"] = result{}
	found := commands(t, s, code("tool where --a\ntool where --b\nkube bogus\ntool bogus"))
	assert.Equal(t, faults(
		"the commands and flags of `tool where` weren't checked: `tool where --help` printed boom bang\n"+
			"the commands and flags of `kube` weren't checked: `kube --help` printed nothing\n"+
			"docs/a.md:5: `tool bogus` isn't a command `tool --help` shows\n"), found)
}

func TestTextThatIsPassedOverIsntReported(t *testing.T) {
	assert.Empty(t, commands(t, helps(), code("tool frobnicate\ntool new --colour"),
		"tool frobnicate", "tool new --colour"))
}

func TestACancelledContextGivesNoCommandFinding(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := helps()
	s.cancel = cancel
	found, err := docscheck.Commands(ctx, "/repo",
		[]docscheck.Page{{Name: "a.md", Text: "`tool bogus`"}}, programs, nil, s.make)
	require.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, found)
}

func TestCommandsNotCheckedSaysWhy(t *testing.T) {
	assert.Equal(t, faults("the commands and flags weren't checked: no profile"),
		docscheck.CommandsNotChecked(errors.New("no profile")))
}
