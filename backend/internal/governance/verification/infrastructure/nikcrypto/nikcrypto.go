// Package nikcrypto protects the Indonesian NIK at rest and provides the
// deterministic keyed fingerprint used for global uniqueness.
//
// This package deliberately uses only Go's standard library. It is not a
// crypto framework: it owns exactly two operations for one field.
//
//   - EncryptNIK/DecryptNIK: AES-256-GCM with a random 96-bit nonce and a
//     fixed application context as associated data.
//   - Fingerprint: HMAC-SHA256 over the normalized NIK with a SEPARATE key.
//
// The two keys are supplied by environment configuration and must be
// different 32-byte values. There is intentionally no default key and no
// fallback. Plaintext NIK is never logged by this package.
package nikcrypto

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
)

const (
	// KeySize is the required key length for both the AES-256 key and the
	// HMAC-SHA256 key.
	KeySize = 32

	// nonceSize is the standard GCM nonce size.
	nonceSize = 12

	// nikLength is the canonical WNI NIK length.
	nikLength = 16

	// associatedData binds ciphertext to this exact purpose. A ciphertext
	// produced for another field/version cannot be decrypted as a NIK.
	associatedData = "hishumi.kyc.nik.v1"
)

var (
	// ErrMissingKey is returned when a required key is absent.
	ErrMissingKey = errors.New("nikcrypto: required key is missing")
	// ErrInvalidKey is returned when a key cannot be decoded or has the wrong
	// length. The key value is never included in the error.
	ErrInvalidKey = errors.New("nikcrypto: key must be a base64-encoded 32-byte value")
	// ErrKeysMustDiffer is returned when both operations use the same key.
	ErrKeysMustDiffer = errors.New("nikcrypto: encryption and fingerprint keys must differ")
	// ErrInvalidNIK is returned when input is not exactly 16 ASCII digits.
	ErrInvalidNIK = errors.New("nikcrypto: NIK must be exactly 16 digits")
	// ErrInvalidCiphertext is returned when ciphertext/nonce is malformed.
	ErrInvalidCiphertext = errors.New("nikcrypto: invalid NIK ciphertext")
)

// Cipher owns the two keyed operations for NIK data.
type Cipher struct {
	aead  cipher.AEAD
	fpKey []byte
}

// New constructs a Cipher from base64-encoded 32-byte keys.
//
// Keys must be present, valid, and different. No default or fallback key is
// used. Callers must fail startup when this returns an error.
func New(encryptionKeyB64, fingerprintKeyB64 string) (*Cipher, error) {
	encKey, err := decodeKey(encryptionKeyB64)
	if err != nil {
		return nil, err
	}
	fpKey, err := decodeKey(fingerprintKeyB64)
	if err != nil {
		return nil, err
	}
	if bytes.Equal(encKey, fpKey) {
		return nil, ErrKeysMustDiffer
	}

	block, err := aes.NewCipher(encKey)
	if err != nil {
		return nil, fmt.Errorf("nikcrypto: construct AES: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("nikcrypto: construct GCM: %w", err)
	}

	return &Cipher{aead: aead, fpKey: fpKey}, nil
}

func decodeKey(raw string) ([]byte, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, ErrMissingKey
	}
	key, err := base64.StdEncoding.DecodeString(trimmed)
	if err != nil {
		return nil, ErrInvalidKey
	}
	if len(key) != KeySize {
		return nil, ErrInvalidKey
	}
	if allBytesEqual(key) {
		return nil, ErrInvalidKey
	}
	return key, nil
}

func allBytesEqual(b []byte) bool {
	if len(b) == 0 {
		return true
	}
	first := b[0]
	for _, v := range b[1:] {
		if v != first {
			return false
		}
	}
	return true
}

// NormalizeNIK trims surrounding whitespace and requires exactly 16 ASCII
// digits. Separators are rejected; the client is responsible for stripping
// them at the input boundary.
func NormalizeNIK(raw string) (string, error) {
	nik := strings.TrimSpace(raw)
	if len(nik) != nikLength {
		return "", ErrInvalidNIK
	}
	for i := 0; i < len(nik); i++ {
		if nik[i] < '0' || nik[i] > '9' {
			return "", ErrInvalidNIK
		}
	}
	return nik, nil
}

// Last4 returns the last four digits of an already-normalized NIK.
func Last4(nik string) string {
	if len(nik) < 4 {
		return ""
	}
	return nik[len(nik)-4:]
}

// Fingerprint returns the lowercase hex HMAC-SHA256 of the normalized NIK.
func (c *Cipher) Fingerprint(nik string) string {
	mac := hmac.New(sha256.New, c.fpKey)
	mac.Write([]byte(nik))
	return hex.EncodeToString(mac.Sum(nil))
}

// EncryptNIK returns ciphertext and nonce for the normalized NIK.
func (c *Cipher) EncryptNIK(nik string) (ciphertext, nonce []byte, err error) {
	nonce = make([]byte, nonceSize)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, nil, fmt.Errorf("nikcrypto: generate nonce: %w", err)
	}
	ciphertext = c.aead.Seal(nil, nonce, []byte(nik), []byte(associatedData))
	return ciphertext, nonce, nil
}

// DecryptNIK recovers the plaintext NIK. It is used only by tests/administration
// paths that explicitly need the original value.
func (c *Cipher) DecryptNIK(ciphertext, nonce []byte) (string, error) {
	if len(nonce) != nonceSize || len(ciphertext) == 0 {
		return "", ErrInvalidCiphertext
	}
	plain, err := c.aead.Open(nil, nonce, ciphertext, []byte(associatedData))
	if err != nil {
		return "", ErrInvalidCiphertext
	}
	return string(plain), nil
}
