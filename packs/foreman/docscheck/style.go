package docscheck

import (
	"bytes"
	"context"
	"embed"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"github.com/andycondon/loremason/packs/foreman/toolset"
)

//go:embed style
var styleFiles embed.FS

// StyleRules is foreman's own style rules as Vale config: vale.ini at the root,
// with the folder of rule files it names. A copy of it on disk is what Style
// runs Vale with.
func StyleRules() fs.FS {
	rules, err := fs.Sub(styleFiles, "style")
	if err != nil {
		panic(err) // the folder is embedded, so this can't happen
	}
	return rules
}

// valeBatch is how many pages one run of Vale is given: sh takes the command as
// one argument, which Linux limits to 128 KB.
const valeBatch = 200

// Style warns when a page breaks one of foreman's style rules, which it has
// Vale check. pages are paths relative to the folder top, and rules is a
// folder that holds a copy of StyleRules; Vale reads no other config.
//
// It gives at most one finding, always a warning: what Vale printed, a line
// for each fault, naming the page, the line and the rule. Vale not running, or
// not being installed, is a warning too. When ctx ends, Style returns an error
// wrapping ctx.Err().
func Style(ctx context.Context, top string, pages []string, rules string, shell Shell) ([]Finding, error) {
	if len(pages) == 0 {
		return nil, nil
	}
	found, err := installed(ctx, top, "vale", shell)
	if err != nil {
		return nil, err
	}
	if !found {
		return styleWarning("vale isn't installed, so the style rules weren't checked"), nil
	}
	config := quote(filepath.Join(rules, "vale.ini"))
	var text strings.Builder
	for batch := range slices.Chunk(pages, valeBatch) {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("the style check was cut short: %w", err)
		}
		command := "vale --config=" + config + " --no-global --output=line --sort --"
		for _, p := range batch {
			command += " " + quote(p)
		}
		var out bytes.Buffer
		err := shell(top, &out).Run(ctx, toolset.Command(command))
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, fmt.Errorf("the style check was cut short: %w", ctxErr)
		}
		// Vale exits 0 when it has only warnings, so what it printed decides.
		printed := out.String()
		if printed == "" && err != nil {
			printed = err.Error()
		}
		if printed == "" {
			continue
		}
		text.WriteString(strings.TrimSuffix(printed, "\n") + "\n")
	}
	if text.Len() == 0 {
		return nil, nil
	}
	return styleWarning(text.String()), nil
}

// StyleNotChecked is the warning that the style rules couldn't be checked, with
// the whole of why. Such a failure never fails the check.
func StyleNotChecked(why error) []Finding {
	return styleWarning("the style rules weren't checked: " + why.Error())
}

func styleWarning(text string) []Finding {
	return []Finding{{From: "style", Warning: true, Text: text}}
}

// installed reports whether sh, run in top, finds the program. It fails only
// when ctx ends.
func installed(ctx context.Context, top, program string, shell Shell) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, fmt.Errorf("%s wasn't run: %w", program, err)
	}
	err := shell(top, io.Discard).Run(ctx, toolset.Command("command -v "+quote(program)))
	if ctxErr := ctx.Err(); ctxErr != nil {
		return false, fmt.Errorf("%s wasn't run: %w", program, ctxErr)
	}
	return err == nil, nil
}

// quote makes s one word of an sh command, as it is.
func quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
