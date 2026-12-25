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
// program's --help doesn't show. No list of commands is kept: each name is
// looked for in what the program prints.
//
// A command of a page's code is read when its first word, after a "$ " prompt,
// sudo and NAME=value settings, is the name of one of the programs; &&, ||, ;,
// | and an & that stands as its own word start another, and # starts a
// comment. A > ends the word before it, unless it is part of a redirection such
// as 2>, a <placeholder> or an arrow. In a code block with a "$ " prompt, only
// the prompted lines are read, with the lines a backslash joins to them: the
// others are what was printed. A program is asked for help by
// running its run, the command's words and --help with shell in the folder
// top, once each. Only a command that the help above it lists is ever run.
//
// While a help lists commands, under a heading such as "Commands:", the next
// word that isn't a flag or a flag's value has to be one of them; a
// placeholder there leaves the rest of the line unread. A flag has to stand as
// a whole word in the help of the command it is given to, or, for a command
// that lists none, in the help asked with its first argument after --help.
// --help is always shown.
//
// A one-dash word is looked for whole, so joined short flags (-av) and a short
// flag with its value attached (-ojson) are reported unless the help shows them
// so or passOver holds them.
//
// It gives at most one finding, never a warning: a line for each fault, in page
// order, naming the page, the line and the text that is wrong, and a line for
// each help that failed or printed nothing, whose names aren't checked. A fault
// whose text is in passOver isn't reported. When ctx ends, Commands returns an
// error wrapping ctx.Err().
func Commands(ctx context.Context, top string, pages []Page, programs []repoprofile.Program,
	passOver []string, shell Shell,
) ([]Finding, error) {
	c := &commandCheck{
		ctx: ctx, top: top, shell: shell, passOver: passOver,
		helps: map[toolset.Command]help{}, reported: map[string]bool{},
	}
	for _, p := range pages {
		for _, code := range codeOn(p) {
			if code.output {
				continue
			}
			if err := c.line(code, programs); err != nil {
				return nil, err
			}
		}
	}
	if c.report.Len() == 0 {
		return nil, nil
	}
	return commandsFinding(c.report.String()), nil
}

// CommandsNotChecked is the finding that the commands and flags couldn't be
// checked, with the whole of why. It fails the check.
func CommandsNotChecked(why error) []Finding {
	return commandsFinding("the commands and flags weren't checked: " + why.Error())
}

func commandsFinding(text string) []Finding {
	return []Finding{{From: "commands", Text: text}}
}

type commandCheck struct {
	ctx      context.Context
	top      string
	shell    Shell
	passOver []string
	helps    map[toolset.Command]help // what has been asked, by the command that asked
	report   strings.Builder
	reported map[string]bool // the lines of the report
}

// help is what a program printed when asked for it. ok is false when it failed
// or printed nothing.
type help struct {
	text string
	ok   bool
}

func (c *commandCheck) add(line string) {
	if !c.reported[line] {
		c.reported[line] = true
		c.report.WriteString(line)
	}
}

// fault reports that the help of the command named doesn't show the word given
// to it, which is a kind of name: a command or a flag. argument, when there is
// one, is what a second help, asked with it after --help, didn't show it for.
func (c *commandCheck) fault(code codeLine, command, word, kind, argument string) {
	written := command + " " + word
	if !slices.Contains(c.passOver, written) {
		asked := "`" + command + " --help`"
		if argument != "" {
			asked += " or `" + command + " --help " + argument + "`"
		}
		c.add(fmt.Sprintf("%s:%d: `%s` isn't a %s %s shows\n", code.page, code.line, written, kind, asked))
	}
}

