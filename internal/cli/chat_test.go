package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/kryvokk/PHANTOM/internal/protocol"
	"github.com/kryvokk/PHANTOM/internal/secure"
	"github.com/kryvokk/PHANTOM/internal/storage"
)

type testTransport struct{ conn net.Conn }

func (t *testTransport) Dial(context.Context, string) (net.Conn, error) { return t.conn, nil }
func (t *testTransport) Accept(ctx context.Context) (net.Conn, string, error) {
	<-ctx.Done()
	return nil, "", ctx.Err()
}
func (t *testTransport) Destination() string { return "test.i2p" }

func TestChatSendReceive(t *testing.T) {
	ctx := context.Background()
	alice, err := secure.Generate()
	if err != nil {
		t.Fatal(err)
	}
	bob, err := secure.Generate()
	if err != nil {
		t.Fatal(err)
	}
	a, err := storage.Open(ctx, filepath.Join(t.TempDir(), "a", "db"))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := storage.Open(ctx, filepath.Join(t.TempDir(), "b", "db"))
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	afp, _ := alice.Public().Fingerprint()
	bfp, _ := bob.Public().Fingerprint()
	if _, err := a.AddTrustedContact(ctx, storage.Contact{Name: "Bob", Key: bob.Public(), Destination: "bob.i2p"}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.AddTrustedContact(ctx, storage.Contact{Name: "Alice", Key: alice.Public(), Destination: "alice.i2p"}); err != nil {
		t.Fatal(err)
	}
	left, right := net.Pipe()
	defer right.Close()
	ach := New(&testTransport{conn: left}, alice, a, io.Discard)
	bch := New(&testTransport{}, bob, b, io.Discard)
	done := make(chan struct{})
	go func() { bch.receive(ctx, right); close(done) }()
	if _, err := ach.command(ctx, "send "+bfp+" hello"); err != nil {
		t.Fatal(err)
	}
	ach.flush(ctx)
	<-done
	in, err := b.History(ctx, afp, 10)
	if err != nil || len(in) != 1 || in[0].Message.Text != "hello" {
		t.Fatalf("inbound: %v", err)
	}
	out, err := a.History(ctx, bfp, 10)
	if err != nil || len(out) != 1 {
		t.Fatalf("outbound: %v", err)
	}
}

func TestContactRequiresMatchingFingerprint(t *testing.T) {
	id, err := secure.Generate()
	if err != nil {
		t.Fatal(err)
	}
	store, err := storage.Open(context.Background(), filepath.Join(t.TempDir(), "private", "db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	chat := New(&testTransport{}, id, store, &bytes.Buffer{})
	data, _ := json.Marshal(Card{Key: id.Public(), Destination: "example.i2p"})
	path := filepath.Join(t.TempDir(), "card.json")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := chat.command(context.Background(), "add Alice "+path+" wrong"); err == nil {
		t.Fatal(errors.New("accepted wrong fingerprint"))
	}
}

func TestLostReceiptRetry(t *testing.T) {
	ctx := context.Background()
	alice, err := secure.Generate()
	if err != nil {
		t.Fatal(err)
	}
	bob, err := secure.Generate()
	if err != nil {
		t.Fatal(err)
	}
	store, err := storage.Open(ctx, filepath.Join(t.TempDir(), "private", "db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	fp, err := store.AddTrustedContact(ctx, storage.Contact{Name: "Alice", Key: alice.Public()})
	if err != nil {
		t.Fatal(err)
	}
	chat := New(&testTransport{}, bob, store, io.Discard)
	msg, err := protocol.NewMessage("retry")
	if err != nil {
		t.Fatal(err)
	}
	env, err := alice.Seal(bob.Public(), msg)
	if err != nil {
		t.Fatal(err)
	}
	for attempt := 0; attempt < 2; attempt++ {
		left, right := net.Pipe()
		done := make(chan struct{})
		go func() { defer close(done); defer right.Close(); chat.receive(ctx, right) }()
		if err := secure.Write(left, env); err != nil {
			t.Fatal(err)
		}
		if attempt == 1 {
			ack, err := secure.Read(left)
			if err != nil {
				t.Fatal(err)
			}
			receipt, err := alice.VerifyAndDecrypt(bob.Public(), ack)
			if err != nil || receipt.Kind != "receipt" || receipt.Text != msg.ID {
				t.Fatalf("invalid receipt: %v", err)
			}
		}
		left.Close()
		<-done
	}
	history, err := store.History(ctx, fp, 10)
	if err != nil || len(history) != 1 {
		t.Fatalf("history length %d: %v", len(history), err)
	}
}
