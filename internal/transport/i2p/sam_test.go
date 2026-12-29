package i2p

import (
	"bufio"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

func fakeSAM(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() { cancel(); ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				stop := context.AfterFunc(ctx, func() { c.Close() })
				defer stop()
				r := bufio.NewReader(c)
				line, err := r.ReadString('\n')
				if err != nil || !strings.HasPrefix(line, "HELLO VERSION ") {
					return
				}
				fmt.Fprint(c, "HELLO REPLY RESULT=OK VERSION=3.1\n")
				line, err = r.ReadString('\n')
				if err != nil {
					return
				}
				switch {
				case line == "DEST GENERATE SIGNATURE_TYPE=7\n":
					key := base64.StdEncoding.EncodeToString(make([]byte, 663))
					fmt.Fprintf(c, "DEST REPLY PUB=public PRIV=%s\n", key)
				case strings.HasPrefix(line, "SESSION CREATE STYLE=STREAM "):
					// Never log the destination/private key returned by SAM.
					fmt.Fprint(c, "SESSION STATUS RESULT=OK DESTINATION=test\n")
					line, err = r.ReadString('\n')
					if err != nil || line != "NAMING LOOKUP NAME=ME\n" {
						return
					}
					fmt.Fprint(c, "NAMING REPLY RESULT=OK NAME=ME VALUE=publicDestination\n")
					io.Copy(io.Discard, r)
				case strings.HasPrefix(line, "STREAM CONNECT "):
					fmt.Fprint(c, "STREAM STATUS RESULT=OK\nhello")
					io.Copy(c, r)
				case strings.HasPrefix(line, "STREAM ACCEPT "):
					fmt.Fprint(c, "STREAM STATUS RESULT=OK\npeerDestination\nmessage")
					io.Copy(io.Discard, r)
				}
			}()
		}
	}()
	return ln.Addr().String()
}

func TestPersistentKey(t *testing.T) {
	address := fakeSAM(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	key, err := GenerateKey(ctx, address, time.Second)
	if err != nil || !ValidPrivateKey(key) {
		t.Fatalf("generate key: %v", err)
	}
	session, err := OpenWithKey(ctx, address, time.Second, key)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if session.Destination() == "" {
		t.Fatal("missing destination")
	}
}

func TestSessionStreams(t *testing.T) {
	s, err := Open(context.Background(), fakeSAM(t), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.Destination() != "publicDestination" {
		t.Fatal("unexpected public destination")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	c, err := s.Dial(ctx, "example.b32.i2p")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	b := make([]byte, 5)
	if _, err := io.ReadFull(c, b); err != nil || string(b) != "hello" {
		t.Fatalf("read %q: %v", b, err)
	}
	accepted, peer, err := s.Accept(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer accepted.Close()
	b = make([]byte, 7)
	if _, err := io.ReadFull(accepted, b); err != nil || string(b) != "message" || peer != "peerDestination" {
		t.Fatalf("read %q from %q: %v", b, peer, err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-s.Done():
	case <-time.After(time.Second):
		t.Fatal("session did not close")
	}
	if _, err := s.Dial(ctx, "example.b32.i2p"); err == nil {
		t.Fatal("expected closed session error")
	}
}

func TestInvalidDestination(t *testing.T) {
	s, err := Open(context.Background(), fakeSAM(t), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.Dial(context.Background(), "peer\nSESSION CREATE"); err == nil {
		t.Fatal("expected invalid destination error")
	}
}
