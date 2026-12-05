package receiver

import (
	"net/netip"
	"sync"
	"time"
)

// Rate limit constants (docs/architecture.md §4, RATE_LIMIT; docs/protocol.md §5).
const (
	// RateLimitPacketsPerSecond is the sustained rate per source IP.
	RateLimitPacketsPerSecond = 10
	// RateLimitBurst is the bucket size, i.e. the number of packets that may
	// arrive at once before the limit starts to drop.
	RateLimitBurst = 20
)

// Limits of the per-source-IP bucket map.
const (
	// maxRateLimitEntries is the hard cap on the number of tracked source
	// IPs. The map never grows beyond it.
	maxRateLimitEntries = 4096
	// rateLimitIdleTTL is how long a source IP may stay silent before its
	// bucket is removed. Idle entries are removed lazily, during the periodic
	// sweep of the map.
	rateLimitIdleTTL = 10 * time.Minute
	// rateLimitSweepInterval is the minimum time between two sweeps.
	rateLimitSweepInterval = 1 * time.Minute
)

// bucket is a token bucket of one source IP.
//
// tokens is the number of packets that may still be sent immediately; last is
// the time of the last refill; seen is the time of the last accepted packet.
type bucket struct {
	tokens float64
	last   time.Time
	seen   time.Time
}

// rateLimiter is a per-source-IP token bucket limiter.
//
// It is safe for concurrent use.
type rateLimiter struct {
	rate      float64
	burst     float64
	clock     func() time.Time
	mu        sync.Mutex
	buckets   map[netip.Addr]*bucket
	lastSweep time.Time
}

// newRateLimiter creates a limiter that allows rate packets per second with
// the given burst size. clock is used for all time decisions.
func newRateLimiter(rate, burst int, clock func() time.Time) *rateLimiter {
	if clock == nil {
		clock = time.Now
	}
	return &rateLimiter{
		rate:    float64(rate),
		burst:   float64(burst),
		clock:   clock,
		buckets: make(map[netip.Addr]*bucket),
	}
}

// allow reports whether a packet from src may be processed at time now.
func (l *rateLimiter) allow(src netip.Addr, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.sweep(now)

	b, ok := l.buckets[src]
	if !ok {
		if len(l.buckets) >= maxRateLimitEntries {
			l.evictOldest()
		}
		b = &bucket{tokens: l.burst, last: now}
		l.buckets[src] = b
	}

	if elapsed := now.Sub(b.last); elapsed > 0 {
		b.tokens += elapsed.Seconds() * l.rate
		if b.tokens > l.burst {
			b.tokens = l.burst
		}
		b.last = now
	}

	if b.tokens < 1 {
		return false
	}
	b.tokens--
	b.seen = now
	return true
}

// sweep removes idle buckets. It is called on every packet, but does real
// work at most once per rateLimitSweepInterval.
func (l *rateLimiter) sweep(now time.Time) {
	if !l.lastSweep.IsZero() && now.Sub(l.lastSweep) < rateLimitSweepInterval {
		return
	}
	l.lastSweep = now
	for src, b := range l.buckets {
		if now.Sub(b.seen) >= rateLimitIdleTTL {
			delete(l.buckets, src)
		}
	}
}

// evictOldest removes the least recently seen bucket. It is only called when
// the map is at its hard cap and the sweep could not free a slot.
func (l *rateLimiter) evictOldest() {
	var oldestSrc netip.Addr
	var oldest time.Time
	first := true
	for src, b := range l.buckets {
		if first || b.seen.Before(oldest) {
			oldestSrc = src
			oldest = b.seen
			first = false
		}
	}
	if !first {
		delete(l.buckets, oldestSrc)
	}
}

// size returns the number of tracked source IPs. It is used by the tests.
func (l *rateLimiter) size() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.buckets)
}
