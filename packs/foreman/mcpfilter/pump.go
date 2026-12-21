package mcpfilter

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"
)

// shutdownGrace is how long Pump keeps carrying the server's replies after
// the client's input ends, waiting for the server to stop on its own.
const shutdownGrace = 5 * time.Second

// ErrServerClosed is reported by Pump when the server's output ends.
var ErrServerClosed = errors.New("the lookup server stopped")

// Pump carries newline-delimited JSON-RPC between a client and a server
// through f. When the client's input ends it closes toServer (if it is an
// io.Closer) and keeps carrying the server's replies until the server's
// output ends or a short grace period passes, then returns nil. It returns
// ErrServerClosed when the server's output ends first, a wrapped error for
// any other read or write failure, and ctx.Err() when ctx is done. It
// returns on the first of these without waiting for the other direction.
func Pump(ctx context.Context, f *Filter, client io.Reader, toClient io.Writer, server io.Reader, toServer io.Writer) error {
	var clientMu sync.Mutex
	writeClient := func(b []byte) error {
		clientMu.Lock()
		defer clientMu.Unlock()
		return writeLine(toClient, b)
	}
	clientDone := make(chan error, 1)
	serverDone := make(chan error, 1)

	go func() {
		clientDone <- pumpClient(f, client, toServer, writeClient)
	}()
	go func() {
		serverDone <- pumpServer(f, server, writeClient)
	}()

	select {
	case err := <-serverDone:
		return err
	case err := <-clientDone:
		if err != nil {
			return err
		}
	case <-ctx.Done():
		return ctx.Err()
	}
	// The client is done: wait for the server to answer and stop.
	timer := time.NewTimer(shutdownGrace)
	defer timer.Stop()
	select {
	case err := <-serverDone:
		if errors.Is(err, ErrServerClosed) {
			return nil
		}
		return err
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func pumpClient(f *Filter, client io.Reader, toServer io.Writer, writeClient func([]byte) error) error {
	handle := func(line []byte) error {
		line = cleanLine(line)
		if len(line) == 0 {
			return nil
		}
		forward, reply := f.FromClient(line)
		if forward != nil {
			if err := writeLine(toServer, forward); err != nil {
				return fmt.Errorf("write to the server: %w", err)
			}
		}
		if reply != nil {
			if err := writeClient(reply); err != nil {
				return fmt.Errorf("write to the client: %w", err)
			}
		}
		return nil
	}
	r := bufio.NewReader(client)
	for {
		line, err := r.ReadBytes('\n')
		if herr := handle(line); herr != nil {
			return herr
		}
		if err == io.EOF {
			if c, ok := toServer.(io.Closer); ok {
				_ = c.Close()
			}
			return nil
		}
		if err != nil {
			return fmt.Errorf("read from the client: %w", err)
		}
	}
}

func pumpServer(f *Filter, server io.Reader, writeClient func([]byte) error) error {
	r := bufio.NewReader(server)
	for {
		line, err := r.ReadBytes('\n')
		if line = cleanLine(line); len(line) > 0 {
			if werr := writeClient(f.FromServer(line)); werr != nil {
				return fmt.Errorf("write to the client: %w", werr)
			}
		}
		if err == io.EOF {
			return ErrServerClosed
		}
		if err != nil {
			return fmt.Errorf("read from the server: %w", err)
		}
	}
}

// cleanLine strips the trailing newline and one carriage return.
func cleanLine(b []byte) []byte {
	b = bytes.TrimSuffix(b, []byte("\n"))
	return bytes.TrimSuffix(b, []byte("\r"))
}

func writeLine(w io.Writer, b []byte) error {
	out := make([]byte, 0, len(b)+1)
	out = append(out, b...)
	out = append(out, '\n')
	_, err := w.Write(out)
	return err
}
