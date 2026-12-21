package mcpfilter_test

import (
	"bufio"
	"context"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/packs/foreman/mcpfilter"
)

type pumpRig struct {
	clientW, serverW *io.PipeWriter
	toClient, toServ *bufio.Reader
	done             chan error
}

func startPump(t *testing.T, ctx context.Context) *pumpRig {
	t.Helper()
	f, err := mcpfilter.New([]string{"go_search"})
	require.NoError(t, err)
	clientR, clientW := io.Pipe()
	serverR, serverW := io.Pipe()
	toClientR, toClientW := io.Pipe()
	toServerR, toServerW := io.Pipe()
	done := make(chan error, 1)
	go func() { done <- mcpfilter.Pump(ctx, f, clientR, toClientW, serverR, toServerW) }()
	return &pumpRig{clientW, serverW, bufio.NewReader(toClientR), bufio.NewReader(toServerR), done}
}

func readLine(t *testing.T, r *bufio.Reader) string {
	t.Helper()
	s, err := r.ReadString('\n')
	require.NoError(t, err)
	return s
}

func TestPumpCarriesLinesBothWays(t *testing.T) {
	p := startPump(t, context.Background())

	list := `{"jsonrpc":"2.0","id":7,"method":"tools/list"}` + "\n"
	go func() { _, _ = p.clientW.Write([]byte(list)) }()
	assert.Equal(t, list, readLine(t, p.toServ))

	go func() { _, _ = p.serverW.Write([]byte(threeTools + "\n")) }()
	assert.JSONEq(t,
		`{"jsonrpc":"2.0","id":7,"result":{"tools":[{"name":"go_search"}],"nextCursor":"x"}}`,
		readLine(t, p.toClient))

	go func() {
		_, _ = p.clientW.Write([]byte(`{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"go_vulncheck"}}` + "\n"))
	}()
	assert.JSONEq(t,
		`{"jsonrpc":"2.0","id":8,"error":{"code":-32602,"message":"tool go_vulncheck isn't offered"}}`,
		readLine(t, p.toClient))

	require.NoError(t, p.clientW.Close())
	_, err := p.toServ.ReadByte()
	assert.Equal(t, io.EOF, err)
	require.NoError(t, p.serverW.Close()) // the server stops once its input is closed
	require.NoError(t, <-p.done)
}

func TestPumpReportsTheServerStopping(t *testing.T) {
	p := startPump(t, context.Background())
	require.NoError(t, p.serverW.Close())
	assert.ErrorIs(t, <-p.done, mcpfilter.ErrServerClosed)
}

func TestPumpStopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	p := startPump(t, ctx)
	cancel()
	assert.ErrorIs(t, <-p.done, context.Canceled)
}

func TestPumpDeliversRepliesThatArriveAfterTheClientClosed(t *testing.T) {
	p := startPump(t, context.Background())

	go func() { _, _ = p.clientW.Write([]byte(`{"jsonrpc":"2.0","id":1,"method":"ping"}` + "\n")) }()
	readLine(t, p.toServ)
	require.NoError(t, p.clientW.Close())
	_, err := p.toServ.ReadByte()
	assert.Equal(t, io.EOF, err, "the server's input is closed")

	reply := `{"jsonrpc":"2.0","id":1,"result":{}}` + "\n"
	go func() {
		_, _ = p.serverW.Write([]byte(reply))
		_ = p.serverW.Close()
	}()
	assert.Equal(t, reply, readLine(t, p.toClient))
	assert.NoError(t, <-p.done)
}
