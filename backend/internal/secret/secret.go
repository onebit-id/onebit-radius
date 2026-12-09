// Package secret encrypts credentials (OLT, SNMP, CHR, VPN) at rest with AES-256-GCM.
package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

const prefix = "v1:"

type Box struct{ aead cipher.AEAD }

// ParseKey accepts a base64-encoded 32-byte key, a 64-char hex key, or falls
// back to SHA-256 of an arbitrary passphrase so dev setups work cleanly.
func ParseKey(raw string) ([]byte, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("encryption key is empty")
	}
	if b, err := base64.StdEncoding.DecodeString(raw); err == nil && len(b) == 32 {
		return b, nil
	}
	if b, err := hex.DecodeString(raw); err == nil && len(b) == 32 {
		return b, nil
	}
	if len(raw) == 32 {
		return []byte(raw), nil
	}
	sum := sha256.Sum256([]byte(raw))
	return sum[:], nil
}

func New(key []byte) (*Box, error) {
	if len(key) != 32 {
		return nil, errors.New("kunci enkripsi harus 32 byte")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead: aead}, nil
}

// Encrypt encrypts plaintext into a versioned base64 string (used by Tunnel).
func (b *Box) Encrypt(plain string) (string, error) {
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := b.aead.Seal(nonce, nonce, []byte(plain), nil)
	return prefix + base64.StdEncoding.EncodeToString(sealed), nil
}

// Decrypt decrypts a string produced by Encrypt.
func (b *Box) Decrypt(enc string) (string, error) {
	if !strings.HasPrefix(enc, prefix) {
		return "", errors.New("format ciphertext tidak dikenal")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(enc, prefix))
	if err != nil {
		return "", fmt.Errorf("decode ciphertext: %w", err)
	}
	if len(raw) < b.aead.NonceSize() {
		return "", errors.New("ciphertext terlalu pendek")
	}
	nonce, data := raw[:b.aead.NonceSize()], raw[b.aead.NonceSize():]
	plain, err := b.aead.Open(nil, nonce, data, nil)
	if err != nil {
		return "", errors.New("gagal dekripsi: ENCRYPTION_KEY berbeda atau data rusak")
	}
	return string(plain), nil
}

// Seal encrypts plaintext into raw nonce || ciphertext bytes (used by OLT).
func (b *Box) Seal(plaintext string) ([]byte, error) {
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return b.aead.Seal(nonce, nonce, []byte(plaintext), nil), nil
}

// Open decrypts raw bytes produced by Seal.
func (b *Box) Open(sealed []byte) (string, error) {
	n := b.aead.NonceSize()
	if len(sealed) < n {
		return "", errors.New("data terenkripsi terlalu pendek")
	}
	plain, err := b.aead.Open(nil, sealed[:n], sealed[n:], nil)
	if err != nil {
		return "", errors.New("gagal mendekripsi kredensial: ENCRYPTION_KEY berbeda atau data rusak")
	}
	return string(plain), nil
}
