package protocol

import (
	"encoding/json"
	"strings"
	"testing"
)

// validPacket is a valid plaintext payload used as a base for the tests.
const validPacket = `{"v":1,"uid":"3f2c9a1e-7b44-4c1d-9a5e-0d2b6c8e1f10","name":"Pixel 7","level":73,"state":"charging","seq":1042,"interval":300}`

// packetWithField returns the base packet with one field replaced by the raw
// JSON value.
func packetWithField(t *testing.T, key string, value string) []byte {
	t.Helper()
	fields := decodeBase(t)
	fields[key] = json.RawMessage(value)
	return encodeFields(t, fields)
}

// packetWithout returns the base packet without the given field.
func packetWithout(t *testing.T, key string) []byte {
	t.Helper()
	fields := decodeBase(t)
	delete(fields, key)
	return encodeFields(t, fields)
}

// decodeBase decodes the base packet into its raw fields.
func decodeBase(t *testing.T) map[string]json.RawMessage {
	t.Helper()
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(validPacket), &fields); err != nil {
		t.Fatalf("cannot decode the base packet: %v", err)
	}
	return fields
}

// encodeFields encodes raw fields back into a JSON object.
func encodeFields(t *testing.T, fields map[string]json.RawMessage) []byte {
	t.Helper()
	out, err := json.Marshal(fields)
	if err != nil {
		t.Fatalf("cannot encode the test packet: %v", err)
	}
	return out
}

// dropReasonOf returns the drop reason of err, failing the test when err is
// not a *DropError.
func dropReasonOf(t *testing.T, err error) DropReason {
	t.Helper()
	reason, ok := ReasonOf(err)
	if !ok {
		t.Fatalf("error %v is not a *DropError", err)
	}
	return reason
}

func TestFramePlaintext(t *testing.T) {
	data := []byte(validPacket)
	kind, payload, err := Frame(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if kind != Plaintext {
		t.Errorf("kind = %v, want plaintext", kind)
	}
	if string(payload) != string(data) {
		t.Errorf("payload = %q, want the whole datagram", payload)
	}
}

func TestFrameSealed(t *testing.T) {
	data := append([]byte{0x01}, []byte("ciphertext")...)
	kind, payload, err := Frame(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if kind != Sealed {
		t.Errorf("kind = %v, want sealed", kind)
	}
	if string(payload) != "ciphertext" {
		t.Errorf("payload = %q, want the datagram without the first byte", payload)
	}
}

func TestFrameTooLarge(t *testing.T) {
	data := make([]byte, MaxDatagramBytes+1)
	data[0] = '{'
	_, _, err := Frame(data)
	if err == nil {
		t.Fatal("expected an error")
	}
	if reason := dropReasonOf(t, err); reason != DropTooLarge {
		t.Errorf("reason = %q, want %q", reason, DropTooLarge)
	}
}

func TestFrameBadFormat(t *testing.T) {
	cases := map[string][]byte{
		"empty":               {},
		"unknown byte":        {0x02, 0x03},
		"sealed without body": {0x01},
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			_, _, err := Frame(data)
			if err == nil {
				t.Fatal("expected an error")
			}
			if reason := dropReasonOf(t, err); reason != DropBadFormat {
				t.Errorf("reason = %q, want %q", reason, DropBadFormat)
			}
		})
	}
}

func TestParseMessageHappyPath(t *testing.T) {
	msg, err := ParseMessage([]byte(validPacket))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := Message{
		V:        1,
		UID:      "3f2c9a1e-7b44-4c1d-9a5e-0d2b6c8e1f10",
		Name:     "Pixel 7",
		Level:    73,
		State:    StateCharging,
		Seq:      1042,
		Interval: 300,
	}
	if msg != want {
		t.Errorf("message = %+v, want %+v", msg, want)
	}
}

func TestParseMessageStates(t *testing.T) {
	for _, state := range []State{StateCharging, StateFull, StateNotCharging, StateDischarging} {
		packet := packetWithField(t, "state", `"`+string(state)+`"`)
		msg, err := ParseMessage(packet)
		if err != nil {
			t.Fatalf("state %q: unexpected error: %v", state, err)
		}
		if msg.State != state {
			t.Errorf("state = %q, want %q", msg.State, state)
		}
	}
}

