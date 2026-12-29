package secure

import (
	"bytes"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/kryvokk/PHANTOM/internal/protocol"
)

func TestSecureExchange(t *testing.T) {
	alice, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	bob, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	other, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	msg, err := protocol.NewMessage("private message")
	if err != nil {
		t.Fatal(err)
	}
	env, err := alice.Seal(bob.Public(), msg)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(env.Ciphertext, []byte(msg.Text)) {
		t.Fatal("plaintext in ciphertext")
	}

	if _, err := bob.Open(other.Public(), env, NewReplayCache(10)); err == nil {
		t.Fatal("accepted untrusted sender")
	}
	if _, err := other.Open(alice.Public(), env, NewReplayCache(10)); err == nil {
		t.Fatal("accepted wrong recipient")
	}
	bad := env
	bad.Ciphertext = append([]byte(nil), env.Ciphertext...)
	bad.Ciphertext[0] ^= 1
	if _, err := bob.Open(alice.Public(), bad, NewReplayCache(10)); err == nil {
		t.Fatal("accepted modified ciphertext")
	}
	cache := NewReplayCache(10)
	got, err := bob.Open(alice.Public(), env, cache)
	if err != nil || got != msg {
		t.Fatalf("open: %+v, %v", got, err)
	}
	if _, err := bob.Open(alice.Public(), env, cache); err == nil {
		t.Fatal("accepted replay")
	}
}

func TestReplayConcurrent(t *testing.T) {
	cache := NewReplayCache(1)
	var accepted atomic.Int32
	var wg sync.WaitGroup
	for range 32 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if cache.Accept("sender", "id") {
				accepted.Add(1)
			}
		}()
	}
	wg.Wait()
	if accepted.Load() != 1 {
		t.Fatalf("accepted %d times", accepted.Load())
	}
	if cache.Accept("sender", "other") {
		t.Fatal("cache should fail closed when full")
	}
}

func TestWire(t *testing.T) {
	alice, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	bob, err := Generate()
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
	var buf bytes.Buffer
	if err := Write(&buf, env); err != nil {
		t.Fatal(err)
	}
	decoded, err := Read(&buf)
	if err != nil {
		t.Fatal(err)
	}
	got, err := bob.Open(alice.Public(), decoded, NewReplayCache(1))
	if err != nil || got != msg {
		t.Fatalf("got %+v, %v", got, err)
	}
	if _, err := Read(bytes.NewReader([]byte{255, 255, 255, 255})); err == nil {
		t.Fatal("accepted oversized envelope")
	}
}
