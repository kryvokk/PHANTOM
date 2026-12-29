package storage

import (
	"context"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/kryvokk/PHANTOM/internal/protocol"
	"github.com/kryvokk/PHANTOM/internal/secure"
)

func TestPersistence(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "private", "phantom.db")
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	alice, err := secure.Generate()
	if err != nil {
		t.Fatal(err)
	}
	bob, err := secure.Generate()
	if err != nil {
		t.Fatal(err)
	}
	fp, err := s.AddTrustedContact(ctx, Contact{Name: "Alice", Key: alice.Public()})
	if err != nil {
		t.Fatal(err)
	}
	msg, err := protocol.NewMessage("hello")
	if err != nil {
		t.Fatal(err)
	}
	env, err := alice.Seal(bob.Public(), msg)
	if err != nil {
		t.Fatal(err)
	}
	got, err := bob.Open(alice.Public(), env, s)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SaveMessage(ctx, fp, Record{Direction: "in", Message: got}); err != nil {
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
	contact, err := s.Contact(ctx, fp)
	if err != nil || contact.Name != "Alice" {
		t.Fatalf("contact: %v", err)
	}
	if _, err := bob.Open(contact.Key, env, s); err == nil {
		t.Fatal("replay accepted after restart")
	}
	history, err := s.History(ctx, fp, 10)
	if err != nil || len(history) != 1 || history[0].Message != msg {
		t.Fatalf("history: %v", err)
	}
	contacts, err := s.Contacts(ctx)
	if err != nil || len(contacts) != 1 {
		t.Fatalf("contacts: %v", err)
	}
}

func TestConcurrentReplay(t *testing.T) {
	s, err := Open(context.Background(), filepath.Join(t.TempDir(), "private", "db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var count atomic.Int32
	var wg sync.WaitGroup
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if s.CheckAndMark("sender", "id") == nil {
				count.Add(1)
			}
		}()
	}
	wg.Wait()
	if count.Load() != 1 {
		t.Fatalf("accepted %d", count.Load())
	}
}

func TestInvalidHistory(t *testing.T) {
	s, err := Open(context.Background(), filepath.Join(t.TempDir(), "private", "db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.History(context.Background(), "missing", 0); err == nil {
		t.Fatal("expected invalid limit")
	}
}
