package protocol

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	msg, err := NewMessage("Привет, PHANTOM")
	if err != nil {
		t.Fatal(err)
	}
	var stream bytes.Buffer
	for range 2 {
		if err := Write(&stream, msg); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		got, err := Read(&stream)
		if err != nil || got != msg {
			t.Fatalf("got %+v, %v", got, err)
		}
	}
	if _, err := Read(&stream); !errors.Is(err, io.EOF) {
		t.Fatalf("expected EOF, got %v", err)
	}
}

func TestRejectInvalidFrames(t *testing.T) {
	frame := func(body string) []byte {
		data := make([]byte, 4)
		binary.BigEndian.PutUint32(data, uint32(len(body)))
		return append(data, body...)
	}
	oversized := make([]byte, 4)
	binary.BigEndian.PutUint32(oversized, MaxFrameSize+1)
	for name, data := range map[string][]byte{
		"oversized":     oversized,
		"empty":         frame(""),
		"truncated":     {0, 0, 0, 10, 'x'},
		"invalid JSON":  frame("{"),
		"unknown field": frame(`{"version":1,"unexpected":true}`),
		"bad version":   frame(`{"version":2}`),
		"trailing JSON": frame("{} {}"),
		"invalid UTF-8": frame(string([]byte{0xff})),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Read(bytes.NewReader(data)); err == nil {
				t.Fatal("expected rejection")
			}
		})
	}
}

func TestMessageLimits(t *testing.T) {
	for _, text := range []string{"", strings.Repeat("x", MaxTextSize+1), string([]byte{0xff})} {
		if _, err := NewMessage(text); err == nil {
			t.Fatal("expected invalid text")
		}
	}
	if _, err := NewMessage(strings.Repeat("x", MaxTextSize)); err != nil {
		t.Fatal(err)
	}
}
