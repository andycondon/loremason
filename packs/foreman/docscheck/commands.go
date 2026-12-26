package docscheck

import (
	"bytes"
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/andycondon/loremason/packs/foreman/repoprofile"
	"github.com/andycondon/loremason/packs/foreman/toolset"
)

// Commands fails a page whose code names a command or a flag that the
// program's --help doesn't show. Only the lines of code that start with the
// name of one of the programs are read, and only a command that the help above
// it lists is ever run, with --help. It is a simple reader, not a shell: where
// a <placeholder> or a quoted text stands for the word that decides, the rest
// of the command isn't judged.
//
// While a help lists commands, under a heading such as "Commands:", the next
// word that isn't a flag, or the value after one, has to be one of them. A flag
// has to stand as a whole word in the help of its command, or in the help asked
// with one of its arguments after --help.
//
// It gives at most one finding, never a warning: a line for each fault, in page
// order, and for each help that failed. A fault whose text is in passOver isn't
// reported. When ctx ends, Commands returns an error wrapping ctx.Err().
func Commands(ctx context.Context, top string, pages []Page, programs []repoprofile.Program,
	passOver []string, shell Shell,
) ([]Finding, error) {
	c := &commandCheck{ctx: ctx, top: top, shell: shell, helps: map[string]string{}}
	var report []string
	add := func(line string) {
		if !slices.Contains(report, line) {
			report = append(report, line)
		}
	}
	for _, p := range pages {
		for _, code := range codeOn(p) {
			if code.output {
				continue
			}
			for _, words := range commandsIn(code.text) {
				at := slices.IndexFunc(programs, func(p repoprofile.Program) bool { return p.Name == words[0] })
				if at < 0 {
					continue
				}
				for _, f := range c.faults(programs[at], words[1:]) {
					if !slices.Contains(passOver, f.text) {
						add(fmt.Sprintf("%s:%d: `%s` isn't a %s `%s --help` shows\n", code.page, code.line, f.text, f.kind, f.command))
					}
				}
				if err := ctx.Err(); err != nil {
					return nil, fmt.Errorf("the command check was cut short: %w", err)
				}
			}
		}
	}
	for _, line := range c.failed {
		add(line)
	}
	if len(report) == 0 {
		return nil, nil
	}
	return []Finding{{From: "commands", Text: strings.Join(report, "")}}, nil
}

type commandCheck struct {
	ctx    context.Context
	top    string
	shell  Shell
	helps  map[string]string // what each help command printed, "" when it failed
	failed []string          // a line for each command whose own help failed
}

// fault is a word that the help of a command doesn't show. text is the command
// with the word, as the report prints it.
type fault struct{ text, kind, command string }

// faults checks the words given to the program.
func (c *commandCheck) faults(p repoprofile.Program, words []string) []fault {
	name, run := p.Name, p.Run
	help := c.ask(name, run, "")
	afterFlag := false
	for listed := commandsListed(help); len(listed) > 0; listed = commandsListed(help) {
		if len(words) == 0 || words[0] == "--" {
			return nil
		}
		word := words[0]
		words = words[1:]
		flags, isFlag := flagsIn(word)
		switch {
		case isFlag:
			for _, f := range flags {
				if !shows(help, f) {
					return []fault{{name + " " + f, "flag", name}}
				}
			}
		case slices.Contains(listed, word):
			name, run = name+" "+word, run+" "+word
			help = c.ask(name, run, "")
		case afterFlag: // its value
		case !plainWord.MatchString(word):
			return nil
		default:
			return []fault{{name + " " + word, "command", name}}
		}
		afterFlag = isFlag
	}
	if help == "" {
		return nil
	}
	var missing, arguments []string
	afterFlag = false
	for _, word := range words {
		if word == "--" {
			break
		}
		flags, isFlag := flagsIn(word)
		for _, f := range flags {
			if !shows(help, f) {
				missing = append(missing, f)
			}
		}
		if !isFlag && (!afterFlag || plainWord.MatchString(word)) {
			arguments = append(arguments, word)
		}
		afterFlag = isFlag && !strings.Contains(word, "=")
	}
	var found []fault
	for _, f := range missing {
		// The flag may be one that an argument brings, as a record's type does.
		if !slices.ContainsFunc(arguments, func(a string) bool {
			return !plainWord.MatchString(a) || shows(c.ask("", run, " "+a), f)
		}) {
			found = append(found, fault{name + " " + f, "flag", name})
		}
	}
	return found
}

