package pluginlint

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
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

// leaves returns the innermost causes of e, or e itself when it has none. A
// property-name failure is a leaf too: its causes are located at the root of
// the name, not at the property.
func leaves(e *jsonschema.ValidationError) []*jsonschema.ValidationError {
	if _, ok := e.ErrorKind.(*kind.PropertyNames); ok || len(e.Causes) == 0 {
		return []*jsonschema.ValidationError{e}
	}
	var out []*jsonschema.ValidationError
	for _, cause := range e.Causes {
		out = append(out, leaves(cause)...)
	}
	return out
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
				out = append(out, refusalAt(RefusedSchema, m.LineOf(at.Field(name)), "`%s` isn't a key of the profile format", at.Field(name)))
			}
		case *kind.PropertyNames:
			out = append(out, refusalAt(RefusedSchema, m.LineOf(at.Field(k.Property)), "`%s` isn't a name the profile can use: a lowercase letter, then lowercase letters, digits and hyphens", at.Field(k.Property)))
		default:
			msg := leaf.ErrorKind.LocalizedString(printer)
			if len(at) > 0 {
				msg = fmt.Sprintf("`%s`: %s", at, msg)
			}
			out = append(out, refusalAt(RefusedSchema, m.LineOf(at), "%s", msg))
		}
	}
	return out, nil
}
