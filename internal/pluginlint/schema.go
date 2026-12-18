package pluginlint

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"strconv"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
	"golang.org/x/text/language"
	"golang.org/x/text/message"

	"github.com/andycondon/loremason/internal/record"
)

//go:embed profile.schema.json
var profileSchemaJSON []byte

// profileSchemaURL is the address the profile's schema is compiled at; the .invalid domain says it is served from nowhere.
const profileSchemaURL = "https://mason-lint.invalid/profile.schema.json"

// profileSchema compiles the profile format's JSON Schema, once.
var profileSchema = sync.OnceValues(func() (*jsonschema.Schema, error) {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(profileSchemaJSON))
	if err != nil {
		return nil, err
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource(profileSchemaURL, doc); err != nil {
		return nil, err
	}
	return c.Compile(profileSchemaURL)
})

// printer words the schema library's own messages.
var printer = message.NewPrinter(language.English)

// leaves returns the innermost causes of e, or e itself when it has none.
func leaves(e *jsonschema.ValidationError) []*jsonschema.ValidationError {
	if len(e.Causes) == 0 {
		return []*jsonschema.ValidationError{e}
	}
	var out []*jsonschema.ValidationError
	for _, cause := range e.Causes {
		out = append(out, leaves(cause)...)
	}
	return out
}

// where words the place at in a profile for a refusal: a naming rule by its
// number from 1, as the rule refusals that follow the schema number it, and
// any other place by its path.
func where(at record.Path) string {
	if len(at) >= 2 && at[0] == "rules" {
		if i, err := strconv.Atoi(at[1]); err == nil {
			rule := fmt.Sprintf("rule %d", i+1)
			if len(at) == 2 {
				return rule
			}
			return fmt.Sprintf("rule %d's `%s`", i+1, at[2:])
		}
	}
	return fmt.Sprintf("`%s`", at)
}

// schemaRefusals checks a profile's plain values, data, against the profile
// format's JSON Schema and returns a refusal for each innermost failure, at
// the line m, the same profile's fields, gives its place. It returns an error
// only when the schema itself can't be compiled.
func schemaRefusals(m record.Map, data map[string]any) ([]Refusal, error) {
	sch, err := profileSchema()
	if err != nil {
		return nil, fmt.Errorf("the profile format's schema: %w", err)
	}
	if data == nil {
		data = map[string]any{}
	}
	var invalid *jsonschema.ValidationError
	if !errors.As(sch.Validate(data), &invalid) {
		return nil, nil
	}
	var out []Refusal
	for _, leaf := range leaves(invalid) {
		at := record.Path(leaf.InstanceLocation)
		switch k := leaf.ErrorKind.(type) {
		case *kind.AdditionalProperties:
			for _, name := range k.Properties {
				if len(at) == 1 && at[0] == "groups" {
					out = append(out, refusalAt(RefusedSchema, m.LineOf(at.Field(name)), "%s isn't a name the profile can use: a lowercase letter, then lowercase letters, digits and hyphens", where(at.Field(name))))
					continue
				}
				out = append(out, refusalAt(RefusedSchema, m.LineOf(at.Field(name)), "%s isn't a key of the profile format", where(at.Field(name))))
			}
		default:
			msg := leaf.ErrorKind.LocalizedString(printer)
			if len(at) > 0 {
				msg = fmt.Sprintf("%s: %s", where(at), msg)
			}
			out = append(out, refusalAt(RefusedSchema, m.LineOf(at), "%s", msg))
		}
	}
	return out, nil
}
