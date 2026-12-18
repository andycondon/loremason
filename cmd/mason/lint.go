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
		"or defines two groups as rest; " +
		"with none, it says so and makes only its general checks. Each problem is printed as file:line: code: message, the file relative to that folder. " +
		"It exits 1 when it reports a problem.",
	Args:     []string{"folder"},
	Optional: true,
	Setup:    func(*flag.FlagSet) cli.Action { return runLint },
}

// runLint loads the repo and its lint profile, refusing a profile it can't use
// before any check, prints each problem the checks report and a count, and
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
	for _, s := range repo.UnreadFields() {
		env.Notef("%s:%d: can't read its frontmatter as YAML (%s), so its agent: isn't checked", s.Path, s.FieldsErr.Line, s.FieldsErr.Msg)
	}
	problems := pluginlint.Lint(pluginlint.Input{Repo: repo, Profile: profile})
	for _, p := range problems {
		fmt.Fprintln(env.Stdout, p)
	}
	fmt.Fprintf(env.Stdout, "%s: %s\n", words.Plural(len(repo.Plugins), "plugin"), words.Plural(len(problems), "problem"))
	if len(problems) > 0 {
		return cli.ErrFailed
	}
	return nil
}
