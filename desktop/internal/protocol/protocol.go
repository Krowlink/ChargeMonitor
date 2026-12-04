// Package protocol implements the ChargeMonitor wire protocol version 1:
// datagram framing, strict message parsing and the drop reasons used by the
// PC receiver.
//
// See docs/protocol.md for the normative description of the format.
package protocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Protocol constants (docs/architecture.md §4).
const (
	// Version is the message schema version.
	Version = 1
	// MaxDatagramBytes is the largest accepted UDP datagram size.
	MaxDatagramBytes = 1024
	// MaxNameChars is the maximum length of a device name in Unicode characters.
	MaxNameChars = 32
	// MinIntervalSeconds is the lower bound of the clamped heartbeat interval.
	MinIntervalSeconds = 10
	// MaxIntervalSeconds is the upper bound of the clamped heartbeat interval.
	MaxIntervalSeconds = 3600
)

// sealedBoxPrefix is the first byte of a datagram carrying a sealed box.
const sealedBoxPrefix = 0x01

// Kind describes the framing of a datagram.
type Kind int

const (
	// KindUnknown is returned together with an error.
	KindUnknown Kind = iota
	// Plaintext is a UTF-8 JSON object, the payload is the whole datagram.
	Plaintext
	// Sealed is a libsodium sealed box, the payload is datagram[1:].
	Sealed
)

// String returns the lowercase name of the kind.
func (k Kind) String() string {
	switch k {
	case Plaintext:
		return "plaintext"
	case Sealed:
		return "sealed"
	default:
		return "unknown"
	}
}

// State is the power situation of a device (docs/protocol.md §3.1).
// It is never derived from the battery level.
type State string

// The four valid state values.
const (
	StateCharging    State = "charging"
	StateFull        State = "full"
	StateNotCharging State = "not_charging"
	StateDischarging State = "discharging"
)

// Message is a parsed status message (docs/protocol.md §3).
type Message struct {
	// V is the schema version, always Version for accepted messages.
	V int
	// UID is the canonical lowercase UUID of the device.
	UID string
	// Name is the trimmed device name.
	Name string
	// Level is the battery level in percent, 0..100.
	Level int
	// State is the charging state.
	State State
	// Seq is the sender's diagnostic packet counter.
	Seq int
	// Interval is the heartbeat interval in seconds as sent by the sender.
	// Use ClampInterval to get the value to store (docs/protocol.md §5.1).
	Interval int
}

// DropReason identifies why a datagram was dropped (docs/protocol.md §5.2).
type DropReason string

// The eight drop reasons of the protocol.
const (
	DropRateLimited       DropReason = "rate_limited"
	DropTooLarge          DropReason = "too_large"
	DropBadFormat         DropReason = "bad_format"
	DropPlaintextRejected DropReason = "plaintext_rejected"
	DropDecryptFailed     DropReason = "decrypt_failed"
	DropBadJSON           DropReason = "bad_json"
	DropBadField          DropReason = "bad_field"
	DropRegistryFull      DropReason = "registry_full"
)

// DropError is the error returned for a dropped datagram. It always carries
// the drop reason that the receiver counts.
type DropError struct {
	// Reason is the counter to increment.
	Reason DropReason
	// Detail is an optional human-readable explanation.
	Detail string
}

// Error implements the error interface.
func (e *DropError) Error() string {
	if e.Detail == "" {
		return string(e.Reason)
	}
	return string(e.Reason) + ": " + e.Detail
}

// ReasonOf returns the drop reason of err, if err is a *DropError.
func ReasonOf(err error) (DropReason, bool) {
	var de *DropError
	if errors.As(err, &de) {
		return de.Reason, true
	}
	return "", false
}

// drop builds a *DropError.
func drop(reason DropReason, detail string) error {
	return &DropError{Reason: reason, Detail: detail}
}

