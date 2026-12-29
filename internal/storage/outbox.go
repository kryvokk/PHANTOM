package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/kryvokk/PHANTOM/internal/protocol"
)

type Pending struct {
	Contact  string
	Message  protocol.Message
	Attempts int
}

// Enqueue records outgoing history and the pending send in one transaction.
func (s *Store) Enqueue(ctx context.Context, contact string, msg protocol.Message) error {
	if err := msg.Validate(); err != nil {
		return err
	}
	data, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, "INSERT INTO messages(contact,id,direction,sent_at,payload) VALUES(?,?,'out',?,?)",
		contact, msg.ID, msg.SentAt.UTC().Format("2006-01-02T15:04:05.000000000Z"), data)
	if err != nil {
		return fmt.Errorf("save outgoing: %w", err)
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO outbox(contact,id,payload) VALUES(?,?,?)", contact, msg.ID, data)
	if err != nil {
		return fmt.Errorf("enqueue: %w", err)
	}
	return tx.Commit()
}

func (s *Store) Due(ctx context.Context, limit int) ([]Pending, error) {
	if limit < 1 || limit > 100 {
		return nil, fmt.Errorf("invalid outbox limit")
	}
	rows, err := s.db.QueryContext(ctx, "SELECT contact,payload,attempts FROM outbox WHERE next_attempt<=? ORDER BY next_attempt,id LIMIT ?", time.Now().UnixMilli(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []Pending
	for rows.Next() {
		var p Pending
		var data []byte
		if err := rows.Scan(&p.Contact, &data, &p.Attempts); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(data, &p.Message); err != nil {
			return nil, err
		}
		if err := p.Message.Validate(); err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	return list, rows.Err()
}

// StreamWritten removes a pending item after a successful stream write.
// This does not confirm receipt by the peer.
func (s *Store) StreamWritten(ctx context.Context, p Pending) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM outbox WHERE contact=? AND id=?", p.Contact, p.Message.ID)
	return err
}

func (s *Store) RetryLater(ctx context.Context, p Pending) error {
	delay := time.Second
	for n := 0; n < p.Attempts && delay < time.Minute; n++ {
		delay *= 2
	}
	if delay > time.Minute {
		delay = time.Minute
	}
	_, err := s.db.ExecContext(ctx, "UPDATE outbox SET attempts=attempts+1,next_attempt=? WHERE contact=? AND id=?",
		time.Now().Add(delay).UnixMilli(), p.Contact, p.Message.ID)
	return err
}
