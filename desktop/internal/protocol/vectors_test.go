package protocol

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// vectorsDir is the directory with the shared protocol test vectors. It is
// relative to the package directory and used by the Android tests as well.
const vectorsDir = "../../../testdata/protocol"

// vectorExpected is the expected result of a valid packet.
type vectorExpected struct {
	V        int    `json:"v"`
	UID      string `json:"uid"`
	Name     string `json:"name"`
	Level    int    `json:"level"`
	State    string `json:"state"`
	Seq      int    `json:"seq"`
	Interval int    `json:"interval"`
}

// validVector is one case of valid_packets.json.
type validVector struct {
	Name   string         `json:"name"`
	Input  string         `json:"input"`
	Expect vectorExpected `json:"expect"`
	Note   string         `json:"note"`
}

// validVectorFile is the content of valid_packets.json.
type validVectorFile struct {
	Description string        `json:"description"`
	Cases       []validVector `json:"cases"`
}

// generatorSpec describes a generated datagram.
type generatorSpec struct {
	Kind string `json:"kind"`
	Size int    `json:"size"`
}

// invalidVector is one case of invalid_packets.json.
type invalidVector struct {
	Name          string         `json:"name"`
	InputUTF8     *string        `json:"input_utf8"`
	InputHex      *string        `json:"input_hex"`
	InputGenerate *generatorSpec `json:"input_generate"`
	Reason        string         `json:"reason"`
	Note          string         `json:"note"`
}

// invalidVectorFile is the content of invalid_packets.json.
type invalidVectorFile struct {
	Description string          `json:"description"`
	Cases       []invalidVector `json:"cases"`
}

// loadValidVectors reads valid_packets.json.
func loadValidVectors(t *testing.T) validVectorFile {
	t.Helper()
	var file validVectorFile
	readVectorFile(t, "valid_packets.json", &file)
	if file.Description == "" {
		t.Fatalf("valid_packets.json: the description must not be empty")
	}
	return file
}

// loadInvalidVectors reads invalid_packets.json.
func loadInvalidVectors(t *testing.T) invalidVectorFile {
	t.Helper()
	var file invalidVectorFile
	readVectorFile(t, "invalid_packets.json", &file)
	if file.Description == "" {
		t.Fatalf("invalid_packets.json: the description must not be empty")
	}
	return file
}

// readVectorFile reads and decodes a vector file.
func readVectorFile(t *testing.T, name string, target any) {
	t.Helper()
	path := filepath.Join(vectorsDir, name)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("cannot read %s: %v", path, err)
	}
	if err := json.Unmarshal(data, target); err != nil {
		t.Fatalf("cannot decode %s: %v", path, err)
	}
}

// generateDatagram builds a datagram from a generator specification. The
// generator "oversized" returns exactly size bytes: the ASCII text {"pad":"
// followed by size-10 'a' characters and "}.
func generateDatagram(t *testing.T, spec generatorSpec) []byte {
	t.Helper()
	switch spec.Kind {
	case "oversized":
		const prefix = `{"pad":"`
		const suffix = `"}`
		if spec.Size < len(prefix)+len(suffix) {
			t.Fatalf("generator %q: size %d is too small", spec.Kind, spec.Size)
		}
		pad := make([]byte, spec.Size-len(prefix)-len(suffix))
		for i := range pad {
			pad[i] = 'a'
		}
		return append([]byte(prefix), append(pad, suffix...)...)
	default:
		t.Fatalf("unknown generator kind %q", spec.Kind)
		return nil
	}
}

// invalidDatagram returns the datagram of an invalid case.
func invalidDatagram(t *testing.T, vector invalidVector) []byte {
	t.Helper()
	given := 0
	if vector.InputUTF8 != nil {
		given++
	}
	if vector.InputHex != nil {
		given++
	}
	if vector.InputGenerate != nil {
		given++
	}
	if given != 1 {
		t.Fatalf("case %q: exactly one input must be given, got %d", vector.Name, given)
	}
	switch {
	case vector.InputUTF8 != nil:
		return []byte(*vector.InputUTF8)
	case vector.InputHex != nil:
		data, err := hex.DecodeString(*vector.InputHex)
		if err != nil {
			t.Fatalf("case %q: invalid input_hex: %v", vector.Name, err)
		}
		return data
	default:
		return generateDatagram(t, *vector.InputGenerate)
	}
}

