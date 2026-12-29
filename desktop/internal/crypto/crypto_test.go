package crypto

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/krowlink/chargemonitor/desktop/internal/protocol"
)

// vectorsDir is the directory with the shared protocol test vectors. It is
// relative to the package directory and used by the Android tests as well.
const vectorsDir = "../../../testdata/protocol"

// vectorPrivateKey is the fixed private key of the shared sealed box vector,
// standard base64 as in protocol.md §8. The public key is derived from it with
// X25519.
const vectorPrivateKey = "AQIDBAUGBwgJCgsMDQ4PEBESExQVFhcYGRobHB0eHyA="

// vectorPlaintext is the plaintext message of the shared sealed box vector.
// It is a valid protocol v1 packet (docs/protocol.md §3).
const vectorPlaintext = `{"v":1,"uid":"3f2c9a1e-7b44-4c1d-9a5e-0d2b6c8e1f10","name":"Pixel 7","level":73,"state":"charging","seq":1042,"interval":300}`

// vectorDescription is the description of the shared sealed box vector. It
// documents how the vector was generated and that Go and Android must both
// decrypt it. The committed file must carry exactly this description.
const vectorDescription = "Shared cross-platform sealed box test vector. A fixed X25519 key pair and one libsodium crypto_box_seal output of a valid protocol v1 packet. " +
	"Generation procedure: (1) take the fixed 32-byte private key below (standard base64) and derive its public key with X25519 (curve25519.X25519 with the standard base point), " +
	"(2) seal the UTF-8 JSON plaintext below for that public key with crypto_box_seal (Go: golang.org/x/crypto/nacl/box SealAnonymous; Android: Lazysodium cryptoBoxSeal), " +
	"which produces the 32-byte ephemeral public key, the ciphertext and the 16-byte Poly1305 tag, " +
	"(3) base64-encode the sealed box output without the 0x01 datagram prefix into ciphertext, " +
	"(4) prefix the sealed box output with the byte 0x01 (the sealed box framing byte of protocol.md §2) and base64-encode it into datagram, " +
	"(5) compute the fingerprint as the first 6 bytes of SHA-256 over the raw 32-byte public key in uppercase hex in groups of 4. " +
	"The Go test that reproduces this is TestRegenerateVector in desktop/internal/crypto: run GENERATE_VECTOR=1 go test ./internal/crypto -run TestRegenerateVector -v and use the printed JSON. " +
	"The ciphertext is not deterministic (the sealed box uses a random ephemeral key), so the committed values below are authoritative. " +
	"Both the Go and the Android tests must decrypt the datagram to exactly the plaintext below and must report the same fingerprint."

// vectorFile is the content of sealed_box_vector.json.
type vectorFile struct {
	Description string `json:"description"`
	PublicKey   string `json:"public_key"`
	PrivateKey  string `json:"private_key"`
	Plaintext   string `json:"plaintext"`
	Ciphertext  string `json:"ciphertext"`
	Datagram    string `json:"datagram"`
	Fingerprint string `json:"fingerprint"`
}

// loadVector reads sealed_box_vector.json.
func loadVector(t *testing.T) vectorFile {
	t.Helper()
	path := filepath.Join(vectorsDir, "sealed_box_vector.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("cannot read %s: %v", path, err)
	}
	var file vectorFile
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatalf("cannot decode %s: %v", path, err)
	}
	if file.Description == "" {
		t.Fatalf("sealed_box_vector.json: the description must not be empty")
	}
	if file.Description != vectorDescription {
		t.Error("sealed_box_vector.json: the description does not match the documented generation procedure")
	}
	return file
}

// TestSealOpenRoundTrip seals a message and opens it again.
func TestSealOpenRoundTrip(t *testing.T) {
	pub, priv, err := GenerateKeyPair()
	if err != nil {
		t.Fatalf("GenerateKeyPair: %v", err)
	}
	if got := PublicFromPrivate(priv); got != pub {
		t.Fatalf("PublicFromPrivate(priv) = %x, want %x", got, pub)
	}

	msg := []byte(vectorPlaintext)
	sealed, err := Seal(pub, msg)
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}
	if len(sealed) != len(msg)+48 {
		t.Fatalf("len(sealed) = %d, want %d", len(sealed), len(msg)+48)
	}

	plain, err := OpenSealed(pub, priv, sealed)
	if err != nil {
		t.Fatalf("OpenSealed: %v", err)
	}
	if !bytes.Equal(plain, msg) {
		t.Fatalf("plain = %q, want %q", plain, msg)
	}
}

