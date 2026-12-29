package cli

import (
	"context"
	"errors"
	"time"

	"github.com/kryvokk/PHANTOM/internal/secure"
	"github.com/kryvokk/PHANTOM/internal/storage"
)

func (c *Chat) flush(ctx context.Context) {
	pending, err := c.store.Due(ctx, 32)
	if err != nil {
		if ctx.Err() == nil {
			c.print("Outbox error: %v\n", err)
		}
		return
	}
	for _, p := range pending {
		if ctx.Err() != nil {
			return
		}
		if err := c.sendPending(ctx, p); err != nil {
			if ctx.Err() != nil {
				return
			}
			if err := c.store.RetryLater(ctx, p); err != nil {
				c.print("Retry error: %v\n", err)
			}
			continue
		}
		if err := c.store.Acknowledge(ctx, p); err != nil {
			c.print("Outbox update error: %v\n", err)
		}
	}
}

func (c *Chat) sendPending(ctx context.Context, p storage.Pending) error {
	contact, err := c.store.Contact(ctx, p.Contact)
	if err != nil {
		return err
	}
	env, err := c.identity.Seal(contact.Key, p.Message)
	if err != nil {
		return err
	}
	dialCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	conn, err := c.transport.Dial(dialCtx, contact.Destination)
	if err != nil {
		return err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	if err := conn.SetWriteDeadline(time.Now().Add(20 * time.Second)); err != nil {
		return err
	}
	if err := secure.Write(conn, env); err != nil {
		return err
	}
	if err := conn.SetReadDeadline(time.Now().Add(30 * time.Second)); err != nil {
		return err
	}
	ack, err := secure.Read(conn)
	if err != nil {
		return err
	}
	receipt, err := c.identity.VerifyAndDecrypt(contact.Key, ack)
	if err != nil || receipt.Kind != "receipt" || receipt.Text != p.Message.ID {
		return errors.New("invalid delivery receipt")
	}
	return nil
}
