// Package registry keeps the in-memory list of devices known to the PC
// receiver.
//
// The rules implemented here are the ones documented in docs/protocol.md
// §5.1 and docs/architecture.md (D5, D8, D9, OFFLINE_FACTOR, MAX_DEVICES):
// a known UID is updated in place, a new UID is added, and a new UID arriving
// when the registry is full evicts the longest-silent offline entry or is
// rejected with registry_full.
package registry

import (
	"net/netip"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/krowlink/chargemonitor/desktop/internal/protocol"
)

// OfflineFactor is the multiplier applied to a device's heartbeat interval to
// decide whether the device is considered offline (docs/architecture.md §4,
// OFFLINE_FACTOR).
const OfflineFactor = 3

// DefaultMaxDevices is the production cap on the number of stored devices
// (docs/architecture.md §4, MAX_DEVICES).
const DefaultMaxDevices = 100

// Status describes what a call to Update did.
type Status int

const (
	// StatusAdded means a new device was stored.
	StatusAdded Status = iota
	// StatusUpdated means a known device was updated in place.
	StatusUpdated
	// StatusAddedAfterEviction means a new device was stored after another
	// (offline) device was evicted to make room.
	StatusAddedAfterEviction
	// StatusRejected means the packet was dropped because the registry is
	// full and no offline entry could be evicted.
	StatusRejected
)

// String returns a short human readable name of the status.
func (s Status) String() string {
	switch s {
	case StatusAdded:
		return "added"
	case StatusUpdated:
		return "updated"
	case StatusAddedAfterEviction:
		return "added_after_eviction"
	case StatusRejected:
		return "rejected"
	default:
		return "unknown"
	}
}

// UpdateResult reports the outcome of a call to Update.
type UpdateResult struct {
	// Status is the outcome of the update.
	Status Status
	// Reason is set to protocol.DropRegistryFull when Status is
	// StatusRejected and is empty otherwise.
	Reason protocol.DropReason
	// EvictedUID is the UID of the entry removed to make room. It is only
	// set when Status is StatusAddedAfterEviction.
	EvictedUID string
}

// Added reports whether the update stored a new device.
func (r UpdateResult) Added() bool {
	return r.Status == StatusAdded || r.Status == StatusAddedAfterEviction
}

// Rejected reports whether the update was dropped.
func (r UpdateResult) Rejected() bool {
	return r.Status == StatusRejected
}

// Device is a snapshot of one registered device.
type Device struct {
	// UID is the canonical lowercase UUID of the device.
	UID string
	// Name is the last name reported by the device.
	Name string
	// Level is the last reported battery level in percent.
	Level int
	// State is the last reported charging state.
	State protocol.State
	// Seq is the last reported sender packet counter.
	Seq int
	// Interval is the clamped heartbeat interval in seconds.
	Interval int
	// SourceIP is the address the last packet came from.
	SourceIP netip.Addr
	// LastSeen is the arrival time of the last packet.
	LastSeen time.Time
	// Online reports whether the device was seen within 3 × interval.
	Online bool
	// DisplayName is the name shown on the dashboard. It carries a short
	// UID suffix when other devices share the same name (docs/architecture.md
	// D5).
	DisplayName string
	// SecondsSinceSeen is the number of whole seconds since the last packet.
	SecondsSinceSeen int64
}

// device is the mutable stored state of one device.
type device struct {
	uid      string
	name     string
	level    int
	state    protocol.State
	seq      int
	interval int
	sourceIP netip.Addr
	lastSeen time.Time
}

// Registry is a thread-safe in-memory device registry.
type Registry struct {
	mu         sync.Mutex
	clock      func() time.Time
	maxDevices int
	devices    map[string]*device
}

// New creates a registry with the given clock and capacity.
//
// The clock is injectable so tests can control arrival and evaluation
// times; production code passes time.Now. A maxDevices below 1 means the
// registry stores no devices at all.
func New(clock func() time.Time, maxDevices int) *Registry {
	if clock == nil {
		clock = time.Now
	}
	return &Registry{
		clock:      clock,
		maxDevices: maxDevices,
		devices:    make(map[string]*device),
	}
}