func TestParseMessageIgnoresUnknownFields(t *testing.T) {
	packet := strings.TrimSuffix(validPacket, "}") + `,"extra":{"a":1}}`
	msg, err := ParseMessage([]byte(packet))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if msg.Name != "Pixel 7" {
		t.Errorf("name = %q, want %q", msg.Name, "Pixel 7")
	}
}

func TestParseMessageTrimsName(t *testing.T) {
	packet := packetWithField(t, "name", `"  Pixel 7  "`)
	msg, err := ParseMessage(packet)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if msg.Name != "Pixel 7" {
		t.Errorf("name = %q, want %q", msg.Name, "Pixel 7")
	}
}

func TestParseMessageBadJSON(t *testing.T) {
	cases := map[string]string{
		"broken":   `{"v":1,`,
		"trailing": validPacket + " trailing",
		"empty":    "",
	}
	for name, payload := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := ParseMessage([]byte(payload))
			if err == nil {
				t.Fatal("expected an error")
			}
			if reason := dropReasonOf(t, err); reason != DropBadJSON {
				t.Errorf("reason = %q, want %q", reason, DropBadJSON)
			}
		})
	}
}

func TestParseMessageTopLevelNotAnObject(t *testing.T) {
	for _, payload := range []string{`[1,2,3]`, `"text"`, `42`, `null`, `true`} {
		_, err := ParseMessage([]byte(payload))
		if err == nil {
			t.Fatalf("payload %q: expected an error", payload)
		}
		if reason := dropReasonOf(t, err); reason != DropBadField {
			t.Errorf("payload %q: reason = %q, want %q", payload, reason, DropBadField)
		}
	}
}

func TestParseMessageBadField(t *testing.T) {
	cases := map[string][]byte{
		"missing v":        packetWithout(t, "v"),
		"missing uid":      packetWithout(t, "uid"),
		"missing name":     packetWithout(t, "name"),
		"missing level":    packetWithout(t, "level"),
		"missing state":    packetWithout(t, "state"),
		"missing seq":      packetWithout(t, "seq"),
		"missing interval": packetWithout(t, "interval"),
		"v as string":      packetWithField(t, "v", `"1"`),
		"v unsupported":    packetWithField(t, "v", `2`),
		"level as float":   packetWithField(t, "level", `73.0`),
		"level exponent":   packetWithField(t, "level", `7e1`),
		"level as string":  packetWithField(t, "level", `"73"`),
		"level too big":    packetWithField(t, "level", `101`),
		"level negative":   packetWithField(t, "level", `-1`),
		"seq negative":     packetWithField(t, "seq", `-1`),
		"state unknown":    packetWithField(t, "state", `"unknown"`),
		"state uppercase":  packetWithField(t, "state", `"Charging"`),
		"name empty":       packetWithField(t, "name", `""`),
		"name too long":    packetWithField(t, "name", `"`+strings.Repeat("x", MaxNameChars+1)+`"`),
		"name control":     packetWithField(t, "name", "\"Pixel\\u0007\""),
		"uid uppercase":    packetWithField(t, "uid", `"3F2C9A1E-7B44-4C1D-9A5E-0D2B6C8E1F10"`),
		"uid short":        packetWithField(t, "uid", `"3f2c9a1e-7b44-4c1d-9a5e-0d2b6c8e1f1"`),
		"uid no dashes":    packetWithField(t, "uid", `"3f2c9a1e7b444c1d9a5e0d2b6c8e1f10"`),
	}
	for name, payload := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := ParseMessage(payload)
			if err == nil {
				t.Fatal("expected an error")
			}
			if reason := dropReasonOf(t, err); reason != DropBadField {
				t.Errorf("reason = %q, want %q", reason, DropBadField)
			}
		})
	}
}

func TestClampInterval(t *testing.T) {
	cases := []struct {
		in   int
		want int
	}{
		{-1, 10},
		{0, 10},
		{9, 10},
		{10, 10},
		{300, 300},
		{3600, 3600},
		{3601, 3600},
	}
	for _, c := range cases {
		if got := ClampInterval(c.in); got != c.want {
			t.Errorf("ClampInterval(%d) = %d, want %d", c.in, got, c.want)
		}
	}
}
