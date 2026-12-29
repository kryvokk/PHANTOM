//go:build integration

package i2p

import (
	"context"
	"io"
	"net"
	"os"
	"testing"
	"time"
)

func TestRealI2PStream(t *testing.T) {
	address := os.Getenv("PHANTOM_TEST_SAM")
	if address == "" {
		t.Skip("set PHANTOM_TEST_SAM to a local SAM address")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	first, err := Open(ctx, address, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := Open(ctx, address, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()

	type result struct {
		conn net.Conn
		err  error
	}
	accepted := make(chan result, 1)
	go func() {
		conn, _, err := second.Accept(ctx)
		accepted <- result{conn, err}
	}()
	conn, err := first.Dial(ctx, second.Destination())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var incoming result
	select {
	case incoming = <-accepted:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if incoming.err != nil {
		t.Fatal(incoming.err)
	}
	defer incoming.conn.Close()
	deadline, _ := ctx.Deadline()
	conn.SetDeadline(deadline)
	incoming.conn.SetDeadline(deadline)
	go func() { _, _ = io.WriteString(conn, "phantom integration") }()
	buf := make([]byte, len("phantom integration"))
	if _, err := io.ReadFull(incoming.conn, buf); err != nil || string(buf) != "phantom integration" {
		t.Fatalf("read %q: %v", buf, err)
	}
}