// Update stores the message for the given UID.
//
// A known UID is updated in place; the name and the source IP may change. A
// new UID is added, or, when the registry is full, it replaces the offline
// entry with the oldest last_seen. When the registry is full and no entry is
// offline, the message is rejected and nothing is stored.
func (r *Registry) Update(msg protocol.Message, src netip.Addr) UpdateResult {
	r.mu.Lock()
	defer r.mu.Unlock()

	now := r.clock()
	interval := protocol.ClampInterval(msg.Interval)

	if d, ok := r.devices[msg.UID]; ok {
		d.name = msg.Name
		d.level = msg.Level
		d.state = msg.State
		d.seq = msg.Seq
		d.interval = interval
		d.sourceIP = src
		d.lastSeen = now
		return UpdateResult{Status: StatusUpdated}
	}

	if len(r.devices) >= r.maxDevices {
		victim := r.evictionCandidate(now)
		if victim == "" {
			return UpdateResult{Status: StatusRejected, Reason: protocol.DropRegistryFull}
		}
		delete(r.devices, victim)
		r.devices[msg.UID] = &device{
			uid:      msg.UID,
			name:     msg.Name,
			level:    msg.Level,
			state:    msg.State,
			seq:      msg.Seq,
			interval: interval,
			sourceIP: src,
			lastSeen: now,
		}
		return UpdateResult{Status: StatusAddedAfterEviction, EvictedUID: victim}
	}

	r.devices[msg.UID] = &device{
		uid:      msg.UID,
		name:     msg.Name,
		level:    msg.Level,
		state:    msg.State,
		seq:      msg.Seq,
		interval: interval,
		sourceIP: src,
		lastSeen: now,
	}
	return UpdateResult{Status: StatusAdded}
}

// Remove deletes the device with the given UID and reports whether an entry
// was removed.
func (r *Registry) Remove(uid string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, ok := r.devices[uid]; !ok {
		return false
	}
	delete(r.devices, uid)
	return true
}

// Len returns the number of stored devices.
func (r *Registry) Len() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.devices)
}

// Snapshot returns a copy of the stored devices sorted by display name
// (case-insensitive) and then by UID.
func (r *Registry) Snapshot() []Device {
	r.mu.Lock()
	defer r.mu.Unlock()

	now := r.clock()
	nameCounts := make(map[string]int, len(r.devices))
	for _, d := range r.devices {
		nameCounts[d.name]++
	}

	out := make([]Device, 0, len(r.devices))
	for _, d := range r.devices {
		elapsed := now.Sub(d.lastSeen)
		dev := Device{
			UID:              d.uid,
			Name:             d.name,
			Level:            d.level,
			State:            d.state,
			Seq:              d.seq,
			Interval:         d.interval,
			SourceIP:         d.sourceIP,
			LastSeen:         d.lastSeen,
			Online:           elapsed <= offlineAfter(d.interval),
			SecondsSinceSeen: int64(elapsed / time.Second),
		}
		if nameCounts[d.name] > 1 {
			dev.DisplayName = d.name + " (" + uidSuffix(d.uid) + ")"
		} else {
			dev.DisplayName = d.name
		}
		out = append(out, dev)
	}

	sort.Slice(out, func(i, j int) bool {
		li := strings.ToLower(out[i].DisplayName)
		lj := strings.ToLower(out[j].DisplayName)
		if li != lj {
			return li < lj
		}
		return out[i].UID < out[j].UID
	})
	return out
}

// evictionCandidate returns the UID of the offline device with the oldest
// last_seen, or an empty string when no device is offline.
//
// The caller must hold the mutex.
func (r *Registry) evictionCandidate(now time.Time) string {
	victim := ""
	var victimSeen time.Time
	for _, d := range r.devices {
		if now.Sub(d.lastSeen) <= offlineAfter(d.interval) {
			continue
		}
		if victim == "" || d.lastSeen.Before(victimSeen) ||
			(d.lastSeen.Equal(victimSeen) && d.uid < victim) {
			victim = d.uid
			victimSeen = d.lastSeen
		}
	}
	return victim
}

// offlineAfter returns the silence after which a device is offline.
func offlineAfter(interval int) time.Duration {
	return time.Duration(interval*OfflineFactor) * time.Second
}

// uidSuffix returns the first four hexadecimal characters of the UID.
func uidSuffix(uid string) string {
	const hexDigits = "0123456789abcdef"
	out := make([]rune, 0, 4)
	for _, r := range strings.ToLower(uid) {
		if !strings.ContainsRune(hexDigits, r) {
			break
		}
		out = append(out, r)
		if len(out) == 4 {
			break
		}
	}
	return string(out)
}
