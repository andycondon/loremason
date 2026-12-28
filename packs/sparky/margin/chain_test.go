package margin

import (
	"encoding/json"
	"io/fs"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/internal/check"
	"github.com/andycondon/loremason/internal/registry"
	sparkyschema "github.com/andycondon/loremason/packs/sparky/schema"
	"github.com/andycondon/loremason/packs/sparky/sparkytest"
)

func TestFindReadsAWholeChain(t *testing.T) {
	_, g := loadChain(t, testChain("4.75 V"))
	c, err := Find(g, testChainID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if c.Current.Raw != "4 A" || c.Current.Quantity.Value != 4 || c.Current.Source != testChainID || c.Current.Field != "current" {
		t.Errorf("current = %+v", c.Current)
	}
	if !slices.Equal(c.Accepts, []string{"variant A"}) {
		t.Errorf("accepts = %q", c.Accepts)
	}
	var ids []string
	var roles []Role
	for _, e := range c.Elements {
		ids = append(ids, e.Node.Fields.Text("id"))
		roles = append(roles, e.Role)
	}
	if want := []string{"e1", "e2", "e3", "e4", "e5", "e6", "e7"}; !slices.Equal(ids, want) {
		t.Errorf("elements = %v, want %v", ids, want)
	}
	if want := []Role{Supply, Series, Series, Series, Series, Series, Load}; !slices.Equal(roles, want) {
		t.Errorf("roles = %v, want %v", roles, want)
	}

	supply := c.Elements[0]
	if v := supply.Voltage; v == nil || v.Raw != "4.75 V" || v.Source != "bench measurement" || v.Rating != "" || v.Field != "voltage" || v.Err != nil {
		t.Errorf("supply voltage = %+v", v)
	}
	if supply.Part != nil || supply.Resistance != nil || supply.Drop != nil || supply.CurrentRating != nil {
		t.Errorf("supply has more than a voltage: %+v", supply)
	}

	jack := c.Elements[1]
	if jack.Part == nil || jack.Part.ID != testJackID {
		t.Errorf("jack part = %v", jack.Part)
	}
	if r := jack.Resistance; r == nil || r.Raw != "30 mohm" || r.Rating != "Contact resistance" || r.Condition != "" || r.Source != "" || r.Quantity.Unit != Ohm || r.Quantity.Prefix != "m" {
		t.Errorf("jack resistance = %+v", r)
	}

	if d := c.Elements[2].Drop; d == nil || d.Raw != "0.11 V" || d.Source != "16 AWG at 13 mohm/m" || d.Field != "drop" {
		t.Errorf("cable drop = %+v", d)
	}
	if r := c.Elements[5].Resistance; r == nil || r.Raw != "14.8 mohm" || r.Source != "switch datasheet" {
		t.Errorf("switch resistance = %+v", r)
	}

	load := c.Elements[6]
	if load.Part == nil || load.Part.ID != testBufID {
		t.Errorf("load part = %v", load.Part)
	}
	if v := load.Voltage; v == nil || v.Raw != "4.5 V" || v.Rating != "Supply voltage" || v.Condition != "variant A" {
		t.Errorf("load voltage = %+v", v)
	}
	if got := load.Given(); len(got) != 1 || got[0] != load.Voltage {
		t.Errorf("Given = %v", got)
	}
}

func TestFindCollapsesWhitespaceInAccepts(t *testing.T) {
	_, g := loadChain(t, map[string]string{"chain/" + testChainID + ".md": chainRecord(testChainID, "4 A", []string{`"variant   A"`, `" low  noise "`})})
	c, err := Find(g, testChainID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"variant A", "low noise"}; !slices.Equal(c.Accepts, want) {
		t.Errorf("accepts = %q, want %q", c.Accepts, want)
	}
}

func TestFindReadsAValueThatIsNotAMap(t *testing.T) {
	_, g := loadChain(t, map[string]string{"chain/" + testChainID + ".md": chainRecord(testChainID, "4 A", nil,
		"{id: e1, title: Cable, role: series, drop: 0.11 V}")})
	c, err := Find(g, testChainID, nil)
	if err != nil {
		t.Fatal(err)
	}
	d := c.Elements[0].Drop
	if d == nil || d.Err == nil || !strings.Contains(d.Err.Error(), "isn't written as {value: …}") {
		t.Errorf("drop = %+v", d)
	}
}

func TestFindRefuses(t *testing.T) {
	records := testChain("4.75 V")
	records["task/task_t1t1t1.md"] = "---\nid: task_t1t1t1\ntitle: A task\ncreated: 2026-11-22\n---\n\nBody.\n"
	_, g := loadChain(t, records)

	cases := []struct {
		name string
		want string
	}{
		{"nothing", "no record is called `nothing`"},
		{testChainID + "/e3", "`" + testChainID + "/e3` is an element of " + testChainID + "; run `sparky margin " + testChainID + "`"},
		{"task_t1t1t1", "task_t1t1t1 is a task, not a chain; `sparky margin` takes a chain"},
	}
	for _, c := range cases {
		_, err := Find(g, c.name, nil)
		if err == nil {
			t.Errorf("Find(%q) succeeded", c.name)
			continue
		}
		if err.Error() != c.want {
			t.Errorf("Find(%q) = %q, want %q", c.name, err, c.want)
		}
	}
}

func TestFindRefusesAChainWithErrors(t *testing.T) {
	records := testChain("4.75 V")
	records["chain/"+testChainID+".md"] = strings.Replace(records["chain/"+testChainID+".md"], "role: load", "role: sideways", 1)
	w, g := loadChain(t, records)
	res, err := check.Run(w.Root, sparkytest.Registry(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	broken := res.Broken()
	_, err = Find(g, testChainID, broken)
	if err == nil {
		t.Fatalf("Find succeeded on a chain with a schema error; broken = %v", broken)
	}
	if want := "chain/" + testChainID + ".md has errors; fix them first (see `mason validate`)"; !strings.HasSuffix(err.Error(), want) {
		t.Errorf("err = %q, want it to end as %q", err, want)
	}
}

// TestFieldsAgreeWithTheSchema keeps the names in chain.go the ones chain.json
// has: the roles, the fields of an element that hold a value, and the keys of
// a value.
func TestFieldsAgreeWithTheSchema(t *testing.T) {
	raw, err := fs.ReadFile(sparkyschema.Pack.FS, "chain.json")
	if err != nil {
		t.Fatal(err)
	}
	var chainSchema struct {
		Properties struct {
			Elements struct {
				Items struct {
					Properties map[string]struct {
						Ref  string   `json:"$ref"`
						Enum []string `json:"enum"`
					} `json:"properties"`
				} `json:"items"`
			} `json:"elements"`
		} `json:"properties"`
		Defs struct {
			Value struct {
				Properties map[string]json.RawMessage `json:"properties"`
			} `json:"value"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(raw, &chainSchema); err != nil {
		t.Fatal(err)
	}
	var top struct {
		Properties map[string]json.RawMessage `json:"properties"`
	}
	if err := json.Unmarshal(raw, &top); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{fieldCurrent, fieldAccepts, fieldElements} {
		if _, ok := top.Properties[name]; !ok {
			t.Errorf("chain.json has no top-level property %q", name)
		}
	}
	sub := sparkytest.Registry(t).Types["chain"].Subrecords[fieldElements]
	if sub == nil {
		t.Fatal("the chain type has no `elements` sub-record kind")
	}
	if _, ok := sub.Edges[fieldPart]; !ok {
		t.Errorf("the elements sub-record kind has no `part` edge")
	}
	if _, ok := sub.Edges[fieldOtherRail]; !ok {
		t.Errorf("the elements sub-record kind has no `other_rail` edge")
	}
	assert.Equal(t, &registry.RowCitation{Edge: fieldPart, Item: keyRating, Condition: keyCondition, Accepts: fieldAccepts}, sub.CitesRows)
	props := chainSchema.Properties.Elements.Items.Properties

	var roles []string
	for r := range roleNames {
		roles = append(roles, r.String())
	}
	slices.Sort(roles)
	want := slices.Clone(props[fieldRole].Enum)
	slices.Sort(want)
	if !slices.Equal(roles, want) {
		t.Errorf("roles in chain.go = %v, in chain.json = %v", roles, want)
	}

	var valueFields []string
	for name, p := range props {
		if p.Ref == "#/$defs/value" {
			valueFields = append(valueFields, name)
		}
	}
	slices.Sort(valueFields)
	named := []string{fieldVoltage, fieldTotal, fieldResistance, fieldDrop, fieldCurrentRating}
	slices.Sort(named)
	if !slices.Equal(valueFields, named) {
		t.Errorf("value fields in chain.go = %v, in chain.json = %v", named, valueFields)
	}
	for _, f := range named {
		if fieldUnit(f) == 0 {
			t.Errorf("fieldUnit(%q) has no unit", f)
		}
	}

	var keys []string
	for k := range chainSchema.Defs.Value.Properties {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	namedKeys := []string{keyValue, keyRating, keyCondition, keySource}
	slices.Sort(namedKeys)
	if !reflect.DeepEqual(keys, namedKeys) {
		t.Errorf("value keys in chain.go = %v, in chain.json = %v", namedKeys, keys)
	}
}

// railChain is one rail's chain: a supply and a load that needs a total and
// links to the chain named other.
func railChain(id, supply, other string) string {
	return chainRecord(id, "20 mA", []string{"variant A"},
		"{id: e1, title: Rail, role: supply, voltage: {value: "+supply+", source: bench}}",
		"{id: e2, title: Amplifier, role: load, part: "+testBufID+", other_rail: "+other+", "+
			"total: {value: 9 V, rating: Supply voltage, condition: variant A}}")
}

func TestFindReadsATotalAndItsOtherRail(t *testing.T) {
	const positive, negative = "chain_p1p1p1", "chain_n1n1n1"
	_, g := loadChain(t, map[string]string{
		"part/" + testBufID + ".md": partRecord(testBufID, "Amplifier", [3]string{"Supply voltage", "9 to 36 V", "variant A"}),
		"chain/" + positive + ".md": railChain(positive, "12 V", negative),
		"chain/" + negative + ".md": railChain(negative, "5 V", positive),
	})
	for _, side := range [][2]string{{positive, negative}, {negative, positive}} {
		asked, other := side[0], side[1]
		c, err := Find(g, asked, nil)
		require.NoError(t, err)
		require.Len(t, c.Elements, 2)
		load := c.Elements[1]
		require.NotNil(t, load.Total)
		assert.Equal(t, Cited{Field: "total", Raw: "9 V", Quantity: load.Total.Quantity, Rating: "Supply voltage", Condition: "variant A"}, *load.Total)
		assert.Equal(t, 9.0, load.Total.Quantity.Value)
		assert.Equal(t, Volt, load.Total.Quantity.Unit)
		assert.Nil(t, load.Voltage)
		require.NotNil(t, load.OtherRail)
		assert.Equal(t, other, load.OtherRail.ID)

		require.Len(t, c.Linked, 1)
		linked := c.Linked[other]
		require.NoError(t, linked.Err)
		assert.Equal(t, other, linked.Chain.Node.ID)
		assert.Nil(t, linked.Chain.Linked)
		require.Len(t, linked.Chain.Elements, 2)
		back := linked.Chain.Elements[1]
		require.NotNil(t, back.OtherRail)
		assert.Equal(t, asked, back.OtherRail.ID)
		require.NotNil(t, back.Total)
		assert.Equal(t, "9 V", back.Total.Raw)
	}
}

func TestFindKeepsAnOtherRailItCannotRead(t *testing.T) {
	const positive, negative = "chain_p1p1p1", "chain_n1n1n1"
	w, g := loadChain(t, map[string]string{
		"part/" + testBufID + ".md": partRecord(testBufID, "Amplifier"),
		"chain/" + positive + ".md": railChain(positive, "12 V", negative),
		"chain/" + negative + ".md": chainRecord(negative, "20 mA", nil, "{id: e1, title: Rail, role: regulator}"),
	})
	res, err := check.Run(w.Root, sparkytest.Registry(t), nil)
	require.NoError(t, err)

	c, err := Find(g, positive, res.Broken())
	require.NoError(t, err)
	assert.Len(t, c.Elements, 2)
	require.Contains(t, c.Linked, negative)
	assert.ErrorContains(t, c.Linked[negative].Err, "graph/chain/"+negative+".md has errors")
}
