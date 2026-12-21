package mcpfilter_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/packs/foreman/mcpfilter"
)

const threeTools = `{"jsonrpc":"2.0","id":7,"result":{"tools":[{"name":"go_search"},{"name":"go_rename_symbol"},{"name":"go_vulncheck"}],"nextCursor":"x"}}`

func TestFilterOffersOnlyTheAllowedTools(t *testing.T) {
	f, err := mcpfilter.New([]string{"go_search"})
	require.NoError(t, err)

	list := []byte(`{"jsonrpc":"2.0","id":7,"method":"tools/list"}`)
	toServer, toClient := f.FromClient(list)
	assert.Equal(t, list, toServer)
	assert.Nil(t, toClient)

	assert.JSONEq(t,
		`{"jsonrpc":"2.0","id":7,"result":{"tools":[{"name":"go_search"}],"nextCursor":"x"}}`,
		string(f.FromServer([]byte(threeTools))))

	assert.Equal(t, threeTools, string(f.FromServer([]byte(threeTools))), "id is no longer pending")

	toServer, toClient = f.FromClient([]byte(`{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"go_rename_symbol"}}`))
	assert.Nil(t, toServer)
	assert.JSONEq(t, `{"jsonrpc":"2.0","id":8,"error":{"code":-32602,"message":"tool go_rename_symbol isn't offered"}}`, string(toClient))

	call := []byte(`{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"go_search"}}`)
	toServer, toClient = f.FromClient(call)
	assert.Equal(t, call, toServer)
	assert.Nil(t, toClient)

	for _, bad := range []string{`[{"jsonrpc":"2.0","id":1,"method":"tools/list"}]`, `not json`} {
		toServer, toClient = f.FromClient([]byte(bad))
		assert.Nil(t, toServer)
		assert.Contains(t, string(toClient), `"id":null`)
		assert.Contains(t, string(toClient), `-32600`)
	}

	init := []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize"}`)
	toServer, toClient = f.FromClient(init)
	assert.Equal(t, init, toServer)
	assert.Nil(t, toClient)
}

func TestNewRejectsAnUnusableAllowList(t *testing.T) {
	_, err := mcpfilter.New(nil)
	assert.Error(t, err)
	_, err = mcpfilter.New([]string{" "})
	assert.Error(t, err)
}

func TestFilterRefusesMessagesThatReadersMightSeeDifferently(t *testing.T) {
	f, err := mcpfilter.New([]string{"go_search"})
	require.NoError(t, err)
	for name, line := range map[string]string{
		"Name beside name":     `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"go_rename_symbol","Name":"go_search"}}`,
		"NAME beside name":     `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"go_search","NAME":"go_rename_symbol"}}`,
		"duplicate name":       `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"go_search","name":"go_rename_symbol"}}`,
		"Method beside method": `{"jsonrpc":"2.0","id":5,"method":"tools/call","Method":"ping","params":{"name":"go_rename_symbol"}}`,
		"Method alone":         `{"jsonrpc":"2.0","id":5,"Method":"ping","params":{"name":"go_rename_symbol"}}`,
		"duplicate method":     `{"jsonrpc":"2.0","id":5,"method":"ping","method":"tools/call","params":{"name":"go_rename_symbol"}}`,
		"null":                 `null`,
		"true":                 `true`,
		"string":               `"x"`,
		"trailing value":       `{"jsonrpc":"2.0","id":1,"method":"ping"} {}`,
	} {
		toServer, toClient := f.FromClient([]byte(line))
		assert.Nil(t, toServer, name)
		assert.Contains(t, string(toClient), "-326", name)
	}
}

func TestFilterMatchesTheListReplyToItsRequestWhateverTheIdSpelling(t *testing.T) {
	for _, c := range []struct{ asked, answered string }{
		{`"\u0032"`, `"2"`},
		{`2.0`, `2`},
		{`2e0`, `2`},
		{`2`, `2.0`},
	} {
		f, err := mcpfilter.New([]string{"go_search"})
		require.NoError(t, err)
		toServer, _ := f.FromClient([]byte(`{"jsonrpc":"2.0","id":` + c.asked + `,"method":"tools/list"}`))
		require.NotNil(t, toServer)
		out := f.FromServer([]byte(`{"jsonrpc":"2.0","id":` + c.answered + `,"result":{"tools":[{"name":"go_search"},{"name":"go_vulncheck"}]}}`))
		assert.NotContains(t, string(out), "go_vulncheck", c.asked)
	}
}
