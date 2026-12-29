// Package cli provides the interactive PHANTOM messenger.
package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/kryvokk/PHANTOM/internal/protocol"
	"github.com/kryvokk/PHANTOM/internal/secure"
	"github.com/kryvokk/PHANTOM/internal/storage"
)

type Transport interface {
	Dial(context.Context, string) (net.Conn, error)
	Accept(context.Context) (net.Conn, string, error)
	Destination() string
}

type Card struct {
	Key         secure.PublicKey `json:"key"`
	Destination string           `json:"destination"`
}

type Chat struct {
	transport Transport
	identity  *secure.Identity
	store     *storage.Store
	out       io.Writer
	mu        sync.Mutex
}

func New(transport Transport, id *secure.Identity, store *storage.Store, out io.Writer) *Chat {
	return &Chat{transport: transport, identity: id, store: store, out: out}
}

func (c *Chat) print(format string, args ...any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	fmt.Fprintf(c.out, format, args...)
}

// Run reads commands until quit or cancellation. The caller owns the transport.
func (c *Chat) Run(ctx context.Context, in io.Reader) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	slots := make(chan struct{}, 32)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			conn, _, err := c.transport.Accept(ctx)
			if err != nil {
				if ctx.Err() == nil {
					c.print("Receive stopped: %v\n", err)
				}
				return
			}
			// Bound concurrent incoming readers.
			select {
			case slots <- struct{}{}:
				wg.Add(1)
				go func() {
					defer wg.Done()
					defer func() { <-slots }()
					defer conn.Close()
					c.receive(ctx, conn)
				}()
			default:
				conn.Close()
			}
		}
	}()
	defer func() { cancel(); wg.Wait() }()
	lines := make(chan string)
	readErr := make(chan error, 1)
	go func() {
		defer close(lines)
		scanner := bufio.NewScanner(in)
		scanner.Buffer(make([]byte, 4096), protocol.MaxTextSize+4096)
		for scanner.Scan() {
			select {
			case lines <- scanner.Text():
			case <-ctx.Done():
				return
			}
		}
		readErr <- scanner.Err()
	}()
	fp, _ := c.identity.Public().Fingerprint()
	c.print("Your fingerprint: %s\nCommands: card FILE | add NAME FILE FINGERPRINT | contacts | send FINGERPRINT TEXT | history FINGERPRINT | quit\n", fp)
	for {
		select {
		case <-ctx.Done():
			return nil
		case line, ok := <-lines:
			if !ok {
				return <-readErr
			}
			quit, err := c.command(ctx, strings.TrimSpace(line))
			if err != nil {
				c.print("Error: %v\n", err)
			}
			if quit {
				return nil
			}
		}
	}
}

func (c *Chat) receive(ctx context.Context, conn net.Conn) {
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	conn.SetDeadline(time.Now().Add(20 * time.Second))
	env, err := secure.Read(conn)
	if err != nil {
		return
	}
	contact, err := c.store.Contact(ctx, env.Sender)
	if err != nil {
		return
	}
	msg, err := c.identity.Open(contact.Key, env, c.store)
	if err != nil {
		return
	}
	if err := c.store.SaveMessage(ctx, env.Sender, storage.Record{Direction: "in", Message: msg}); err != nil {
		c.print("History error: %v\n", err)
		return
	}
	c.print("[%s] %q: %q\n", msg.SentAt.Format(time.RFC3339), contact.Name, msg.Text)
}

func (c *Chat) command(ctx context.Context, line string) (bool, error) {
	args := strings.Fields(line)
	if len(args) == 0 {
		return false, nil
	}
	switch args[0] {
	case "quit":
		return true, nil
	case "card":
		if len(args) != 2 {
			return false, errors.New("usage: card FILE")
		}
		data, err := json.MarshalIndent(Card{Key: c.identity.Public(), Destination: c.transport.Destination()}, "", "  ")
		if err != nil {
			return false, err
		}
		f, err := os.OpenFile(args[1], os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return false, err
		}
		_, err = f.Write(data)
		closeErr := f.Close()
		if err != nil {
			return false, err
		}
		return false, closeErr
	case "add":
		if len(args) != 4 {
			return false, errors.New("usage: add NAME FILE FINGERPRINT")
		}
		f, err := os.Open(args[2])
		if err != nil {
			return false, err
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, 65537))
		if err != nil || len(data) > 65536 {
			return false, errors.New("invalid contact card")
		}
		var card Card
		if err := json.Unmarshal(data, &card); err != nil {
			return false, err
		}
		fp, err := card.Key.Fingerprint()
		if err != nil || fp != args[3] || card.Destination == "" || len(card.Destination) > 32768 || strings.ContainsAny(card.Destination, " \t\r\n") {
			return false, errors.New("invalid card or fingerprint mismatch")
		}
		_, err = c.store.AddTrustedContact(ctx, storage.Contact{Name: args[1], Key: card.Key, Destination: card.Destination})
		return false, err
	case "contacts":
		list, err := c.store.Contacts(ctx)
		if err != nil {
			return false, err
		}
		for _, contact := range list {
			fp, err := contact.Key.Fingerprint()
			if err == nil {
				c.print("%q %s\n", contact.Name, fp)
			}
		}
	case "history":
		if len(args) != 2 {
			return false, errors.New("usage: history FINGERPRINT")
		}
		records, err := c.store.History(ctx, args[1], 100)
		if err != nil {
			return false, err
		}
		for _, r := range records {
			c.print("%s %s: %q\n", r.Message.SentAt.Format(time.RFC3339), r.Direction, r.Message.Text)
		}
	case "send":
		if len(args) < 3 {
			return false, errors.New("usage: send FINGERPRINT TEXT")
		}
		contact, err := c.store.Contact(ctx, args[1])
		if err != nil {
			return false, err
		}
		msg, err := protocol.NewMessage(strings.Join(args[2:], " "))
		if err != nil {
			return false, err
		}
		env, err := c.identity.Seal(contact.Key, msg)
		if err != nil {
			return false, err
		}
		dialCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
		defer cancel()
		conn, err := c.transport.Dial(dialCtx, contact.Destination)
		if err != nil {
			return false, err
		}
		defer conn.Close()
		conn.SetWriteDeadline(time.Now().Add(20 * time.Second))
		if err := secure.Write(conn, env); err != nil {
			return false, err
		}
		if err := c.store.SaveMessage(ctx, args[1], storage.Record{Direction: "out", Message: msg}); err != nil {
			return false, fmt.Errorf("sent but history not saved: %w", err)
		}
		c.print("Sent to stream (delivery unconfirmed)\n")
	default:
		return false, errors.New("unknown command")
	}
	return false, nil
}
