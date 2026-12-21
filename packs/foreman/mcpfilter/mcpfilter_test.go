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