// TestOpenSealedWrongKey checks that a sealed box cannot be opened with a
// different key pair.
func TestOpenSealedWrongKey(t *testing.T) {
	pub, _, err := GenerateKeyPair()
	if err != nil {
		t.Fatalf("GenerateKeyPair: %v", err)
	}
	_, wrongPriv, err := GenerateKeyPair()
	if err != nil {
		t.Fatalf("GenerateKeyPair: %v", err)
	}

	sealed, err := Seal(pub, []byte(vectorPlaintext))
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}
	if _, err := OpenSealed(pub, wrongPriv, sealed); err == nil {
		t.Fatal("OpenSealed with a wrong private key succeeded, want an error")
	}
}

// TestOpenSealedTampered checks that a modified ciphertext is rejected.
func TestOpenSealedTampered(t *testing.T) {
	pub, priv, err := GenerateKeyPair()
	if err != nil {
		t.Fatalf("GenerateKeyPair: %v", err)
	}
	sealed, err := Seal(pub, []byte(vectorPlaintext))
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}

	tampered := bytes.Clone(sealed)
	tampered[len(tampered)-1] ^= 0x01
	if _, err := OpenSealed(pub, priv, tampered); err == nil {
		t.Fatal("OpenSealed with a tampered ciphertext succeeded, want an error")
	}
}

// TestOpenSealedTruncated checks that a truncated ciphertext is rejected.
func TestOpenSealedTruncated(t *testing.T) {
	pub, priv, err := GenerateKeyPair()
	if err != nil {
		t.Fatalf("GenerateKeyPair: %v", err)
	}
	sealed, err := Seal(pub, []byte(vectorPlaintext))
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}
	for _, cut := range []int{0, 1, 31, 32, 47, len(sealed) - 1} {
		if _, err := OpenSealed(pub, priv, sealed[:cut]); err == nil {
			t.Fatalf("OpenSealed with %d bytes succeeded, want an error", cut)
		}
	}
}

// TestFingerprintFormat checks the fingerprint format A1B2-C3D4-E5F6.
func TestFingerprintFormat(t *testing.T) {
	pub, _, err := GenerateKeyPair()
	if err != nil {
		t.Fatalf("GenerateKeyPair: %v", err)
	}
	fingerprint := Fingerprint(pub)
	parts := strings.Split(fingerprint, "-")
	if len(parts) != FingerprintGroups {
		t.Fatalf("fingerprint %q has %d groups, want %d", fingerprint, len(parts), FingerprintGroups)
	}
	for _, part := range parts {
		if len(part) != 4 {
			t.Fatalf("group %q of %q is not 4 characters long", part, fingerprint)
		}
		for _, r := range part {
			if !strings.ContainsRune("0123456789ABCDEF", r) {
				t.Fatalf("fingerprint %q contains the non-uppercase-hex character %q", fingerprint, r)
			}
		}
	}
	if len(fingerprint) != 14 {
		t.Fatalf("fingerprint %q has %d characters, want 14", fingerprint, len(fingerprint))
	}
}

// TestParsePublicKey checks the accepted and rejected public key forms.
func TestParsePublicKey(t *testing.T) {
	pub, _, err := GenerateKeyPair()
	if err != nil {
		t.Fatalf("GenerateKeyPair: %v", err)
	}
	encoded := EncodeKey(pub)
	if len(encoded) != 44 {
		t.Fatalf("EncodeKey produced %d characters, want 44", len(encoded))
	}
	parsed, err := ParsePublicKey(encoded)
	if err != nil {
		t.Fatalf("ParsePublicKey: %v", err)
	}
	if parsed != pub {
		t.Fatalf("ParsePublicKey = %x, want %x", parsed, pub)
	}

	bad := []struct {
		name string
		key  string
	}{
		{"not base64", "not base64!!"},
		{"empty", ""},
		{"too short", base64.StdEncoding.EncodeToString(pub[:31])},
		{"too long", base64.StdEncoding.EncodeToString(append(append([]byte{}, pub[:]...), pub[0]))},
		{"base64url without padding", base64.RawURLEncoding.EncodeToString(pub[:])},
	}
	for _, tc := range bad {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParsePublicKey(tc.key); err == nil {
				t.Fatalf("ParsePublicKey(%q) succeeded, want an error", tc.key)
			}
		})
	}
}

