// Package secure encrypts and authenticates messages using pinned peer keys.
package secure

import (
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/hpke"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"github.com/kryvokk/PHANTOM/internal/protocol"
)

const suite = "PHANTOM/secure/v1"
const maxCiphertext = 2 * protocol.MaxFrameSize

type PublicKey struct {
	Signing    ed25519.PublicKey
	Encryption []byte
}

type Identity struct {
	sign    ed25519.PrivateKey
	encrypt *ecdh.PrivateKey
}

func Generate() (*Identity, error) {
	_, signing, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	encryption, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	return &Identity{sign: signing, encrypt: encryption}, nil
}

func (i *Identity) Public() PublicKey {
	return PublicKey{
		Signing:    append(ed25519.PublicKey(nil), i.sign.Public().(ed25519.PublicKey)...),
		Encryption: i.encrypt.PublicKey().Bytes(),
	}
}

func (p PublicKey) Fingerprint() (string, error) {
	if len(p.Signing) != ed25519.PublicKeySize || len(p.Encryption) != 32 {
		return "", errors.New("invalid public keys")
	}
	hash := sha256.New()
	hash.Write([]byte(suite))
	hash.Write(p.Signing)
	hash.Write(p.Encryption)
	return hex.EncodeToString(hash.Sum(nil)), nil
}

type Envelope struct {
	Version    int    `json:"version"`
	Sender     string `json:"sender"`
	Recipient  string `json:"recipient"`
	Ciphertext []byte `json:"ciphertext"`
	Signature  []byte `json:"signature"`
}

// Seal encrypts to a previously verified recipient public key.
func (i *Identity) Seal(recipient PublicKey, msg protocol.Message) (Envelope, error) {
	if err := msg.Validate(); err != nil {
		return Envelope{}, err
	}
	to, err := recipient.Fingerprint()
	if err != nil {
		return Envelope{}, err
	}
	from, err := i.Public().Fingerprint()
	if err != nil {
		return Envelope{}, err
	}
	pub, err := ecdh.X25519().NewPublicKey(recipient.Encryption)
	if err != nil {
		return Envelope{}, err
	}
	kem, err := hpke.NewDHKEMPublicKey(pub)
	if err != nil {
		return Envelope{}, err
	}
	plain, err := json.Marshal(msg)
	if err != nil {
		return Envelope{}, err
	}
	if len(plain) > protocol.MaxFrameSize {
		return Envelope{}, errors.New("message too large")
	}
	env := Envelope{Version: 1, Sender: from, Recipient: to}
	env.Ciphertext, err = hpke.Seal(kem, hpke.HKDFSHA256(), hpke.AES256GCM(), []byte(suite), plain)
	if err != nil {
		return Envelope{}, fmt.Errorf("encrypt: %w", err)
	}
	env.Signature = ed25519.Sign(i.sign, signedBytes(env))
	return env, nil
}

// Open verifies against a trusted peer key before decrypting. Replay state
// must be shared across all connections from that peer.
func (i *Identity) Open(peer PublicKey, env Envelope, replay ReplayGuard) (protocol.Message, error) {
	if replay == nil {
		return protocol.Message{}, errors.New("missing replay guard")
	}
	msg, err := i.VerifyAndDecrypt(peer, env)
	if err != nil {
		return protocol.Message{}, err
	}
	if err := replay.CheckAndMark(env.Sender, msg.ID); err != nil {
		return protocol.Message{}, fmt.Errorf("replay check: %w", err)
	}
	return msg, nil
}

// VerifyAndDecrypt authenticates the message without modifying replay state.
// The caller must atomically record the result and its replay marker before use.
func (i *Identity) VerifyAndDecrypt(peer PublicKey, env Envelope) (protocol.Message, error) {
	fail := func() (protocol.Message, error) { return protocol.Message{}, errors.New("invalid secure message") }
	if env.Version != 1 || len(env.Ciphertext) > maxCiphertext || len(env.Signature) != ed25519.SignatureSize {
		return fail()
	}
	from, err := peer.Fingerprint()
	if err != nil || from != env.Sender {
		return fail()
	}
	to, err := i.Public().Fingerprint()
	if err != nil || to != env.Recipient {
		return fail()
	}
	if !ed25519.Verify(peer.Signing, signedBytes(env), env.Signature) {
		return fail()
	}
	key, err := hpke.NewDHKEMPrivateKey(i.encrypt)
	if err != nil {
		return fail()
	}
	plain, err := hpke.Open(key, hpke.HKDFSHA256(), hpke.AES256GCM(), []byte(suite), env.Ciphertext)
	if err != nil || len(plain) > protocol.MaxFrameSize {
		return fail()
	}
	var msg protocol.Message
	if err := json.Unmarshal(plain, &msg); err != nil || msg.Validate() != nil {
		return fail()
	}
	return msg, nil
}

// ReplayGuard atomically records a verified message ID or returns an error.
type ReplayGuard interface {
	CheckAndMark(sender, id string) error
}

// Fixed-size fingerprints and a versioned domain separate the signed fields.
func signedBytes(env Envelope) []byte {
	out := make([]byte, 0, len(suite)+128+len(env.Ciphertext))
	out = append(out, suite...)
	out = append(out, env.Sender...)
	out = append(out, env.Recipient...)
	out = append(out, env.Ciphertext...)
	return out
}

// ReplayCache is bounded and fails closed when full. It is process-local.
type ReplayCache struct {
	mu    sync.Mutex
	seen  map[string]struct{}
	limit int
}

func NewReplayCache(limit int) *ReplayCache {
	return &ReplayCache{seen: make(map[string]struct{}), limit: limit}
}

func (c *ReplayCache) Accept(sender, id string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	key := sender + ":" + id
	if _, ok := c.seen[key]; ok || len(c.seen) >= c.limit {
		return false
	}
	c.seen[key] = struct{}{}
	return true
}

func (c *ReplayCache) CheckAndMark(sender, id string) error {
	if !c.Accept(sender, id) {
		return errors.New("duplicate message or replay cache full")
	}
	return nil
}
