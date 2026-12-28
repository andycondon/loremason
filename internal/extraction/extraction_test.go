package extraction_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/extraction"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

func TestTitleUsesTheReadersWords(t *testing.T) {
	f, err := extraction.Parse([]byte(`
part:
  manufacturer: Example Corp
  part_number: EX1234
  title_words: "5 A, 30 mΩ power jack"
`))
	require.NoError(t, err)

	assert.Equal(t, "Example Corp EX1234: 5 A, 30 mΩ power jack", f.Title())
}

func TestParseKeepsEachValueAsItsText(t *testing.T) {
	f, err := extraction.Parse([]byte(`
ratings:
  - {item: Supply, min: 4.50, typ: null, max: 1e3, page: 4}
`))
	require.NoError(t, err)
	require.Len(t, f.Ratings, 1)

	r := f.Ratings[0]
	assert.Equal(t, "4.50", r.Min)
	assert.Empty(t, r.Typ)
	assert.Equal(t, "1e3", r.Max)
	assert.Equal(t, 4, r.Page)
}

func TestParseRefuses(t *testing.T) {
	for name, c := range map[string]struct{ data, want string }{
		"an unknown field":            {"part:\n  maker: Example Corp\n", "line 2: the format has no field `part.maker`"},
		"an unknown field in a list":  {"ratings:\n  - item: Supply\n    maximum: 5\n", "line 3: rating 1 (Supply): the format has no field `maximum`"},
		"an empty file":               {"", "the file is empty"},
		"a file of comments":          {"# nothing yet\n", "the file is empty"},
		"a document with nothing":     {"---\n", "the file is empty"},
		"a second document":           {"method: a\n---\nmethod: b\n", "a second YAML document"},
		"a page that is not a number": {"ratings:\n  - page: four\n", "line 2: rating 1: `page` is `four`, not a whole number"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := extraction.Parse([]byte(c.data))

			assert.ErrorContains(t, err, c.want)
		})
	}
}

// Parse refuses a field of the example that the types lack, and the walk finds a
// field of the types that the example lacks.
func TestTheExampleAndTheTypesHaveTheSameFields(t *testing.T) {
	_, err := extraction.Parse([]byte(extraction.Format()))
	require.NoError(t, err)
	var example any
	require.NoError(t, yaml.Unmarshal([]byte(extraction.Format()), &example))

	declared, shown := map[string]bool{}, map[string]bool{}
	walk(reflect.TypeFor[extraction.File](), example, declared, shown)

	require.NotEmpty(t, declared)
	for field := range declared {
		assert.Contains(t, shown, field, "format.yaml has no example of this field")
	}
}

// walk notes each field of typ, at every depth, in declared, and in shown if a
// value of the example has it. A field is named by the type that declares it.
func walk(typ reflect.Type, value any, declared, shown map[string]bool) {
	switch typ.Kind() {
	case reflect.Slice:
		items, _ := value.([]any)
		if len(items) == 0 {
			items = []any{nil}
		}
		for _, item := range items {
			walk(typ.Elem(), item, declared, shown)
		}
	case reflect.Struct:
		m, _ := value.(map[string]any)
		for i := range typ.NumField() {
			field := typ.Field(i)
			key, option, _ := strings.Cut(field.Tag.Get("yaml"), ",")
			if option == "inline" {
				walk(field.Type, value, declared, shown)
				continue
			}
			name := typ.Name() + "." + key
			declared[name] = true
			v, ok := m[key]
			if ok {
				shown[name] = true
			}
			walk(field.Type, v, declared, shown)
		}
	}
}

func TestParseNamesTheFault(t *testing.T) {
	for name, c := range map[string]struct {
		data string
		want []string
	}{
		"a rating with a field the format doesn't have": {
			"ratings:\n  - item: Supply\n    maxx: 5\n",
			[]string{"line 3: rating 1 (Supply): the format has no field `maxx`; did you mean `max`?"},
		},
		"text that isn't YAML":  {"part: [", []string{"line 1: not valid YAML"}},
		"not YAML further down": {"summary: a\nsummary two: b: c\n", []string{"line 2: not valid YAML"}},
		"a field of an item": {
			"ratings:\n  - {item: Supply, judged: [{in: max, why: x}]}\n",
			[]string{"line 2: rating 1 (Supply): the format has no field `judged.why`"},
		},
		"wrong kinds of value": {
			"summary: [a]\npinout:\n  - {pin: \"1\", name: EN, page: a long way in}\npackage:\n  - 5\n",
			[]string{
				"line 1: `summary` is a list, not text",
				"line 3: pin 1 (EN): `page` is `a long ...`, not a whole number",
				"line 5: package entry 1: the entry is `5`, not a set of fields",
			},
		},
		"an unescaped quote below the start of its block": {
			"part:\n  manufacturer: Example Corp\n  part_number: EX1234\n  title_words: \"5 V \"LDO\" regulator\"\n" +
				"summary: s\n",
			[]string{"line 4: not valid YAML: did not find expected key"},
		},
		"an unescaped quote below comment lines": {
			"# a\n# b\npart:\n  manufacturer: Example Corp\n  title_words: \"5 V \"LDO\" regulator\"\nsummary: s\n",
			[]string{"line 5: not valid YAML: did not find expected key"},
		},
		"an unescaped quote in a list's entry": {
			"ratings:\n  - item: Supply\n    page: 4\n  - item: Output\n    unit: V\n    note: \"a \"b\" c\"\n    page: 4\n",
			[]string{"line 6: not valid YAML: did not find expected key"},
		},
		"a pin with no closing brace": {
			"pinout:\n  - {pin: \"1\", name: EN}\n  - {pin: \"2\", name: GND\n  - {pin: \"3\", name: IN}\n",
			[]string{"line 3: not valid YAML: did not find expected ',' or '}'"},
		},
		"an unknown anchor":            {"summary: a\nmethod: *b\n", []string{"line 2: not valid YAML"}},
		"a fault in a second document": {"summary: a\n---\nmethod: [\n", []string{"line 3: not valid YAML"}},
		"a page in quotes": {
			"ratings:\n  - page: \"4\"\n",
			[]string{"line 2: rating 1: `page` is `4` in quotes, which makes it text: write it without them"},
		},
		"a page in quotes beside the same text": {
			"pinout:\n  - {pin: \"1\", name: EN, page: '1'}\n",
			[]string{"line 2: pin 1 (EN): `page` is `1` in quotes"},
		},
		"not a set of fields at all": {"- a\n", []string{"line 1: the file is a list, not a set of fields"}},
		"a field given twice": {
			"errata:\n  - id: E1\n    id: E2\n",
			[]string{"line 3: erratum 1 (E1): `id` is given twice, first on line 2"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := extraction.Parse([]byte(c.data))
			require.Error(t, err)
			for _, want := range c.want {
				assert.ErrorContains(t, err, want)
			}
			assert.NotContains(t, err.Error(), "extraction.")
		})
	}
}
