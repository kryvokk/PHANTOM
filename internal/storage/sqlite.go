// Package storage persists trusted contacts, messages and replay markers.
package storage

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/kryvokk/PHANTOM/internal/protocol"
	"github.com/kryvokk/PHANTOM/internal/secure"
	_ "modernc.org/sqlite"
)

type Store struct{ db *sql.DB }

func Open(ctx context.Context, path string) (*Store, error) {
	if path == "" {
		return nil, errors.New("empty database path")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	dir := filepath.Dir(abs)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return nil, errors.New("database directory must be private")
	}
	f, err := os.OpenFile(abs, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err == nil {
		if err := f.Close(); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, os.ErrExist) {
		return nil, err
	}
	info, err = os.Lstat(abs)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return nil, errors.New("database must be a private regular file")
	}
	u := url.URL{Scheme: "file", Path: abs}
	q := u.Query()
	q.Add("_pragma", "foreign_keys(1)")
	q.Add("_pragma", "busy_timeout(5000)")
	u.RawQuery = q.Encode()
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	// Keep connection-level settings consistent and serialize local writes.
	db.SetMaxOpenConns(1)
	store := &Store{db: db}
	if err := store.migrate(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate database: %w", err)
	}
	return store, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version > 3 {
		return fmt.Errorf("unsupported database version %d", version)
	}
	if version == 0 {
		_, err = tx.ExecContext(ctx, `
CREATE TABLE contacts (
 fingerprint TEXT PRIMARY KEY, name TEXT NOT NULL,
 signing BLOB NOT NULL, encryption BLOB NOT NULL
);
CREATE TABLE messages (
 contact TEXT NOT NULL REFERENCES contacts(fingerprint),
 id TEXT NOT NULL, direction TEXT NOT NULL CHECK(direction IN ('in','out')),
 sent_at TEXT NOT NULL, payload BLOB NOT NULL,
 PRIMARY KEY(contact, id, direction)
);
CREATE INDEX messages_time ON messages(contact, sent_at);
CREATE TABLE replay (
 sender TEXT NOT NULL, id TEXT NOT NULL, PRIMARY KEY(sender, id)
);
PRAGMA user_version = 1;
`)
		if err != nil {
			return err
		}
		version = 1
	}
	if version == 1 {
		if _, err := tx.ExecContext(ctx, "ALTER TABLE contacts ADD COLUMN destination TEXT NOT NULL DEFAULT ''; PRAGMA user_version = 2;"); err != nil {
			return err
		}
		version = 2
	}
	if version == 2 {
		if _, err := tx.ExecContext(ctx, `
CREATE TABLE outbox (
 contact TEXT NOT NULL REFERENCES contacts(fingerprint),
 id TEXT NOT NULL, payload BLOB NOT NULL,
 attempts INTEGER NOT NULL DEFAULT 0, next_attempt INTEGER NOT NULL DEFAULT 0,
 PRIMARY KEY(contact,id)
);
PRAGMA user_version = 3;`); err != nil {
			return err
		}
	}
	return tx.Commit()
}

type Contact struct {
	Name        string
	Key         secure.PublicKey
	Destination string
}

// AddTrustedContact records a key only after the caller has verified its fingerprint.
func (s *Store) AddTrustedContact(ctx context.Context, contact Contact) (string, error) {
	fp, err := contact.Key.Fingerprint()
	if err != nil {
		return "", err
	}
	if len(contact.Name) == 0 || len(contact.Name) > 256 {
		return "", errors.New("invalid contact name")
	}
	_, err = s.db.ExecContext(ctx, "INSERT INTO contacts(fingerprint,name,signing,encryption,destination) VALUES(?,?,?,?,?)",
		fp, contact.Name, []byte(contact.Key.Signing), contact.Key.Encryption, contact.Destination)
	if err != nil {
		return "", fmt.Errorf("add contact: %w", err)
	}
	return fp, nil
}

