// Package protocol implements versioned, length-prefixed PHANTOM messages.
// Frames provide serialization only. They are not authenticated or encrypted.
package protocol

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"
	"unicode/utf8"
)

const (
	Version      = 1
	MaxFrameSize = 64 * 1024
	MaxTextSize  = 16 * 1024
)

type Message struct {
	Version int       `json:"version"`
	Kind    string    `json:"kind,omitempty"`
	ID      string    `json:"id"`
	SentAt  time.Time `json:"sent_at"`
	Text    string    `json:"text"`
}

func NewMessage(text string) (Message, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return Message{}, fmt.Errorf("generate message ID: %w", err)
	}
	msg := Message{Version: Version, ID: hex.EncodeToString(id[:]), SentAt: time.Now().UTC(), Text: text}
	if err := msg.Validate(); err != nil {
		return Message{}, err
	}
	return msg, nil
}

func NewReceipt(messageID string) (Message, error) {
	msg, err := NewMessage(messageID)
	if err != nil {
		return Message{}, err
	}
	msg.Kind = "receipt"
	return msg, msg.Validate()
}

func (m Message) Validate() error {
	if m.Version != Version {
		return fmt.Errorf("unsupported protocol version %d", m.Version)
	}
	id, err := hex.DecodeString(m.ID)
	if err != nil || len(id) != 16 || hex.EncodeToString(id) != m.ID {
		return errors.New("invalid message ID")
	}
	if m.SentAt.IsZero() {
		return errors.New("missing message timestamp")
	}
	if m.Kind != "" && m.Kind != "receipt" {
		return errors.New("invalid message kind")
	}
	if m.Kind == "receipt" {
		ref, err := hex.DecodeString(m.Text)
		if err != nil || len(ref) != 16 || hex.EncodeToString(ref) != m.Text {
			return errors.New("invalid receipt reference")
		}
	}
	if !utf8.ValidString(m.Text) || len(m.Text) == 0 || len(m.Text) > MaxTextSize {
		return errors.New("invalid message text or size")
	}
	return nil
}

// Write writes one frame. Concurrent writers must serialize access to w.
func Write(w io.Writer, msg Message) error {
	if err := msg.Validate(); err != nil {
		return err
	}
	data, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("encode message: %w", err)
	}
	if len(data) > MaxFrameSize {
		return errors.New("encoded message exceeds frame limit")
	}
	var header [4]byte
	binary.BigEndian.PutUint32(header[:], uint32(len(data)))
	if err := writeAll(w, header[:]); err != nil {
		return fmt.Errorf("write frame header: %w", err)
	}
	if err := writeAll(w, data); err != nil {
		return fmt.Errorf("write frame body: %w", err)
	}
	return nil
}

func writeAll(w io.Writer, data []byte) error {
	for len(data) > 0 {
		n, err := w.Write(data)
		if n < 0 || n > len(data) {
			return io.ErrShortWrite
		}
		data = data[n:]
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrShortWrite
		}
	}
	return nil
}

// Read reads exactly one frame without consuming subsequent frames.
func Read(r io.Reader) (Message, error) {
	var header [4]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return Message{}, fmt.Errorf("read frame header: %w", err)
	}
	size := binary.BigEndian.Uint32(header[:])
	if size == 0 || size > MaxFrameSize {
		return Message{}, errors.New("invalid frame size")
	}
	data := make([]byte, int(size))
	if _, err := io.ReadFull(r, data); err != nil {
		return Message{}, fmt.Errorf("read frame body: %w", err)
	}
	if !utf8.Valid(data) {
		return Message{}, errors.New("invalid UTF-8 frame")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var msg Message
	if err := decoder.Decode(&msg); err != nil {
		return Message{}, fmt.Errorf("decode message: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return Message{}, errors.New("unexpected trailing message data")
	}
	if err := msg.Validate(); err != nil {
		return Message{}, err
	}
	return msg, nil
}