// Frame determines the format of a received datagram and returns the payload
// to parse. For a plaintext datagram the payload is the whole datagram, for a
// sealed box it is the datagram without the leading 0x01 byte.
//
// A datagram larger than MaxDatagramBytes is dropped with too_large. An empty
// datagram or an unknown first byte is dropped with bad_format.
func Frame(data []byte) (Kind, []byte, error) {
	if len(data) > MaxDatagramBytes {
		return KindUnknown, nil, drop(DropTooLarge, "datagram exceeds "+strconv.Itoa(MaxDatagramBytes)+" bytes")
	}
	if len(data) == 0 {
		return KindUnknown, nil, drop(DropBadFormat, "empty datagram")
	}
	switch data[0] {
	case '{':
		return Plaintext, data, nil
	case sealedBoxPrefix:
		if len(data) == 1 {
			return KindUnknown, nil, drop(DropBadFormat, "sealed box without payload")
		}
		return Sealed, data[1:], nil
	default:
		return KindUnknown, nil, drop(DropBadFormat, "unknown first byte")
	}
}

// ParseMessage parses and validates the JSON payload of a status message.
//
// Parsing is strict (docs/protocol.md §3.2): the payload must be a single
// JSON object with exactly the documented field types, unknown fields are
// ignored. Invalid JSON yields bad_json, every other violation yields
// bad_field.
func ParseMessage(payload []byte) (Message, error) {
	fields, err := decodeObject(payload)
	if err != nil {
		return Message{}, err
	}

	var msg Message

	// v
	raw, err := requiredField(fields, "v")
	if err != nil {
		return Message{}, err
	}
	v, ok := parseInt(raw)
	if !ok {
		return Message{}, drop(DropBadField, "v must be an integer")
	}
	if v != Version {
		return Message{}, drop(DropBadField, "unsupported version")
	}
	msg.V = v

	// uid
	raw, err = requiredField(fields, "uid")
	if err != nil {
		return Message{}, err
	}
	uid, ok := parseString(raw)
	if !ok {
		return Message{}, drop(DropBadField, "uid must be a string")
	}
	if !validUID(uid) {
		return Message{}, drop(DropBadField, "uid must be a canonical lowercase UUID")
	}
	msg.UID = uid

	// name
	raw, err = requiredField(fields, "name")
	if err != nil {
		return Message{}, err
	}
	name, ok := parseString(raw)
	if !ok {
		return Message{}, drop(DropBadField, "name must be a string")
	}
	clean, ok := cleanName(name)
	if !ok {
		return Message{}, drop(DropBadField, "name must be 1..32 characters without control characters")
	}
	msg.Name = clean

	// level
	raw, err = requiredField(fields, "level")
	if err != nil {
		return Message{}, err
	}
	level, ok := parseInt(raw)
	if !ok {
		return Message{}, drop(DropBadField, "level must be an integer")
	}
	if level < 0 || level > 100 {
		return Message{}, drop(DropBadField, "level out of range")
	}
	msg.Level = level

	// state
	raw, err = requiredField(fields, "state")
	if err != nil {
		return Message{}, err
	}
	state, ok := parseString(raw)
	if !ok {
		return Message{}, drop(DropBadField, "state must be a string")
	}
	if !validState(state) {
		return Message{}, drop(DropBadField, "unknown state")
	}
	msg.State = State(state)

	// seq
	raw, err = requiredField(fields, "seq")
	if err != nil {
		return Message{}, err
	}
	seq, ok := parseInt(raw)
	if !ok {
		return Message{}, drop(DropBadField, "seq must be an integer")
	}
	if seq < 0 {
		return Message{}, drop(DropBadField, "seq must not be negative")
	}
	msg.Seq = seq

	// interval
	raw, err = requiredField(fields, "interval")
	if err != nil {
		return Message{}, err
	}
	interval, ok := parseInt(raw)
	if !ok {
		return Message{}, drop(DropBadField, "interval must be an integer")
	}
	msg.Interval = interval

	return msg, nil
}