// TestSealedBoxVector decrypts the shared vector and checks the fingerprint.
// The same vector must be decrypted by the Android tests.
func TestSealedBoxVector(t *testing.T) {
	file := loadVector(t)

	pub, err := ParsePublicKey(file.PublicKey)
	if err != nil {
		t.Fatalf("the public key of the vector is invalid: %v", err)
	}
	privBytes, err := base64.StdEncoding.DecodeString(file.PrivateKey)
	if err != nil {
		t.Fatalf("the private key of the vector is not valid base64: %v", err)
	}
	var priv [32]byte
	if len(privBytes) != len(priv) {
		t.Fatalf("the private key of the vector has %d bytes, want 32", len(privBytes))
	}
	copy(priv[:], privBytes)

	if got := PublicFromPrivate(priv); got != pub {
		t.Fatalf("the vector public key %x does not match the private key %x", pub, got)
	}
	if got := Fingerprint(pub); got != file.Fingerprint {
		t.Fatalf("fingerprint = %q, want %q", got, file.Fingerprint)
	}

	sealed, err := base64.StdEncoding.DecodeString(file.Ciphertext)
	if err != nil {
		t.Fatalf("the ciphertext of the vector is not valid base64: %v", err)
	}
	plain, err := OpenSealed(pub, priv, sealed)
	if err != nil {
		t.Fatalf("OpenSealed: %v", err)
	}
	if string(plain) != file.Plaintext {
		t.Fatalf("plain = %q, want %q", plain, file.Plaintext)
	}

	// The full datagram is the 0x01 prefix followed by the sealed box.
	datagram, err := base64.StdEncoding.DecodeString(file.Datagram)
	if err != nil {
		t.Fatalf("the datagram of the vector is not valid base64: %v", err)
	}
	if len(datagram) != len(sealed)+1 {
		t.Fatalf("the datagram has %d bytes, want %d", len(datagram), len(sealed)+1)
	}
	if datagram[0] != 0x01 {
		t.Fatalf("the first byte of the datagram is 0x%02x, want 0x01", datagram[0])
	}
	if !bytes.Equal(datagram[1:], sealed) {
		t.Fatal("the datagram does not contain the ciphertext of the vector")
	}
	plain, err = OpenSealed(pub, priv, datagram[1:])
	if err != nil {
		t.Fatalf("OpenSealed of the datagram: %v", err)
	}
	if string(plain) != file.Plaintext {
		t.Fatalf("plain = %q, want %q", plain, file.Plaintext)
	}
}

// TestVectorPlaintextIsValidPacket checks that the plaintext of the shared
// vector is a valid protocol v1 packet.
func TestVectorPlaintextIsValidPacket(t *testing.T) {
	msg, err := protocol.ParseMessage([]byte(vectorPlaintext))
	if err != nil {
		t.Fatalf("the plaintext of the vector is not a valid packet: %v", err)
	}
	if msg.V != protocol.Version {
		t.Fatalf("the version of the vector packet is %d, want %d", msg.V, protocol.Version)
	}
}

// TestRegenerateVector prints a fresh sealed box vector.
//
// The test is skipped unless the environment variable GENERATE_VECTOR=1 is
// set. With it, run:
//
//	GENERATE_VECTOR=1 go test ./internal/crypto -run TestRegenerateVector -v
//
// The output is the content of testdata/protocol/sealed_box_vector.json.
// The ciphertext is not deterministic (the sealed box uses a random ephemeral
// key), so only the committed vector is authoritative; running this test does
// not change the committed file.
func TestRegenerateVector(t *testing.T) {
	if os.Getenv("GENERATE_VECTOR") != "1" {
		t.Skip("set GENERATE_VECTOR=1 to regenerate the vector")
	}

	privBytes, err := base64.StdEncoding.DecodeString(vectorPrivateKey)
	if err != nil {
		t.Fatalf("the fixed private key is not valid base64: %v", err)
	}
	var priv [32]byte
	copy(priv[:], privBytes)
	pub := PublicFromPrivate(priv)

	sealed, err := Seal(pub, []byte(vectorPlaintext))
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}
	datagram := append([]byte{0x01}, sealed...)

	file := vectorFile{
		Description: vectorDescription,
		PublicKey:   EncodeKey(pub),
		PrivateKey:  vectorPrivateKey,
		Plaintext:   vectorPlaintext,
		Ciphertext:  base64.StdEncoding.EncodeToString(sealed),
		Datagram:    base64.StdEncoding.EncodeToString(datagram),
		Fingerprint: Fingerprint(pub),
	}
	data, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		t.Fatalf("cannot encode the vector: %v", err)
	}
	t.Logf("\n%s\n", data)
}
