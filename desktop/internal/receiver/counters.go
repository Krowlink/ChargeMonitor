package receiver

import (
	"sync/atomic"

	"github.com/krowlink/chargemonitor/desktop/internal/protocol"
)

// Counters is a snapshot of the receiver counters. The field names are the
// JSON names used by the dashboard API.
//
// The eight drop counters are the ones of docs/protocol.md §5.2.
type Counters struct {
	// Total is the number of datagrams that entered the pipeline.
	Total int64 `json:"total"`
	// Accepted is the number of datagrams stored in the registry.
	Accepted int64 `json:"accepted"`

	// RateLimited counts datagrams dropped by the per-source-IP rate limit.
	RateLimited int64 `json:"rate_limited"`
	// TooLarge counts datagrams larger than protocol.MaxDatagramBytes.
	TooLarge int64 `json:"too_large"`
	// BadFormat counts datagrams whose first byte is neither '{' nor 0x01.
	BadFormat int64 `json:"bad_format"`
	// PlaintextRejected counts plaintext datagrams rejected because the
	// "accept only encrypted" mode is on.
	PlaintextRejected int64 `json:"plaintext_rejected"`
	// DecryptFailed counts sealed datagrams that could not be opened.
	DecryptFailed int64 `json:"decrypt_failed"`
	// BadJSON counts datagrams whose payload is not valid JSON.
	BadJSON int64 `json:"bad_json"`
	// BadField counts datagrams whose JSON does not match the schema.
	BadField int64 `json:"bad_field"`
	// RegistryFull counts datagrams dropped because the registry is full and
	// no offline entry could be evicted.
	RegistryFull int64 `json:"registry_full"`
}

// counterSet holds the live counters of a Pipeline.
type counterSet struct {
	total    atomic.Int64
	accepted atomic.Int64

	rateLimited       atomic.Int64
	tooLarge          atomic.Int64
	badFormat         atomic.Int64
	plaintextRejected atomic.Int64
	decryptFailed     atomic.Int64
	badJSON           atomic.Int64
	badField          atomic.Int64
	registryFull      atomic.Int64
}

// newCounterSet creates an empty counter set.
func newCounterSet() *counterSet {
	return &counterSet{}
}

// add increments the counter of the given drop reason.
func (c *counterSet) add(reason protocol.DropReason) {
	switch reason {
	case protocol.DropRateLimited:
		c.rateLimited.Add(1)
	case protocol.DropTooLarge:
		c.tooLarge.Add(1)
	case protocol.DropBadFormat:
		c.badFormat.Add(1)
	case protocol.DropPlaintextRejected:
		c.plaintextRejected.Add(1)
	case protocol.DropDecryptFailed:
		c.decryptFailed.Add(1)
	case protocol.DropBadJSON:
		c.badJSON.Add(1)
	case protocol.DropBadField:
		c.badField.Add(1)
	case protocol.DropRegistryFull:
		c.registryFull.Add(1)
	}
}

// snapshot returns a copy of the current counters.
func (c *counterSet) snapshot() Counters {
	return Counters{
		Total:             c.total.Load(),
		Accepted:          c.accepted.Load(),
		RateLimited:       c.rateLimited.Load(),
		TooLarge:          c.tooLarge.Load(),
		BadFormat:         c.badFormat.Load(),
		PlaintextRejected: c.plaintextRejected.Load(),
		DecryptFailed:     c.decryptFailed.Load(),
		BadJSON:           c.badJSON.Load(),
		BadField:          c.badField.Load(),
		RegistryFull:      c.registryFull.Load(),
	}
}