// ClampInterval clamps a heartbeat interval to the allowed range 10..3600
// seconds (docs/architecture.md §4).
func ClampInterval(seconds int) int {
	if seconds < MinIntervalSeconds {
		return MinIntervalSeconds
	}
	if seconds > MaxIntervalSeconds {
		return MaxIntervalSeconds
	}
	return seconds
}

// decodeObject decodes the payload into a map of raw fields. Invalid JSON and
// trailing data yield bad_json, a top-level value that is not an object yields
// bad_field.
func decodeObject(payload []byte) (map[string]json.RawMessage, error) {
	dec := json.NewDecoder(bytes.NewReader(payload))
	var fields map[string]json.RawMessage
	if err := dec.Decode(&fields); err != nil {
		if isSyntaxError(err) {
			return nil, drop(DropBadJSON, err.Error())
		}
		return nil, drop(DropBadField, "top level value is not a JSON object")
	}
	// Anything after the top-level object makes the payload invalid.
	if _, err := dec.Token(); err != io.EOF {
		return nil, drop(DropBadJSON, "trailing data after the JSON object")
	}
	return fields, nil
}

// isSyntaxError reports whether err means "the payload is not valid JSON".
func isSyntaxError(err error) bool {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	var syntaxErr *json.SyntaxError
	return errors.As(err, &syntaxErr)
}

// requiredField returns the raw value of a mandatory field.
func requiredField(fields map[string]json.RawMessage, key string) (json.RawMessage, error) {
	raw, ok := fields[key]
	if !ok {
		return nil, drop(DropBadField, "missing field "+key)
	}
	return raw, nil
}

// parseInt parses a JSON integer. Floats, exponents, strings and other
// non-integer numbers are rejected.
func parseInt(raw json.RawMessage) (int, bool) {
	text := strings.TrimSpace(string(raw))
	if text == "" {
		return 0, false
	}
	// A JSON number starts with a digit or a minus sign; this rejects quoted
	// numbers, null and every other literal.
	if c := text[0]; c != '-' && (c < '0' || c > '9') {
		return 0, false
	}
	var num json.Number
	if err := json.Unmarshal([]byte(text), &num); err != nil {
		return 0, false
	}
	literal := num.String()
	if literal == "" || strings.ContainsAny(literal, ".eE") {
		return 0, false
	}
	value, err := strconv.ParseInt(literal, 10, 64)
	if err != nil {
		return 0, false
	}
	if value > int64(^uint(0)>>1) || value < -int64(^uint(0)>>1)-1 {
		return 0, false
	}
	return int(value), true
}

// parseString parses a JSON string. Numbers, booleans and null are rejected.
func parseString(raw json.RawMessage) (string, bool) {
	text := strings.TrimSpace(string(raw))
	if len(text) < 2 || text[0] != '"' {
		return "", false
	}
	var value string
	if err := json.Unmarshal([]byte(text), &value); err != nil {
		return "", false
	}
	return value, true
}

// validUID reports whether uid is a canonical lowercase UUID (8-4-4-4-12).
func validUID(uid string) bool {
	if len(uid) != 36 {
		return false
	}
	for i := 0; i < len(uid); i++ {
		c := uid[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
				return false
			}
		}
	}
	return true
}

// cleanName trims the device name and validates its length and characters.
func cleanName(name string) (string, bool) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return "", false
	}
	if utf8.RuneCountInString(trimmed) > MaxNameChars {
		return "", false
	}
	for _, r := range trimmed {
		if unicode.IsControl(r) {
			return "", false
		}
	}
	return trimmed, true
}

// validState reports whether state is one of the four documented values.
func validState(state string) bool {
	switch State(state) {
	case StateCharging, StateFull, StateNotCharging, StateDischarging:
		return true
	default:
		return false
	}
}
