// Package secrets seals sensitive settings (VPN keys, tokens, passwords) with
// AES-256-GCM before they are stored, so a copied database alone reveals nothing.
package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
)

// Box seals and opens values with one key.
type Box struct {
	aead cipher.AEAD
	key  []byte
}

// Open loads the 32-byte key at path, creating it (mode 0600) on first use.
// Keep it with backups: without it, stored secrets can't be recovered.
func Open(path string) (*Box, error) {
	key, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		key = make([]byte, 32)
		rand.Read(key)
		if err = os.WriteFile(path, key, 0o600); err != nil {
			return nil, fmt.Errorf("create secret key: %w", err)
		}
	}
	if err != nil {
		return nil, fmt.Errorf("read secret key: %w", err)
	}
	if len(key) != 32 {
		return nil, fmt.Errorf("secret key %s: want 32 bytes, got %d", path, len(key))
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead: aead, key: key}, nil
}

// Derive is a key for one purpose, made from the box's key: the same for the
// same purpose, and revealing nothing about the box's key or other purposes.
func (b *Box) Derive(purpose string) []byte {
	m := hmac.New(sha256.New, b.key)
	m.Write([]byte(purpose))
	return m.Sum(nil)
}

// Seal encrypts plain. name is bound in as associated data, so a sealed value
// can't be moved to a different setting.
func (b *Box) Seal(name, plain string) string {
	nonce := make([]byte, b.aead.NonceSize())
	rand.Read(nonce)
	return base64.StdEncoding.EncodeToString(b.aead.Seal(nonce, nonce, []byte(plain), []byte(name)))
}

// Unseal reverses Seal.
func (b *Box) Unseal(name, sealed string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(sealed)
	if err != nil || len(raw) < b.aead.NonceSize() {
		return "", fmt.Errorf("secret %s: malformed", name)
	}
	n := b.aead.NonceSize()
	plain, err := b.aead.Open(nil, raw[:n], raw[n:], []byte(name))
	if err != nil {
		return "", fmt.Errorf("secret %s: cannot decrypt (wrong secret.key?)", name)
	}
	return string(plain), nil
}
