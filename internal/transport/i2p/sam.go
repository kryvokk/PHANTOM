// Package i2p provides streaming connections through a local SAM bridge.
package i2p

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"time"
)

const maxLine = 65536

// Session owns a SAM control connection. Closing it terminates its streams.
type Session struct {
	address     string
	timeout     time.Duration
	id          string
	destination string
	control     net.Conn
	ctx         context.Context
	cancel      context.CancelFunc
	once        sync.Once
}

// Open creates a transient streaming session. Tunnel creation may take a minute
// or longer; use the caller's context to bound the entire operation.
func Open(ctx context.Context, address string, timeout time.Duration) (*Session, error) {
	return OpenWithKey(ctx, address, timeout, "")
}

// OpenWithKey uses a SAM private destination key, or a transient one if empty.
func OpenWithKey(ctx context.Context, address string, timeout time.Duration, key string) (*Session, error) {
	if timeout <= 0 {
		return nil, errors.New("SAM handshake timeout must be positive")
	}
	if key != "" && !ValidPrivateKey(key) {
		return nil, errors.New("invalid SAM private destination key")
	}
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return nil, fmt.Errorf("generate session ID: %w", err)
	}
	s := &Session{address: address, timeout: timeout, id: hex.EncodeToString(id[:])}
	conn, reader, err := s.hello(ctx)
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	destination := key
	options := ""
	if destination == "" {
		destination = "TRANSIENT"
		options = " SIGNATURE_TYPE=7"
	}
	err = command(conn, reader, "SESSION CREATE STYLE=STREAM ID="+s.id+" DESTINATION="+destination+options+" i2cp.leaseSetEncType=4", "SESSION", "STATUS")
	if err == nil {
		s.destination, err = ownDestination(conn, reader)
	}
	stopped := stop()
	if err != nil || !stopped || ctx.Err() != nil {
		conn.Close()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}
	s.control = conn
	s.ctx, s.cancel = context.WithCancel(context.Background())
	go func() {
		_, _ = io.Copy(io.Discard, reader)
		s.Close()
	}()
	return s, nil
}

var i2pBase64 = base64.NewEncoding("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-~")

// ValidPrivateKey checks the encoding and minimum length of a SAM private key.
func ValidPrivateKey(key string) bool {
	if len(key) > maxLine/2 || strings.ContainsAny(key, "\r\n") {
		return false
	}
	raw, err := i2pBase64.DecodeString(key)
	return err == nil && len(raw) >= 663
}

// GenerateKey asks the router to generate a persistent destination key.
// The returned secret must never be logged.
func GenerateKey(ctx context.Context, address string, timeout time.Duration) (string, error) {
	if timeout <= 0 {
		return "", errors.New("SAM handshake timeout must be positive")
	}
	s := &Session{address: address, timeout: timeout}
	conn, reader, err := s.hello(ctx)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	if _, err := io.WriteString(conn, "DEST GENERATE SIGNATURE_TYPE=7\n"); err != nil {
		return "", fmt.Errorf("request destination key: %w", err)
	}
	line, err := readLine(reader)
	if err != nil {
		return "", fmt.Errorf("read destination key: %w", err)
	}
	fields := strings.Fields(line)
	if len(fields) >= 3 && fields[0] == "DEST" && fields[1] == "REPLY" {
		for _, field := range fields[2:] {
			if key, ok := strings.CutPrefix(field, "PRIV="); ok && ValidPrivateKey(key) {
				return key, nil
			}
		}
	}
	return "", errors.New("invalid SAM destination key response")
}

func (s *Session) Close() error {
	var err error
	s.once.Do(func() {
		s.cancel()
		err = s.control.Close()
	})
	return err
}

func (s *Session) Done() <-chan struct{} { return s.ctx.Done() }

// Destination returns the public destination of this session.
func (s *Session) Destination() string { return s.destination }

func ownDestination(conn net.Conn, reader *bufio.Reader) (string, error) {
	if _, err := io.WriteString(conn, "NAMING LOOKUP NAME=ME\n"); err != nil {
		return "", fmt.Errorf("request SAM destination: %w", err)
	}
	line, err := readLine(reader)
	if err != nil {
		return "", fmt.Errorf("read SAM destination: %w", err)
	}
	fields := strings.Fields(line)
	if len(fields) >= 3 && fields[0] == "NAMING" && fields[1] == "REPLY" {
		var ok bool
		var value string
		for _, field := range fields[2:] {
			if field == "RESULT=OK" {
				ok = true
			}
			if v, found := strings.CutPrefix(field, "VALUE="); found {
				value = v
			}
		}
		if ok && value != "" {
			return value, nil
		}
	}
	return "", errors.New("SAM could not provide public destination")
}