// ask gets the help of the program's command, asked with argument after --help
// when there is one. A command's own help that fails or prints nothing is
// reported.
func (c *commandCheck) ask(p repoprofile.Program, words []string, argument string) (help, error) {
	line := p.Run
	for _, w := range words {
		line += " " + quote(w)
	}
	line += " --help"
	if argument != "" {
		line += " " + quote(argument)
	}
	command := toolset.Command(line)
	if h, asked := c.helps[command]; asked {
		return h, nil
	}
	if err := c.ctx.Err(); err != nil {
		return help{}, fmt.Errorf("the command check was cut short: %w", err)
	}
	var out bytes.Buffer
	runErr := c.shell(c.top, &out).Run(c.ctx, command)
	if err := c.ctx.Err(); err != nil {
		return help{}, fmt.Errorf("the command check was cut short: %w", err)
	}
	h := help{text: out.String()}
	h.ok = runErr == nil && strings.TrimSpace(h.text) != ""
	c.helps[command] = h
	if !h.ok && argument == "" {
		said := strings.Join(strings.Fields(h.text), " ")
		if said == "" && runErr != nil {
			said = runErr.Error()
		}
		if said == "" {
			said = "nothing"
		}
		name := strings.Join(append([]string{p.Name}, words...), " ")
		c.add(fmt.Sprintf("the commands and flags of `%s` weren't checked: `%s --help` printed %s\n", name, name, said))
	}
	return h, nil
}

// line checks each command of the line of code that runs one of the programs.
func (c *commandCheck) line(code codeLine, programs []repoprofile.Program) error {
	for i, words := range commandsIn(code.text) {
		if i == 0 && len(words) > 0 && words[0] == "$" {
			words = words[1:]
		}
		for len(words) > 0 && (words[0] == "sudo" || setting.MatchString(words[0])) {
			words = words[1:]
		}
		if len(words) == 0 {
			continue
		}
		at := slices.IndexFunc(programs, func(p repoprofile.Program) bool { return p.Name == words[0] })
		if at < 0 {
			continue
		}
		unread, err := c.command(code, programs[at], arguments(words[1:]))
		if err != nil || unread {
			return err
		}
	}
	return nil
}

// command checks the words given to the program. unread is true when a
// placeholder stands where a command belongs, so the rest of the line can't be
// judged.
func (c *commandCheck) command(code codeLine, p repoprofile.Program, words []string) (unread bool, err error) {
	var path []string // the command's words so far
	for {
		if len(words) == 0 {
			return false, nil
		}
		if len(words) == 1 && words[0] == "--help" {
			return false, nil
		}
		h, err := c.ask(p, path, "")
		if err != nil || !h.ok {
			return false, err
		}
		listed := commandsListed(h.text)
		if len(listed) == 0 {
			return false, c.flags(code, p, path, h, words)
		}
		name := strings.Join(append([]string{p.Name}, path...), " ")
		word := words[0]
		words = words[1:]
		if word == "--" {
			return false, nil
		}
		if flags, isFlag := flagsIn(word); isFlag {
			for _, f := range flags {
				if !shows(h.text, f) {
					c.fault(code, name, f, "flag", "")
					// Whether the next word is its value can't be told.
					return false, nil
				}
			}
			words = afterValue(h.text, word, flags, words)
			continue
		}
		if placeholder(word) {
			return true, nil
		}
		if !slices.Contains(listed, word) {
			c.fault(code, name, word, "command", "")
			return false, nil
		}
		path = append(path, word)
	}
}

// flags checks the flags given to a command whose help, h, lists no commands.
func (c *commandCheck) flags(code codeLine, p repoprofile.Program, path []string, h help, words []string) error {
	var given []string
	var arguments []string // the words that are neither a flag nor a flag's value
	for len(words) > 0 && words[0] != "--" {
		word := words[0]
		words = words[1:]
		if flags, isFlag := flagsIn(word); isFlag {
			given = append(given, flags...)
			words = afterValue(h.text, word, flags, words)
			// A placeholder after a flag this help lacks is taken for its value.
			if len(words) > 0 && placeholder(words[0]) && !strings.Contains(word, "=") &&
				slices.ContainsFunc(flags, func(f string) bool { return !shows(h.text, f) }) {
				words = words[1:]
			}
		} else {
			arguments = append(arguments, word)
		}
	}
	name := strings.Join(append([]string{p.Name}, path...), " ")
	for _, f := range given {
		if shows(h.text, f) {
			continue
		}
		// The flag may be one that the argument brings, and a placeholder
		// doesn't say which argument that is.
		if slices.ContainsFunc(arguments, placeholder) {
			continue
		}
		shown, also, err := c.shownWith(p, path, arguments, f)
		if err != nil {
			return err
		}
		if !shown {
			c.fault(code, name, f, "flag", also)
		}
	}
	return nil
}

