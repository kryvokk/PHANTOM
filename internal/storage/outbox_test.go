package storage

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/kryvokk/PHANTOM/internal/protocol"
	"github.com/kryvokk/PHANTOM/internal/secure"
)

func TestOutboxPersistence(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "private", "db")
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	id, err := secure.Generate()
	if err != nil {
		t.Fatal(err)
	}
	fp, err := s.AddTrustedContact(ctx, Contact{Name: "peer", Key: id.Public()})
	if err != nil {
		t.Fatal(err)
	}
	msg, err := protocol.NewMessage("queued")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Enqueue(ctx, fp, msg); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	items, err := s.Due(ctx, 10)
	if err != nil || len(items) != 1 || items[0].Message.ID != msg.ID {
		t.Fatalf("due: %v", err)
	}
	if err := s.RetryLater(ctx, items[0]); err != nil {
		t.Fatal(err)
	}
	items, err = s.Due(ctx, 10)
	if err != nil || len(items) != 0 {
		t.Fatalf("retry not delayed: %v", err)
	}
	if err := s.StreamWritten(ctx, Pending{Contact: fp, Message: msg}); err != nil {
		t.Fatal(err)
	}
	history, err := s.History(ctx, fp, 10)
	if err != nil || len(history) != 1 {
		t.Fatalf("history: %v", err)
	}
}