// Dial opens a stream to an I2P destination or hostname. The caller owns it.
func (s *Session) Dial(ctx context.Context, destination string) (net.Conn, error) {
	if !validDestination(destination) {
		return nil, errors.New("invalid I2P destination")
	}
	conn, reader, cleanup, err := s.stream(ctx)
	if err != nil {
		return nil, err
	}
	err = command(conn, reader, "STREAM CONNECT ID="+s.id+" DESTINATION="+destination, "STREAM", "STATUS")
	return finishStream(ctx, conn, reader, cleanup, err)
}

func validDestination(destination string) bool {
	if destination == "" || len(destination) > maxLine/2 {
		return false
	}
	padding := false
	for _, c := range destination {
		if c == '=' {
			padding = true
			continue
		}
		if padding || !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '~' || c == '.') {
			return false
		}
	}
	return destination[0] != '='
}

// Accept waits for one incoming stream and returns its peer's public destination.
// Cancel ctx or close the session to interrupt the wait.
func (s *Session) Accept(ctx context.Context) (net.Conn, string, error) {
	conn, reader, cleanup, err := s.stream(ctx)
	if err != nil {
		return nil, "", err
	}
	err = command(conn, reader, "STREAM ACCEPT ID="+s.id, "STREAM", "STATUS")
	var peer string
	if err == nil {
		var line string
		line, err = readLine(reader)
		if err == nil {
			fields := strings.Fields(line)
			if len(fields) == 0 || (fields[0] == "STREAM" && len(fields) > 1 && fields[1] == "STATUS") {
				err = errors.New("SAM accept closed or returned an error")
			} else {
				peer = fields[0]
			}
		}
	}
	stream, err := finishStream(ctx, conn, reader, cleanup, err)
	return stream, peer, err
}

// hello bounds TCP dialing and the SAM greeting, then clears the deadline.
func (s *Session) hello(ctx context.Context) (net.Conn, *bufio.Reader, error) {
	handshake, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(handshake, "tcp", s.address)
	if err != nil {
		return nil, nil, fmt.Errorf("connect to SAM: %w", err)
	}
	stop := context.AfterFunc(handshake, func() { conn.Close() })
	reader := bufio.NewReaderSize(conn, maxLine)
	err = command(conn, reader, "HELLO VERSION MIN=3.1 MAX=3.1", "HELLO", "REPLY")
	stopped := stop()
	if err != nil || !stopped || handshake.Err() != nil {
		conn.Close()
		if handshake.Err() != nil {
			return nil, nil, handshake.Err()
		}
		return nil, nil, err
	}
	return conn, reader, nil
}

// stream keeps cancellation attached until the command has completed.
// The session callback remains active for the lifetime of the returned stream.
func (s *Session) stream(ctx context.Context) (net.Conn, *bufio.Reader, func(), error) {
	if s.ctx.Err() != nil {
		return nil, nil, nil, errors.New("SAM session closed")
	}
	conn, reader, err := s.hello(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	stopRequest := context.AfterFunc(ctx, func() { conn.Close() })
	stopSession := context.AfterFunc(s.ctx, func() { conn.Close() })
	// Wrap Close so callbacks do not retain completed streams.
	wrapped := &bufferedConn{Conn: conn, reader: reader, stopSession: stopSession}
	return wrapped, reader, func() { stopRequest() }, nil
}

type bufferedConn struct {
	net.Conn
	reader      *bufio.Reader
	stopSession func() bool
}

func (c *bufferedConn) Read(p []byte) (int, error) { return c.reader.Read(p) }
func (c *bufferedConn) Close() error {
	c.stopSession()
	return c.Conn.Close()
}

func finishStream(ctx context.Context, conn net.Conn, _ *bufio.Reader, cleanup func(), err error) (net.Conn, error) {
	cleanup()
	if ctx.Err() != nil {
		conn.Close()
		return nil, ctx.Err()
	}
	if err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}

func command(conn net.Conn, reader *bufio.Reader, cmd, first, second string) error {
	if _, err := io.WriteString(conn, cmd+"\n"); err != nil {
		return fmt.Errorf("write SAM command: %w", err)
	}
	line, err := readLine(reader)
	if err != nil {
		return fmt.Errorf("read SAM reply: %w", err)
	}
	fields := strings.Fields(line)
	if len(fields) < 3 || fields[0] != first || fields[1] != second {
		return fmt.Errorf("unexpected SAM %s reply", first)
	}
	for _, field := range fields[2:] {
		if result, ok := strings.CutPrefix(field, "RESULT="); ok {
			if result != "OK" {
				return fmt.Errorf("SAM %s failed: %s", first, result)
			}
			return nil
		}
	}
	return fmt.Errorf("SAM %s reply missing result", first)
}

func readLine(reader *bufio.Reader) (string, error) {
	line, err := reader.ReadSlice('\n')
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(strings.TrimSuffix(string(line), "\n"), "\r"), nil
}