// shownWith reports whether the command's help with one of the arguments shows
// the flag. Each is tried, since the first may be the value of a flag that the
// command's own help lacks. also is the first argument whose help was read and
// lacks the flag.
func (c *commandCheck) shownWith(p repoprofile.Program, path, arguments []string, flag string) (shown bool, also string, err error) {
	for _, argument := range arguments {
		if !plainWord.MatchString(argument) {
			continue
		}
		// --help comes first, so the program doesn't act on the word.
		h, err := c.ask(p, path, argument)
		if err != nil {
			return false, "", err
		}
		if !h.ok {
			continue
		}
		if shows(h.text, flag) {
			return true, "", nil
		}
		if also == "" {
			also = argument
		}
	}
	return false, also, nil
}

var (
	setting   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)
	plainWord = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)
	flagName  = regexp.MustCompile(`^--?[A-Za-z?]([A-Za-z0-9_.-]*[A-Za-z0-9_])?$`)
	redirect  = regexp.MustCompile(`^((\d*|&)>|<<|<$|<[^>]+$)`)
	bare      = regexp.MustCompile(`^(\d*|&)(>>?|<<?)$`) // its target is the next word
	columnEnd = regexp.MustCompile(`\s{2,}|\t`)
	// what a > carries on: nothing, the start of a redirection or of an arrow
	beforeRedirect = regexp.MustCompile(`^(\d*|&)$|[>=-]$`)
)

// commandsIn splits a line of code into its commands, each a list of words. A
// quoted text and a <placeholder> are each part of one word, and a comment is
// left out.
func commandsIn(line string) [][]string {
	var commands [][]string
	var words []string
	var word strings.Builder
	depth := 0 // of the brackets, inside which | is between alternatives
	endWord := func() {
		if word.Len() > 0 {
			words = append(words, word.String())
			word.Reset()
		}
	}
	endCommand := func() {
		endWord()
		commands = append(commands, words)
		words, depth = nil, 0
	}
	for i := 0; i < len(line); i++ {
		b, rest := line[i], line[i+1:]
		switch {
		case b == ' ' || b == '\t':
			endWord()
			continue
		case b == '#' && word.Len() == 0:
			endCommand()
			return commands
		case b == ';':
			endCommand()
			continue
		// An & on its own runs the command before it in the background.
		case b == '&' && word.Len() == 0 && (rest == "" || strings.ContainsRune(" \t;)", rune(rest[0]))):
			endCommand()
			continue
		case (b == '&' || b == '|') && rest != "" && rest[0] == b:
			endCommand()
			i++
			continue
		case b == '|' && depth == 0 && (word.Len() == 0 || !strings.HasPrefix(rest, "-")):
			endCommand()
			continue
		case b == '\\' && rest != "":
			word.WriteString(line[i : i+2])
			i++
			continue
		// An apostrophe inside a word opens no quote.
		case (b == '"' || b == '\'') && opensQuote(word.String()):
			if end := strings.IndexByte(rest, b); end >= 0 {
				word.WriteString(line[i : i+end+2])
				i += end + 1
				continue
			}
		case b == '<' && rest != "" && !strings.ContainsRune(" <(", rune(rest[0])):
			if end := strings.IndexAny(rest, "<>"); end >= 0 && rest[end] == '>' {
				word.WriteString(line[i : i+end+2])
				i += end + 1
				continue
			}
		case b == '>' && !beforeRedirect.MatchString(word.String()):
			endWord()
		case b == '[' || b == '(':
			depth++
		case (b == ']' || b == ')') && depth > 0:
			depth--
		}
		word.WriteByte(b)
	}
	endCommand()
	return commands
}

func opensQuote(word string) bool {
	return word == "" || strings.ContainsRune("=[(", rune(word[len(word)-1]))
}

