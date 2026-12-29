// Package secretbox provides authenticated encryption with AES-256-GCM using
// a versioned binary envelope.
//
// Sealed data has the layout [version 1][12-byte nonce][ciphertext+tag].
// Errors never include key material.
package secretbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
)

const (
	// KeySize is the required key length in bytes for AES-256.
	KeySize = 32

	formatVersion = 1
	nonceSize     = 12
	tagSize       = 16
	headerSize    = 1 + nonceSize
	minSealedSize = headerSize + tagSize
)

var (
	// ErrInvalidKey reports a key whose length is not KeySize.
	ErrInvalidKey = errors.New("invalid key")
	// ErrInvalidVersion reports an unknown envelope version.
	ErrInvalidVersion = errors.New("unsupported sealed version")
	// ErrTruncated reports sealed data shorter than the minimum envelope.
	ErrTruncated = errors.New("sealed data is truncated")
	// ErrAuthentication reports failed decryption or authentication.
	ErrAuthentication = errors.New("authentication failed")
)

// Sealer seals and opens values. A nil Sealer, or one with a nil Rand, uses
// crypto/rand for nonce generation.
type Sealer struct {
	Rand io.Reader
}

func (s *Sealer) randomReader() io.Reader {
	if s != nil && s.Rand != nil {
		return s.Rand
	}
	return rand.Reader
}

func newGCM(key []byte) cipher.AEAD {
	// The key length is validated before this helper is called.
	block, _ := aes.NewCipher(key)
	gcm, _ := cipher.NewGCM(block)
	return gcm
}

// Seal encrypts plaintext and authenticates aad. It returns
// [version 1][12-byte nonce][ciphertext+tag].
func (s *Sealer) Seal(key, plaintext, aad []byte) ([]byte, error) {
	if len(key) != KeySize {
		return nil, fmt.Errorf("%w: length %d, want %d", ErrInvalidKey, len(key), KeySize)
	}
	gcm := newGCM(key)
	nonce := make([]byte, nonceSize)
	if _, err := io.ReadFull(s.randomReader(), nonce); err != nil {
		return nil, fmt.Errorf("generate nonce: %w", err)
	}
	out := make([]byte, headerSize, headerSize+len(plaintext)+tagSize)
	out[0] = formatVersion
	copy(out[1:], nonce)
	return gcm.Seal(out, nonce, plaintext, aad), nil
}

// Open authenticates and decrypts sealed data with key and aad.
func (s *Sealer) Open(key, sealed, aad []byte) ([]byte, error) {
	if len(key) != KeySize {
		return nil, fmt.Errorf("%w: length %d, want %d", ErrInvalidKey, len(key), KeySize)
	}
	if len(sealed) < minSealedSize {
		return nil, ErrTruncated
	}
	if sealed[0] != formatVersion {
		return nil, fmt.Errorf("%w: %d", ErrInvalidVersion, sealed[0])
	}
	gcm := newGCM(key)
	nonce := sealed[1:headerSize]
	plaintext, err := gcm.Open(nil, nonce, sealed[headerSize:], aad)
	if err != nil {
		return nil, ErrAuthentication
	}
	return plaintext, nil
}

// Seal encrypts plaintext with crypto/rand for the nonce.
func Seal(key, plaintext, aad []byte) ([]byte, error) {
	return (*Sealer)(nil).Seal(key, plaintext, aad)
}

// Open decrypts sealed data.
func Open(key, sealed, aad []byte) ([]byte, error) {
	return (*Sealer)(nil).Open(key, sealed, aad)
}
