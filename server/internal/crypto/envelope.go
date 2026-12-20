package crypto

import (
	"crypto/rand"
	"errors"
	"fmt"

	"golang.org/x/crypto/chacha20poly1305"
)

// ErrCannotDecrypt is the one error for every failure to open sealed data: a
// wrong key, changed bytes or a wrong context look the same to a caller.
var ErrCannotDecrypt = errors.New("cannot decrypt: wrong key, wrong context or damaged data")

// seal encrypts plaintext with XChaCha20-Poly1305 under key. The context is
// authenticated but not stored: opening needs the same context. The result is
// nonce followed by ciphertext.
func seal(key Key, plaintext, context []byte) ([]byte, error) {
	aead, err := chacha20poly1305.NewX(key[:])
	if err != nil {
		return nil, err
	}
	out := make([]byte, aead.NonceSize(), aead.NonceSize()+len(plaintext)+aead.Overhead())
	if _, err := rand.Read(out); err != nil {
		return nil, fmt.Errorf("cannot read random bytes: %w", err)
	}
	return aead.Seal(out, out, plaintext, context), nil
}

// open reverses seal.
func open(key Key, sealed, context []byte) ([]byte, error) {
	aead, err := chacha20poly1305.NewX(key[:])
	if err != nil {
		return nil, err
	}
	if len(sealed) < aead.NonceSize()+aead.Overhead() {
		return nil, ErrCannotDecrypt
	}
	n := aead.NonceSize()
	pt, err := aead.Open(nil, sealed[:n], sealed[n:], context)
	if err != nil {
		return nil, ErrCannotDecrypt
	}
	return pt, nil
}

// Seal and Open are the plain envelope primitives for callers that hold a key
// themselves, such as the backup and recovery kit code.
func Seal(key Key, plaintext, context []byte) ([]byte, error) { return seal(key, plaintext, context) }

// Open reverses Seal.
func Open(key Key, sealed, context []byte) ([]byte, error) { return open(key, sealed, context) }