// arguments leaves out the words that are the shell's: redirections, a lone |,
// and the ) that closes a subshell.
func arguments(words []string) []string {
	var kept []string
	for i := 0; i < len(words); i++ {
		w := words[i]
		if !strings.Contains(w, "(") {
			w = strings.TrimRight(w, ")")
		}
		switch {
		case bare.MatchString(w):
			i++
		case w == "" || w == "|" || redirect.MatchString(w):
		default:
			kept = append(kept, w)
		}
	}
	return kept
}

// flagsIn is the flags a word writes, as in --a, [--a=x] or --a|--b, without
// their values. isFlag is true for a word that starts as a flag does, even when
// it names none that can be judged.
func flagsIn(word string) (flags []string, isFlag bool) {
	trimmed := strings.TrimLeft(word, "[(")
	if len(trimmed) < 2 || trimmed[0] != '-' || trimmed == "--" {
		return nil, false
	}
	for _, f := range strings.Split(trimmed, "|") {
		f, _, _ = strings.Cut(strings.TrimLeft(f, "[("), "=")
		f = strings.TrimRight(f, "[])…,.:;")
		if flagName.MatchString(f) {
			flags = append(flags, f)
		}
	}
	return flags, true
}

// shows reports whether the flag stands as a whole word in the help. A
// one-letter flag may be written there with one dash or two.
func shows(text, flag string) bool {
	if flag == "--help" {
		return true
	}
	written := []string{flag}
	if letter := strings.TrimLeft(flag, "-"); len(letter) == 1 {
		written = []string{"-" + letter, "--" + letter}
	}
	for _, f := range written {
		if regexp.MustCompile(`(^|[^A-Za-z0-9_-])` + regexp.QuoteMeta(f) + `($|[^A-Za-z0-9_-])`).MatchString(text) {
			return true
		}
	}
	return false
}

// afterValue is the words left once the value of the flag word is passed over,
// when the next word is one.
func afterValue(text, word string, flags, words []string) []string {
	if len(words) == 0 || strings.Contains(word, "=") || !slices.ContainsFunc(flags, func(f string) bool {
		return takesValue(text, f)
	}) {
		return words
	}
	if _, isFlag := flagsIn(words[0]); isFlag || words[0] == "--" {
		return words
	}
	return words[1:]
}

// takesValue reports whether the help's entry for the flag names a value: the
// entry's first column holds a word that isn't a flag, as in "--a <x>" and
// cobra's "-a, --all string".
func takesValue(text, flag string) bool {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "-") {
			continue
		}
		column := line
		if end := columnEnd.FindStringIndex(line); end != nil {
			column = line[:end[0]]
		}
		names := strings.FieldsFunc(column, func(r rune) bool { return r == ' ' || r == ',' })
		if slices.ContainsFunc(names, func(n string) bool { return strings.TrimLeft(n, "-") == strings.TrimLeft(flag, "-") }) {
			return slices.ContainsFunc(names, func(n string) bool { return !strings.HasPrefix(n, "-") })
		}
	}
	return false
}

// commandsListed is the commands a help lists: the first word of each entry
// under an unindented heading that says commands and ends in a colon. A line
// indented further than the first entry continues the one before.
func commandsListed(text string) []string {
	var listed []string
	listing := false
	entry := -1 // the entries' indentation
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		indent := len(line) - len(strings.TrimLeft(line, " \t"))
		switch {
		case trimmed == "":
		case indent == 0:
			listing = strings.HasSuffix(trimmed, ":") && strings.Contains(strings.ToLower(trimmed), "commands")
			entry = -1
		case listing:
			if entry < 0 {
				entry = indent
			}
			if indent == entry {
				listed = append(listed, strings.TrimRight(strings.Fields(trimmed)[0], ",:"))
			}
		}
	}
	return listed
}

// placeholder reports whether a word stands for one the reader is to choose.
func placeholder(word string) bool {
	return strings.ContainsAny(word[:1], "<[({$") || strings.Contains(word, "…") || strings.Contains(word, "...")
}
