package foreman

import (
	"encoding/json"
	"flag"
	"fmt"
	"sort"
	"strings"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/packs/foreman/toolset"
)

// toolsetJSON is what `toolset` prints.
type toolsetJSON struct {
	Product string     `json:"product"`
	Toolset *string    `json:"toolset"`
	Tools   []toolJSON `json:"tools"`
}

// toolJSON is one tool of the toolset that covers the files.
type toolJSON struct {
	Name    string `json:"name"`
	Role    string `json:"role"`
	Command string `json:"command"`
	From    string `json:"from"`
}

// toolsetCmd is `toolset <product> <file>...`: it prints, as JSON, the
// toolset that covers the files and each of its tools' commands.
func toolsetCmd(m Mason) *cli.Command {
	return &cli.Command{
		Name:     "toolset",
		Summary:  "print the toolset that covers a product's files, and each of its tools' commands, as JSON",
		Args:     []string{"product", "file"},
		Variadic: true,
		Setup: func(*flag.FlagSet) cli.Action {
			return func(env *cli.Env, args []string) error {
				w, err := m.Open(env)
				if err != nil {
					return err
				}
				product := args[0]
				if _, ok := w.Config.Products[product]; !ok {
					ids := make([]string, 0, len(w.Config.Products))
					for id := range w.Config.Products {
						ids = append(ids, id)
					}
					sort.Strings(ids)
					if len(ids) == 0 {
						return fmt.Errorf("%s isn't a product this workspace configures; it configures none", product)
					}
					return fmt.Errorf("%s isn't a product this workspace configures; the configured ones are %s", product, strings.Join(ids, ", "))
				}
				cat, err := m.Toolsets()
				if err != nil {
					return fmt.Errorf("the shipped toolsets are broken: %w", err)
				}
				p, err := toolset.ForProduct(product, w.Config.Toolsets[product], cat)
				if err != nil {
					return err
				}
				use, ok, err := p.Pick(args[1:])
				if err != nil {
					return err
				}
				out := toolsetJSON{Product: product, Tools: []toolJSON{}}
				if ok {
					name := use.Toolset.Name
					out.Toolset = &name
					for _, tl := range use.Tools() {
						out.Tools = append(out.Tools, toolJSON{Name: tl.Name, Role: string(tl.Role), Command: string(tl.Command), From: string(tl.From)})
					}
				}
				enc := json.NewEncoder(env.Stdout)
				enc.SetEscapeHTML(false)
				return enc.Encode(out)
			}
		},
	}
}
