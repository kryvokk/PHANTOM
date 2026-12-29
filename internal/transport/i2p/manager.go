package i2p

import (
	"context"
	"net"
	"sync"
	"time"
)

// ManagedSession is the session contract used by the recovery manager.
type ManagedSession interface {
	Dial(context.Context, string) (net.Conn, error)
	Accept(context.Context) (net.Conn, string, error)
	Destination() string
	Done() <-chan struct{}
	Close() error
}

// Manager owns a session and replaces it after the SAM control socket closes.
// Streams already in use are not retried.
type Manager struct {
	ctx         context.Context
	cancel      context.CancelFunc
	factory     func(context.Context) (ManagedSession, error)
	mu          sync.Mutex
	current     ManagedSession
	destination string
	changed     chan struct{}
	done        chan struct{}
}

func NewManager(ctx context.Context, initial ManagedSession, factory func(context.Context) (ManagedSession, error)) *Manager {
	ctx, cancel := context.WithCancel(ctx)
	m := &Manager{ctx: ctx, cancel: cancel, factory: factory, current: initial,
		destination: initial.Destination(), changed: make(chan struct{}), done: make(chan struct{})}
	go m.run()
	return m
}

func (m *Manager) signal() {
	close(m.changed)
	m.changed = make(chan struct{})
}

func (m *Manager) run() {
	defer close(m.done)
	defer func() {
		m.mu.Lock()
		if m.current != nil {
			m.current.Close()
			m.current = nil
		}
		m.signal()
		m.mu.Unlock()
	}()
	delay := time.Second
	for {
		m.mu.Lock()
		current := m.current
		m.mu.Unlock()
		if current != nil {
			select {
			case <-m.ctx.Done():
				return
			case <-current.Done():
			}
			m.mu.Lock()
			current.Close()
			m.current = nil
			m.signal()
			m.mu.Unlock()
			delay = time.Second
		}
		timer := time.NewTimer(delay)
		select {
		case <-m.ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		attempt, cancel := context.WithTimeout(m.ctx, 2*time.Minute)
		next, err := m.factory(attempt)
		cancel()
		if err != nil {
			delay *= 2
			if delay > 30*time.Second {
				delay = 30 * time.Second
			}
			continue
		}
		// A replacement must retain the same public identity.
		if next.Destination() != m.destination {
			next.Close()
			delay = 30 * time.Second
			continue
		}
		m.mu.Lock()
		if m.ctx.Err() != nil {
			m.mu.Unlock()
			next.Close()
			return
		}
		m.current = next
		m.signal()
		m.mu.Unlock()
	}
}

func (m *Manager) session(ctx context.Context) (ManagedSession, error) {
	for {
		m.mu.Lock()
		current, changed := m.current, m.changed
		m.mu.Unlock()
		if err := m.ctx.Err(); err != nil {
			return nil, err
		}
		if current != nil {
			select {
			case <-current.Done():
			default:
				return current, nil
			}
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-m.ctx.Done():
			return nil, m.ctx.Err()
		case <-changed:
		}
	}
}

func (m *Manager) Destination() string   { return m.destination }
func (m *Manager) Done() <-chan struct{} { return m.done }
func (m *Manager) Close() error          { m.cancel(); <-m.done; return nil }

func (m *Manager) Dial(ctx context.Context, destination string) (net.Conn, error) {
	s, err := m.session(ctx)
	if err != nil {
		return nil, err
	}
	return s.Dial(ctx, destination)
}

// Accept resumes waiting after a lost session. Other errors are returned.
func (m *Manager) Accept(ctx context.Context) (net.Conn, string, error) {
	delay := time.Second
	for {
		s, err := m.session(ctx)
		if err != nil {
			return nil, "", err
		}
		conn, peer, err := s.Accept(ctx)
		if err == nil {
			return conn, peer, nil
		}
		select {
		case <-s.Done():
			continue
		default:
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, "", ctx.Err()
		case <-m.ctx.Done():
			timer.Stop()
			return nil, "", m.ctx.Err()
		case <-s.Done():
			timer.Stop()
		case <-timer.C:
		}
		if delay < 8*time.Second {
			delay *= 2
		}
	}
}