// ask gets the help of the command run, asked with argument after --help, once.
// A help that fails or is empty gives "", and is reported under name unless
// that is empty.
func (c *commandCheck) ask(name, run, argument string) string {
	command := run + " --help" + argument
	help, asked := c.helps[command]
	if asked || c.ctx.Err() != nil {
		return help
	}
	var out bytes.Buffer
	if err := c.shell(c.top, &out).Run(c.ctx, toolset.Command(command)); err == nil {
		help = strings.TrimSpace(out.String())
	}
	c.helps[command] = help
	if help == "" && name != "" {
		c.failed = append(c.failed, fmt.Sprintf("the commands and flags of `%s` weren't checked: its --help failed or printed nothing: %s\n",
			name, strings.Join(strings.Fields(out.String()), " ")))
	}
	return help
}

var (
	plainWord = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)
	flagWord  = regexp.MustCompile(`^--?[A-Za-z][A-Za-z0-9_-]*`)
	quoted    = regexp.MustCompile(`"[^"]*"|\B'[^']*'\B`)
	named     = regexp.MustCompile(`<[^<>]+>`)
	comment   = regexp.MustCompile(`(^|\s)#.*`)
	redirect  = regexp.MustCompile(`(^|\s)(\d|&)?(>>?|<)&?\s*[^\s>]+`)
	separator = regexp.MustCompile(`&&|\|\||;|\s\|\s|\s&(\s|$)`)
	leading   = regexp.MustCompile(`^[\s(]*(\$\s+)?((sudo|[A-Za-z_][A-Za-z0-9_]*=\S*)\s+)*`)
)

// commandsIn splits a line of code into its commands, each a list of at least
// one word. A quoted text and a <placeholder> each become <>.
func commandsIn(line string) [][]string {
	line = named.ReplaceAllString(quoted.ReplaceAllString(line, "<>"), "<>")
	line = redirect.ReplaceAllStringFunc(comment.ReplaceAllString(line, ""), func(s string) string {
		if strings.Contains(s, "<>") {
			return s
		}
		return " "
	})
	var commands [][]string
	for _, part := range separator.Split(line, -1) {
		if words := strings.Fields(leading.ReplaceAllString(part, "")); len(words) > 0 {
			commands = append(commands, words)
		}
	}
	return commands
}

// flagsIn is the flags a word writes, as in --a, [--a=x] or --a|--b, without
// their values.
func flagsIn(word string) (flags []string, isFlag bool) {
	if word == "--" || !strings.HasPrefix(strings.TrimLeft(word, "[("), "-") {
		return nil, false
	}
	for _, f := range strings.Split(word, "|") {
		if f = flagWord.FindString(strings.TrimLeft(f, "[(")); f != "" {
			flags = append(flags, f)
		}
	}
	return flags, true
}

// shows reports whether the flag stands as a whole word in the help. A
// one-letter flag may be written there with one dash or two.
func shows(help, flag string) bool {
	letters := strings.TrimLeft(flag, "-")
	dashes := flag[:len(flag)-len(letters)]
	if len(letters) == 1 {
		dashes = "--?"
	}
	return flag == "--help" || regexp.MustCompile(`(^|[^\w-])`+dashes+letters+`($|[^\w-])`).MatchString(help)
}

// commandsListed is the commands a help lists: the first word of each entry
// under an unindented heading that says commands and ends in a colon. A line
// indented further than the first entry continues the one before.
func commandsListed(help string) []string {
	var listed []string
	listing, entry := false, -1 // entry is the entries' indentation
	for _, line := range strings.Split(help, "\n") {
		trimmed := strings.TrimSpace(line)
		indent := len(line) - len(strings.TrimLeft(line, " \t"))
		switch {
		case trimmed == "":
		case indent == 0:
			listing = strings.HasSuffix(trimmed, ":") && strings.Contains(strings.ToLower(trimmed), "commands")
			entry = -1
		case listing && (entry < 0 || indent == entry):
			entry = indent
			listed = append(listed, strings.TrimRight(strings.Fields(trimmed)[0], ",:"))
		}
	}
	return listed
}