func (s *Store) Contact(ctx context.Context, fingerprint string) (Contact, error) {
	var c Contact
	var signing []byte
	err := s.db.QueryRowContext(ctx, "SELECT name,signing,encryption,destination FROM contacts WHERE fingerprint=?", fingerprint).
		Scan(&c.Name, &signing, &c.Key.Encryption, &c.Destination)
	c.Key.Signing = signing
	if err != nil {
		return Contact{}, fmt.Errorf("get contact: %w", err)
	}
	fp, err := c.Key.Fingerprint()
	if err != nil || fp != fingerprint {
		return Contact{}, errors.New("invalid stored contact key")
	}
	return c, nil
}

func (s *Store) Contacts(ctx context.Context) ([]Contact, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT name,signing,encryption,destination FROM contacts ORDER BY name,fingerprint")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var contacts []Contact
	for rows.Next() {
		var c Contact
		var signing []byte
		if err := rows.Scan(&c.Name, &signing, &c.Key.Encryption, &c.Destination); err != nil {
			return nil, err
		}
		c.Key.Signing = signing
		contacts = append(contacts, c)
	}
	return contacts, rows.Err()
}

type Record struct {
	Direction string
	Message   protocol.Message
}

var ErrDuplicate = errors.New("duplicate message")

// Receive atomically records a verified incoming message and its replay marker.
// Call only after authenticating the sender and decrypting the message.
func (s *Store) Receive(ctx context.Context, sender string, msg protocol.Message) error {
	if err := msg.Validate(); err != nil {
		return err
	}
	if msg.Kind != "" {
		return errors.New("expected chat message")
	}
	data, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin receive: %w", err)
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO replay(sender,id) VALUES(?,?)", sender, msg.ID)
	if err != nil {
		return fmt.Errorf("record replay marker: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		var existing []byte
		err := tx.QueryRowContext(ctx, "SELECT payload FROM messages WHERE contact=? AND id=? AND direction='in'", sender, msg.ID).Scan(&existing)
		if err == nil && bytes.Equal(existing, data) {
			return ErrDuplicate
		}
		return errors.New("conflicting replay marker")
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO messages(contact,id,direction,sent_at,payload) VALUES(?,?,'in',?,?)",
		sender, msg.ID, msg.SentAt.UTC().Format("2006-01-02T15:04:05.000000000Z"), data)
	if err != nil {
		return fmt.Errorf("save incoming message: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit incoming message: %w", err)
	}
	return nil
}

// SaveMessage stores a validated message. Payloads are plaintext on disk.
func (s *Store) SaveMessage(ctx context.Context, contact string, record Record) error {
	if record.Direction != "in" && record.Direction != "out" {
		return errors.New("invalid direction")
	}
	if err := record.Message.Validate(); err != nil {
		return err
	}
	data, err := json.Marshal(record.Message)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, "INSERT INTO messages(contact,id,direction,sent_at,payload) VALUES(?,?,?,?,?)",
		contact, record.Message.ID, record.Direction, record.Message.SentAt.UTC().Format("2006-01-02T15:04:05.000000000Z"), data)
	if err != nil {
		return fmt.Errorf("save message: %w", err)
	}
	return nil
}

// History returns the most recent records first, with a bounded page size.
func (s *Store) History(ctx context.Context, contact string, limit int) ([]Record, error) {
	if limit < 1 || limit > 1000 {
		return nil, errors.New("history limit must be 1..1000")
	}
	rows, err := s.db.QueryContext(ctx, "SELECT direction,payload FROM messages WHERE contact=? ORDER BY sent_at DESC,id DESC LIMIT ?", contact, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []Record
	for rows.Next() {
		var r Record
		var data []byte
		if err := rows.Scan(&r.Direction, &data); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(data, &r.Message); err != nil {
			return nil, err
		}
		if err := r.Message.Validate(); err != nil {
			return nil, err
		}
		result = append(result, r)
	}
	return result, rows.Err()
}

// CheckAndMark implements secure.ReplayGuard with a durable unique constraint.
func (s *Store) CheckAndMark(sender, id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result, err := s.db.ExecContext(ctx, "INSERT OR IGNORE INTO replay(sender,id) VALUES(?,?)", sender, id)
	if err != nil {
		return fmt.Errorf("record replay marker: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return errors.New("duplicate message")
	}
	return nil
}
