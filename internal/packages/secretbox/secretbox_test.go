package secretbox

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"
)

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("rand failed") }

func testKey() []byte {
	key := make([]byte, KeySize)
	for i := range key {
		key[i] = byte(i + 1)
	}
	return key
}

func TestSealOpenRoundTrip(t *testing.T) {
	key := testKey()
	aad := []byte("context")
	plaintext := []byte("secret payload")

	sealed, err := Seal(key, plaintext, aad)
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}
	if sealed[0] != formatVersion {
		t.Fatalf("version = %d, want %d", sealed[0], formatVersion)
	}
	if len(sealed) != headerSize+len(plaintext)+tagSize {
		t.Fatalf("sealed length = %d", len(sealed))
	}
	got, err := Open(key, sealed, aad)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if !bytes.Equal(got, plaintext) {
		t.Fatalf("plaintext = %q, want %q", got, plaintext)
	}

	// Empty plaintext and nil AAD work.
	empty, err := Seal(key, nil, nil)
	if err != nil {
		t.Fatalf("Seal empty: %v", err)
	}
	gotEmpty, err := Open(key, empty, nil)
	if err != nil {
		t.Fatalf("Open empty: %v", err)
	}
	if len(gotEmpty) != 0 {
		t.Fatalf("empty plaintext = %x, want empty", gotEmpty)
	}

	// Missing or different AAD is rejected.
	if _, err := Open(key, sealed, nil); !errors.Is(err, ErrAuthentication) {
		t.Fatalf("Open without aad error = %v", err)
	}
	if _, err := Open(key, sealed, []byte("other")); !errors.Is(err, ErrAuthentication) {
		t.Fatalf("Open wrong aad error = %v", err)
	}
}

func TestSealerWithInjectedRand(t *testing.T) {
	key := testKey()
	nonce := bytes.Repeat([]byte{0xAB}, nonceSize)
	s := &Sealer{Rand: bytes.NewReader(nonce)}
	sealed, err := s.Seal(key, []byte("data"), nil)
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}
	if !bytes.Equal(sealed[1:headerSize], nonce) {
		t.Fatalf("nonce = %x, want %x", sealed[1:headerSize], nonce)
	}
	got, err := s.Open(key, sealed, nil)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if string(got) != "data" {
		t.Fatalf("plaintext = %q", got)
	}

	// A nil Rand falls back to crypto/rand.
	fallback := &Sealer{}
	if _, err := fallback.Seal(key, []byte("x"), nil); err != nil {
		t.Fatalf("Seal with nil Rand: %v", err)
	}
	// Package-level Seal covers the nil receiver.
	if _, err := Seal(key, []byte("x"), nil); err != nil {
		t.Fatalf("Seal package: %v", err)
	}

	// Randomness errors are reported without key material.
	bad := &Sealer{Rand: errReader{}}
	_, err = bad.Seal(key, []byte("x"), nil)
	if err == nil || !strings.Contains(err.Error(), "rand failed") {
		t.Fatalf("Seal rand error = %v", err)
	}
	if strings.Contains(err.Error(), fmt.Sprintf("%x", key)) {
		t.Fatalf("error leaks key material: %v", err)
	}
}

func TestSealInvalidKey(t *testing.T) {
	for _, key := range [][]byte{nil, make([]byte, KeySize-1), make([]byte, KeySize+1)} {
		if _, err := Seal(key, []byte("x"), nil); !errors.Is(err, ErrInvalidKey) {
			t.Errorf("Seal key len %d error = %v", len(key), err)
		}
		if _, err := Open(key, make([]byte, minSealedSize), nil); !errors.Is(err, ErrInvalidKey) {
			t.Errorf("Open key len %d error = %v", len(key), err)
		}
	}
}

func TestOpenErrors(t *testing.T) {
	key := testKey()
	sealed, err := Seal(key, []byte("secret payload"), []byte("ctx"))
	if err != nil {
		t.Fatal(err)
	}

	// Truncated data.
	for _, n := range []int{0, 1, headerSize, minSealedSize - 1} {
		if _, err := Open(key, sealed[:n], []byte("ctx")); !errors.Is(err, ErrTruncated) {
			t.Errorf("truncated len %d error = %v", n, err)
		}
	}

	// Unknown version.
	unknown := append([]byte(nil), sealed...)
	unknown[0] = 2
	if _, err := Open(key, unknown, []byte("ctx")); !errors.Is(err, ErrInvalidVersion) {
		t.Errorf("unknown version error = %v", err)
	}

	// Wrong key.
	wrongKey := append([]byte(nil), key...)
	wrongKey[0] ^= 0xff
	if _, err := Open(wrongKey, sealed, []byte("ctx")); !errors.Is(err, ErrAuthentication) {
		t.Errorf("wrong key error = %v", err)
	}

	// Tampered nonce, ciphertext, and tag.
	for _, idx := range []int{1, headerSize, len(sealed) - 1} {
		tampered := append([]byte(nil), sealed...)
		tampered[idx] ^= 0x01
		if _, err := Open(key, tampered, []byte("ctx")); !errors.Is(err, ErrAuthentication) {
			t.Errorf("tampered byte %d error = %v", idx, err)
		}
	}

	// Error text never contains the key.
	_, err = Open(wrongKey, sealed, []byte("ctx"))
	if strings.Contains(err.Error(), fmt.Sprintf("%x", wrongKey)) {
		t.Fatalf("error leaks key material: %v", err)
	}
}
