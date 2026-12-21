package mcpfilter

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
)

// ErrServerClosed is reported by Pump when the server's output ends.
var ErrServerClosed = errors.New("the lookup server stopped")

// Pump carries newline-delimited JSON-RPC between a client and a server
// through f. It returns nil when the client's input ends (after closing
// toServer, if it is an io.Closer), ErrServerClosed when the server's output
// ends, a wrapped error for any other read or write failure, and ctx.Err()
// when ctx is done. It returns on the first of these without waiting for the
// other direction.
func Pump(ctx context.Context, f *Filter, client io.Reader, toClient io.Writer, server io.Reader, toServer io.Writer) error {
	var clientMu sync.Mutex
	writeClient := func(b []byte) error {
		clientMu.Lock()
		defer clientMu.Unlock()
		return writeLine(toClient, b)
	}
	done := make(chan error, 2)

	go func() {
		done <- pumpClient(f, client, toServer, writeClient)
	}()
	go func() {
		done <- pumpServer(f, server, writeClient)
	}()

	select {
	case err := <-done:
		return err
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