// TestValidPacketVectors runs every case of valid_packets.json.
func TestValidPacketVectors(t *testing.T) {
	file := loadValidVectors(t)
	if len(file.Cases) == 0 {
		t.Fatal("valid_packets.json: no cases")
	}
	seen := make(map[string]bool, len(file.Cases))
	for _, vector := range file.Cases {
		t.Run(vector.Name, func(t *testing.T) {
			if vector.Name == "" {
				t.Fatal("the case name must not be empty")
			}
			if seen[vector.Name] {
				t.Fatalf("duplicate case name %q", vector.Name)
			}
			seen[vector.Name] = true

			datagram := []byte(vector.Input)
			kind, payload, err := Frame(datagram)
			if err != nil {
				t.Fatalf("Frame: %v", err)
			}
			if kind != Plaintext {
				t.Fatalf("kind = %v, want %v", kind, Plaintext)
			}
			msg, err := ParseMessage(payload)
			if err != nil {
				t.Fatalf("ParseMessage: %v", err)
			}
			want := Message{
				V:        vector.Expect.V,
				UID:      vector.Expect.UID,
				Name:     vector.Expect.Name,
				Level:    vector.Expect.Level,
				State:    State(vector.Expect.State),
				Seq:      vector.Expect.Seq,
				Interval: vector.Expect.Interval,
			}
			if msg != want {
				t.Errorf("message = %+v, want %+v", msg, want)
			}
		})
	}
	if len(seen) != len(file.Cases) {
		t.Fatalf("%d cases executed, want %d", len(seen), len(file.Cases))
	}
}

// TestInvalidPacketVectors runs every case of invalid_packets.json.
func TestInvalidPacketVectors(t *testing.T) {
	file := loadInvalidVectors(t)
	if len(file.Cases) == 0 {
		t.Fatal("invalid_packets.json: no cases")
	}
	seen := make(map[string]bool, len(file.Cases))
	for _, vector := range file.Cases {
		t.Run(vector.Name, func(t *testing.T) {
			if vector.Name == "" {
				t.Fatal("the case name must not be empty")
			}
			if seen[vector.Name] {
				t.Fatalf("duplicate case name %q", vector.Name)
			}
			seen[vector.Name] = true

			datagram := invalidDatagram(t, vector)
			kind, payload, err := Frame(datagram)
			if err != nil {
				reason, ok := ReasonOf(err)
				if !ok {
					t.Fatalf("error %v is not a *DropError", err)
				}
				if string(reason) != vector.Reason {
					t.Fatalf("drop reason = %q, want %q", reason, vector.Reason)
				}
				return
			}
			if kind != Plaintext {
				t.Fatalf("kind = %v, want %v", kind, Plaintext)
			}
			if _, err := ParseMessage(payload); err != nil {
				reason, ok := ReasonOf(err)
				if !ok {
					t.Fatalf("error %v is not a *DropError", err)
				}
				if string(reason) != vector.Reason {
					t.Fatalf("drop reason = %q, want %q", reason, vector.Reason)
				}
				return
			}
			t.Fatalf("the datagram was accepted, want the drop reason %q", vector.Reason)
		})
	}
	if len(seen) != len(file.Cases) {
		t.Fatalf("%d cases executed, want %d", len(seen), len(file.Cases))
	}
}

// TestVectorFilesAreNotEmpty makes sure the shared vectors exist and are not
// accidentally emptied.
func TestVectorFilesAreNotEmpty(t *testing.T) {
	for _, name := range []string{"valid_packets.json", "invalid_packets.json"} {
		path := filepath.Join(vectorsDir, name)
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("cannot stat %s: %v", path, err)
		}
		if info.Size() == 0 {
			t.Fatalf("%s is empty", path)
		}
	}
}
