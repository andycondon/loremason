package main

import (
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/pluginlint"
	"github.com/andycondon/loremason/internal/words"
)

// lintCmd checks a repo's plugin marketplace against what it ships. It reads
// no workspace: it lints the folder named, or this one.
var lintCmd = &cli.Command{
	Name:    "lint",
	Summary: "check a repo's plugin marketplace against the plugins, skills and agents it ships",
	Detail: "It lints the folder named, by default this one, which must hold .claude-plugin/marketplace.json, " +
		"and reads no workspace. " +
		"It reads the folder's .mason-lint.yaml, if there is one, and refuses it before any check runs when it isn't valid YAML, doesn't start with version: 1, " +
		"doesn't match the profile format's JSON Schema, names a group, plugin, skill or agent that isn't there, lists one plugin in two groups, " +
		"defines two groups as rest, or has a scan entry that leaves the repo or isn't a valid glob, or has a tables entry whose file is outside the repo; " +
		"with none, it says so and makes only its general checks. " +
		"It reads references only from each shipped skill's frontmatter agent: field, and from Markdown code spans whose whole text is <prefix>:<name>, " +
		"with an optional leading / and arguments after a space, in the frontmatter description: and body of shipped skills and agents and in the files the profile's scan list names; " +
		"never from plain prose or fenced code. " +
		"It reports a reference that names nothing shipped, an agent: value with no plugin prefix, " +
		"and a prefix that is no shipped plugin unless the profile's not_plugins lists it, " +
		"and notes a scan entry that matches no file and a skill or agent whose frontmatter it can't read as YAML, " +
		"leaving its description unread and, for a skill, reading only its agent: field; " +
		"it reports an agent: field it can't read, or that isn't one line of text (a list, a map, a number, or several lines), as unread-agent-field. " +
		"It reports a reference in a shipped skill or agent, a code span or an agent: field, that names a skill or agent of another plugin which a naming rule in the profile forbids it to name; a plugin may always name its own. " +
		"It reports a table the profile's tables list maps that it can't find in its file by the text of its first header cell; for a table of skills or agents, each shipped skill or agent it has no row for, and each row whose first cell's <plugin>:<name> names no shipped one; for a table of plugins, each shipped plugin it has no row for, each row whose first cell names no shipped plugin, and in a plugin's row each of its skills and agents the other cells' code spans don't name by bare name, and each bare name there it ships as neither. " +
		"A row of a table of skills or agents whose first cell names no <plugin>:<name> is reported too; in a table of plugins, a row whose first cell holds no bare name is reported, and whether a name is a skill or an agent isn't checked. " +
		"A stale row in a file whose references are read is reported once, as unknown-reference or unknown-prefix. " +
		"Each problem is printed as file:line: code: message, the file relative to that folder. " +
		"It exits 1 when it reports a problem.",
	Args:     []string{"folder"},
	Optional: true,
	Setup:    func(*flag.FlagSet) cli.Action { return runLint },
}

// runLint loads the repo and its lint profile, refusing a profile it can't use
// before any check, reads the files the profile names to scan, prints each problem the checks report and a count, and
// fails when there is any.
func runLint(env *cli.Env, args []string) error {
	dir := "."
	if len(args) > 0 {
		dir = args[0]
		if dir == "" {
			return cli.Usagef("the folder can't be empty")
		}
	}
	fi, err := os.Stat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%s doesn't exist; name a folder that holds a plugin marketplace", dir)
	}
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		return fmt.Errorf("%s isn't a folder; name a folder that holds a plugin marketplace", dir)
	}
	fsys := os.DirFS(dir)
	repo, err := pluginlint.Load(fsys)
	if errors.Is(err, pluginlint.ErrNoMarketplace) {
		return fmt.Errorf("%s: %w; lint the top of a repo that holds a plugin marketplace", dir, err)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", dir, err)
	}
	profile, err := pluginlint.LoadProfile(fsys, repo)
	var refused *pluginlint.ProfileError
	switch {
	case errors.Is(err, pluginlint.ErrNoProfile):
		profile = nil
		env.Notef("found no %s; running only the general checks", pluginlint.ProfilePath)
	case errors.As(err, &refused):
		for _, r := range refused.Refusals {
			fmt.Fprintln(env.Stderr, r)
		}
		return fmt.Errorf("%s: refused %s, so no check ran", dir, pluginlint.ProfilePath)
	case err != nil:
		return fmt.Errorf("%s: %w", dir, err)
	}
	scanned, unmatched, err := pluginlint.ReadScan(fsys, repo, profile)
	if err != nil {
		return fmt.Errorf("%s: %w", dir, err)
	}
	for _, e := range unmatched {
		env.Notef("%s:%d: the scan entry %q matches no file, so nothing is checked for it", pluginlint.ProfilePath, e.Line, e.Path)
	}
	tables, err := pluginlint.ReadTables(fsys, profile)
	if err != nil {
		return fmt.Errorf("%s: %w", dir, err)
	}
	for _, s := range repo.UnreadFields() {
		env.Notef("%s:%d: can't read its frontmatter as YAML (%s), so its description goes unread and, for a skill, only its agent: field is read", s.Path, s.FieldsErr.Line, s.FieldsErr.Msg)
	}
	problems := pluginlint.Lint(pluginlint.Input{Repo: repo, Profile: profile, Scanned: scanned, Tables: tables})
	for _, p := range problems {
		fmt.Fprintln(env.Stdout, p)
	}
	fmt.Fprintf(env.Stdout, "%s: %s\n", words.Plural(len(repo.Plugins), "plugin"), words.Plural(len(problems), "problem"))
	if len(problems) > 0 {
		return cli.ErrFailed
	}
	return nil
}
