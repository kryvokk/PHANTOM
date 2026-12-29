package i2p

import (
	"context"
	"errors"
	"net"
	"sync"
	"testing"
	"time"
)

type fakeSession struct {
	done        chan struct{}
	once        sync.Once
	destination string
}

func (s *fakeSession) Destination() string   { return s.destination }
func (s *fakeSession) Done() <-chan struct{} { return s.done }
func (s *fakeSession) Close() error          { s.once.Do(func() { close(s.done) }); return nil }
func (s *fakeSession) Dial(context.Context, string) (net.Conn, error) {
	return nil, errors.New("test dial")
}
func (s *fakeSession) Accept(ctx context.Context) (net.Conn, string, error) {
	select {
	case <-ctx.Done():
		return nil, "", ctx.Err()
	case <-s.done:
		return nil, "", errors.New("session closed")
	}
}

func TestManagerRecovers(t *testing.T) {
	first := &fakeSession{done: make(chan struct{}), destination: "same"}
	next := &fakeSession{done: make(chan struct{}), destination: "same"}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	m := NewManager(ctx, first, func(context.Context) (ManagedSession, error) { return next, nil })
	defer m.Close()
	first.Close()
	got, err := m.session(ctx)
	if err != nil || got != next {
		t.Fatalf("recovery failed: %v", err)
	}
	m.Close()
	select {
	case <-next.Done():
	default:
		t.Fatal("replacement session not closed")
	}
}

func TestManagerRejectsChangedIdentity(t *testing.T) {
	first := &fakeSession{done: make(chan struct{}), destination: "same"}
	wrong := &fakeSession{done: make(chan struct{}), destination: "different"}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	m := NewManager(ctx, first, func(context.Context) (ManagedSession, error) { return wrong, nil })
	defer m.Close()
	first.Close()
	select {
	case <-wrong.Done():
	case <-ctx.Done():
		t.Fatal("replacement was not rejected")
	}
	short, stop := context.WithTimeout(ctx, 10*time.Millisecond)
	defer stop()
	if _, err := m.session(short); err == nil {
		t.Fatal("accepted changed identity")
	}
}
