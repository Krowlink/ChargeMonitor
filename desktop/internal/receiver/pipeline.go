// Package receiver implements the PC receiving pipeline: the ordered checks
// of docs/protocol.md §5 applied to every received datagram.
//
// The package deliberately contains no sockets. The UDP listener (a later
// task) reads a datagram and hands it to Pipeline.Process, which performs
// the rate limit, framing, decryption, parsing and registry update steps in
// the documented order and counts the outcome.
package receiver

import (
	"net/netip"
	"sync"
	"time"

	"github.com/krowlink/chargemonitor/desktop/internal/crypto"
	"github.com/krowlink/chargemonitor/desktop/internal/protocol"
	"github.com/krowlink/chargemonitor/desktop/internal/registry"
)

// Outcome is the result of processing one datagram. It is either
// OutcomeAccepted or one of the eight drop reasons of docs/protocol.md §5.2.
type Outcome string

// OutcomeAccepted is the outcome of a datagram that was stored in the
// registry.
const OutcomeAccepted Outcome = "accepted"

// String returns the outcome as a plain string.
func (o Outcome) String() string { return string(o) }

// EventFunc is called after every processed datagram with the source address
// and the outcome. It is used for verbose logging and may be nil.
type EventFunc func(src netip.Addr, outcome Outcome)

// Pipeline processes incoming datagrams according to docs/protocol.md §5.
//
// A Pipeline is safe for concurrent use: the settings (require-encrypted and
// the key pair) can be changed at runtime while packets are being processed.
type Pipeline struct {
	reg      *registry.Registry
	clock    func() time.Time
	limiter  *rateLimiter
	counters *counterSet
	onEvent  EventFunc

	mu               sync.RWMutex
	requireEncrypted bool
	hasKey           bool
	pub              [crypto.KeySize]byte
	priv             [crypto.KeySize]byte
}

// New creates a Pipeline that stores accepted messages in reg.
//
// clock is used for the arrival times of the registry and for the rate
// limiter; nil means time.Now. onEvent may be nil.
func New(reg *registry.Registry, clock func() time.Time, onEvent EventFunc) *Pipeline {
	if clock == nil {
		clock = time.Now
	}
	return &Pipeline{
		reg:      reg,
		clock:    clock,
		limiter:  newRateLimiter(RateLimitPacketsPerSecond, RateLimitBurst, clock),
		counters: newCounterSet(),
		onEvent:  onEvent,
	}
}

// RequireEncrypted reports whether plaintext datagrams are currently
// rejected.
func (p *Pipeline) RequireEncrypted() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.requireEncrypted
}

// SetRequireEncrypted enables or disables the "accept only encrypted" mode
// at runtime (docs/protocol.md §5, step 3).
func (p *Pipeline) SetRequireEncrypted(v bool) {
	p.mu.Lock()
	p.requireEncrypted = v
	p.mu.Unlock()
}

// HasKey reports whether a key pair is currently configured.
func (p *Pipeline) HasKey() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.hasKey
}

// SetKeyPair installs the key pair used to open sealed boxes at runtime.
// The key pair may be replaced while packets are being processed.
func (p *Pipeline) SetKeyPair(pub, priv [32]byte) {
	p.mu.Lock()
	p.pub = pub
	p.priv = priv
	p.hasKey = true
	p.mu.Unlock()
}

// ClearKeyPair removes the key pair. Sealed datagrams are then dropped with
// decrypt_failed.
func (p *Pipeline) ClearKeyPair() {
	p.mu.Lock()
	p.hasKey = false
	p.pub = [crypto.KeySize]byte{}
	p.priv = [crypto.KeySize]byte{}
	p.mu.Unlock()
}

// Counters returns a snapshot of the counters, ready for JSON encoding.
func (p *Pipeline) Counters() Counters {
	return p.counters.snapshot()
}

// Process runs the receiver pipeline for one datagram and returns its
// outcome. The order of the steps is the one of docs/protocol.md §5:
//
//  1. per-source-IP rate limit,
//  2. size check and first byte (protocol.Frame),
//  3. plaintext gate or opening of the sealed box,
//  4. JSON parsing and validation,
//  5. registry update.
func (p *Pipeline) Process(data []byte, src netip.Addr) Outcome {
	p.counters.total.Add(1)
	now := p.clock()

	if !p.limiter.allow(src, now) {
		return p.drop(src, protocol.DropRateLimited)
	}

	kind, payload, err := protocol.Frame(data)
	if err != nil {
		return p.drop(src, reasonOf(err, protocol.DropBadFormat))
	}

	switch kind {
	case protocol.Plaintext:
		if p.RequireEncrypted() {
			return p.drop(src, protocol.DropPlaintextRejected)
		}
	case protocol.Sealed:
		opened, err := p.openSealed(payload)
		if err != nil {
			return p.drop(src, protocol.DropDecryptFailed)
		}
		payload = opened
	default:
		return p.drop(src, protocol.DropBadFormat)
	}

	msg, err := protocol.ParseMessage(payload)
	if err != nil {
		return p.drop(src, reasonOf(err, protocol.DropBadField))
	}

	res := p.reg.Update(msg, src)
	if res.Rejected() {
		return p.drop(src, protocol.DropRegistryFull)
	}

	p.counters.accepted.Add(1)
	return p.emit(src, OutcomeAccepted)
}

// openSealed opens a sealed box with the currently configured key pair.
func (p *Pipeline) openSealed(sealed []byte) ([]byte, error) {
	p.mu.RLock()
	pub, priv, hasKey := p.pub, p.priv, p.hasKey
	p.mu.RUnlock()
	if !hasKey {
		return nil, errNoKey
	}
	return crypto.OpenSealed(pub, priv, sealed)
}

// drop counts a dropped datagram and notifies the callback.
func (p *Pipeline) drop(src netip.Addr, reason protocol.DropReason) Outcome {
	p.counters.add(reason)
	return p.emit(src, Outcome(reason))
}

// emit notifies the event callback, if any.
func (p *Pipeline) emit(src netip.Addr, outcome Outcome) Outcome {
	if p.onEvent != nil {
		p.onEvent(src, outcome)
	}
	return outcome
}

// reasonOf extracts the drop reason of err, falling back to fallback.
func reasonOf(err error, fallback protocol.DropReason) protocol.DropReason {
	if reason, ok := protocol.ReasonOf(err); ok {
		return reason
	}
	return fallback
}

// errNoKey is returned when a sealed datagram arrives without a key pair.
var errNoKey = &keyError{}

type keyError struct{}

func (e *keyError) Error() string { return "receiver: no key pair configured" }
