// Package scan asks ClamAV whether a file is dangerous.
package scan

import (
	"bufio"
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"strings"
	"time"
)

const chunk = 64 << 10 // we send files in 64 KB pieces

// Clamd talks to a running ClamAV daemon. Each check opens its own connection,
// so it is safe for many requests at once.
type Clamd struct{ addr string }

func New(addr string) *Clamd { return &Clamd{addr: addr} }

// Ping reports whether ClamAV is up.
func (c *Clamd) Ping(ctx context.Context) error {
	reply, err := c.ask(ctx, "zPING\x00", nil)
	if err != nil {
		return err
	}
	if reply != "PONG" {
		return fmt.Errorf("clamd: unexpected answer %q", reply)
	}
	return nil
}

// Scan returns the virus name, or "" for a clean file. An error means we do NOT
// know, which must never be treated as clean.
func (c *Clamd) Scan(ctx context.Context, data []byte) (string, error) {
	reply, err := c.ask(ctx, "zINSTREAM\x00", func(w *bufio.Writer) error {
		var size [4]byte
		for start := 0; start < len(data); start += chunk {
			piece := data[start:min(start+chunk, len(data))]
			binary.BigEndian.PutUint32(size[:], uint32(len(piece)))
			if _, err := w.Write(size[:]); err != nil {
				return err
			}
			if _, err := w.Write(piece); err != nil {
				return err
			}
		}
		_, err := w.Write([]byte{0, 0, 0, 0}) // a piece of length 0 = the end
		return err
	})
	if err != nil {
		return "", err
	}
	if reply == "stream: OK" {
		return "", nil
	}
	if name, found := strings.CutSuffix(reply, " FOUND"); found {
		return strings.TrimPrefix(name, "stream: "), nil
	}
	return "", fmt.Errorf("clamd: unexpected answer %q", reply)
}

func (c *Clamd) ask(ctx context.Context, command string, body func(*bufio.Writer) error) (string, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", c.addr)
	if err != nil {
		return "", fmt.Errorf("clamd: connect: %w", err)
	}
	defer conn.Close()
	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Now().Add(15 * time.Second)
	}
	if err := conn.SetDeadline(deadline); err != nil {
		return "", fmt.Errorf("clamd: %w", err)
	}

	w := bufio.NewWriter(conn)
	if _, err := w.WriteString(command); err != nil {
		return "", fmt.Errorf("clamd: send: %w", err)
	}
	if body != nil {
		if err := body(w); err != nil {
			return "", fmt.Errorf("clamd: send: %w", err)
		}
	}
	if err := w.Flush(); err != nil {
		return "", fmt.Errorf("clamd: send: %w", err)
	}
	reply, err := bufio.NewReader(conn).ReadString(0)
	if err != nil {
		return "", fmt.Errorf("clamd: read: %w", err)
	}
	return strings.TrimSpace(strings.TrimSuffix(reply, "\x00")), nil
}
