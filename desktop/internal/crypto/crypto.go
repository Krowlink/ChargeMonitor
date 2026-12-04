// Package crypto implements the optional sealed-box encryption of the
// protocol (see docs/protocol.md §6).
//
// The algorithm is libsodium's crypto_box_seal: X25519 + XSalsa20-Poly1305
// with an ephemeral sender key. Go implementation: golang.org/x/crypto/nacl/box
// SealAnonymous / OpenAnonymous.
//
// Datagram framing (docs/protocol.md §2): a sealed datagram is the byte 0x01
// followed by the sealed box output (32-byte ephemeral public key +
// ciphertext + 16-byte tag). The functions in this package work on the
// sealed box output only, without the 0x01 prefix.
package crypto

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/curve25519"
	"golang.org/x/crypto/nacl/box"
)

// KeySize is the size of an X25519 public or private key in bytes.
const KeySize = 32

// FingerprintGroups is the number of hex groups of the fingerprint.
const FingerprintGroups = 3

// ErrInvalidKeyLength is returned when a key does not decode to exactly
// KeySize bytes.
var ErrInvalidKeyLength = errors.New("crypto: the key must decode to exactly 32 bytes")

// GenerateKeyPair creates a new X25519 key pair. The public key is the key
// that is copied to the phones; the private key stays on the PC.
func GenerateKeyPair() (pub, priv [32]byte, err error) {
	public, private, err := box.GenerateKey(rand.Reader)
	if err != nil {
		return pub, priv, fmt.Errorf("crypto: cannot generate a key pair: %w", err)
	}
	copy(pub[:], public[:])
	copy(priv[:], private[:])
	return pub, priv, nil
}

// PublicFromPrivate derives the public key of a private key.
func PublicFromPrivate(priv [32]byte) (pub [32]byte) {
	derived, err := curve25519.X25519(priv[:], curve25519.Basepoint)
	if err != nil {
		// X25519 only fails for a low-order public point, which never
		// happens with the base point.
		return pub
	}
	copy(pub[:], derived)
	return pub
}

// EncodeKey encodes a key as standard base64 (32 bytes -> 44 characters).
func EncodeKey(k [32]byte) string {
	return base64.StdEncoding.EncodeToString(k[:])
}

// ParsePublicKey decodes a standard base64 public key. The decoded key must
// be exactly 32 bytes long.
func ParsePublicKey(s string) ([32]byte, error) {
	var key [32]byte
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(s))
	if err != nil {
		return key, fmt.Errorf("crypto: invalid base64 public key: %w", err)
	}
	if len(raw) != KeySize {
		return key, ErrInvalidKeyLength
	}
	copy(key[:], raw)
	return key, nil
}

// Fingerprint returns the fingerprint of a public key: the first 6 bytes of
// its SHA-256 digest in uppercase hex, in groups of 4 (A1B2-C3D4-E5F6).
func Fingerprint(pub [32]byte) string {
	digest := sha256.Sum256(pub[:])
	hexed := strings.ToUpper(hex.EncodeToString(digest[:6]))
	var groups []string
	for i := 0; i < len(hexed); i += 4 {
		groups = append(groups, hexed[i:i+4])
	}
	return strings.Join(groups, "-")
}

// Seal encrypts a message for the given public key and returns the sealed
// box output (without the 0x01 datagram prefix).
func Seal(pub [32]byte, msg []byte) ([]byte, error) {
	var publicKey [32]byte
	copy(publicKey[:], pub[:])
	sealed, err := box.SealAnonymous(nil, msg, &publicKey, rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("crypto: cannot seal the message: %w", err)
	}
	return sealed, nil
}

// OpenSealed decrypts a sealed box output (without the 0x01 datagram prefix)
// with the PC key pair.
func OpenSealed(pub, priv [32]byte, sealed []byte) ([]byte, error) {
	var publicKey, privateKey [32]byte
	copy(publicKey[:], pub[:])
	copy(privateKey[:], priv[:])
	plain, ok := box.OpenAnonymous(nil, sealed, &publicKey, &privateKey)
	if !ok {
		return nil, errors.New("crypto: cannot open the sealed box")
	}
	return plain, nil
}
