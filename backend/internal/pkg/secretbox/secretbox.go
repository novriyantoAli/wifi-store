// Package secretbox seals short secrets that must be read back later, using
// AES-256-GCM with associated data. The provider marketplace uses it for the one
// hotspot credential per Order: the ciphertext is bound to the Order id, so a
// copied value cannot be replayed onto another Order (ADR 0005).
//
// It is deliberately not a general field-encryption layer. Plaintext exists only
// in memory while a credential is written or dispatched.
package secretbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

var (
	// ErrEmptyKey reports a blank key; the caller should fail boot rather than
	// store credentials under a guessable key.
	ErrEmptyKey = errors.New("secretbox: key is empty")
	// ErrInvalidCiphertext reports a sealed value that cannot be a nonce-prefixed
	// AES-GCM ciphertext (bad base64 or too short).
	ErrInvalidCiphertext = errors.New("secretbox: invalid ciphertext")
	// ErrOpen reports authentication failure: a wrong key, altered ciphertext, or
	// different associated data.
	ErrOpen = errors.New("secretbox: decrypt failed")
)

// Box seals and opens short secrets under one key.
type Box struct {
	aead cipher.AEAD
}

// New builds a Box from configured key material. The material is hashed to the
// 32-byte AES-256 key size, so the caller may supply a passphrase of any length;
// entropy comes from the configured secret, not from the hash.
func New(key string) (*Box, error) {
	if strings.TrimSpace(key) == "" {
		return nil, ErrEmptyKey
	}

	sum := sha256.Sum256([]byte(key))
	block, err := aes.NewCipher(sum[:])
	if err != nil {
		return nil, fmt.Errorf("secretbox: build cipher: %w", err)
	}

	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("secretbox: build GCM: %w", err)
	}

	return &Box{aead: aead}, nil
}

// Seal encrypts plaintext and returns nonce-prefixed ciphertext as unpadded
// base64url. associatedData is authenticated but not stored; Open must be given
// the same value (the Order id, in the marketplace).
func (b *Box) Seal(plaintext, associatedData string) (string, error) {
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("secretbox: generate nonce: %w", err)
	}

	sealed := b.aead.Seal(nonce, nonce, []byte(plaintext), []byte(associatedData))
	return base64.RawURLEncoding.EncodeToString(sealed), nil
}

// Open decrypts a value produced by Seal with the same associatedData.
func (b *Box) Open(sealed, associatedData string) (string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(sealed)
	if err != nil {
		return "", ErrInvalidCiphertext
	}

	nonceSize := b.aead.NonceSize()
	if len(raw) < nonceSize {
		return "", ErrInvalidCiphertext
	}

	plaintext, err := b.aead.Open(nil, raw[:nonceSize], raw[nonceSize:], []byte(associatedData))
	if err != nil {
		return "", ErrOpen
	}

	return string(plaintext), nil
}
