package receiver

import (
	"net/netip"
	"testing"
	"time"

	"github.com/krowlink/chargemonitor/desktop/internal/protocol"
	"github.com/krowlink/chargemonitor/desktop/internal/registry"
)

// TestRateLimiterBurst checks that exactly the burst size is allowed at once.
func TestRateLimiterBurst(t *testing.T) {
	clock := newFakeClock()
	l := newRateLimiter(RateLimitPacketsPerSecond, RateLimitBurst, clock.Now)
	src := testAddr("192.168.1.1")

	for i := 0; i < RateLimitBurst; i++ {
		if !l.allow(src, clock.Now()) {
			t.Fatalf("packet %d was dropped, want allowed", i)
		}
	}
	if l.allow(src, clock.Now()) {
		t.Fatal("packet beyond the burst was allowed, want dropped")
	}
}

// TestRateLimiterSustainedRate checks the sustained rate of 10 packets/s.
func TestRateLimiterSustainedRate(t *testing.T) {
	clock := newFakeClock()
	l := newRateLimiter(RateLimitPacketsPerSecond, RateLimitBurst, clock.Now)
	src := testAddr("192.168.1.2")

	// Drain the bucket.
	for i := 0; i < RateLimitBurst; i++ {
		l.allow(src, clock.Now())
	}
	if l.allow(src, clock.Now()) {
		t.Fatal("packet was allowed, want dropped")
	}

	// One second refills exactly 10 tokens.
	clock.Advance(time.Second)
	allowed := 0
	for i := 0; i < RateLimitPacketsPerSecond; i++ {
		if l.allow(src, clock.Now()) {
			allowed++
		}
	}
	if allowed != RateLimitPacketsPerSecond {
		t.Fatalf("allowed = %d, want %d", allowed, RateLimitPacketsPerSecond)
	}
	if l.allow(src, clock.Now()) {
		t.Fatal("packet was allowed, want dropped")
	}

	// Half a second refills five tokens.
	clock.Advance(500 * time.Millisecond)
	allowed = 0
	for i := 0; i < RateLimitPacketsPerSecond; i++ {
		if l.allow(src, clock.Now()) {
			allowed++
		}
	}
	if allowed != 5 {
		t.Fatalf("allowed = %d, want 5", allowed)
	}
}

// TestRateLimiterPerSourceIP checks that the buckets of different source IPs
// are independent.
func TestRateLimiterPerSourceIP(t *testing.T) {
	clock := newFakeClock()
	l := newRateLimiter(RateLimitPacketsPerSecond, RateLimitBurst, clock.Now)
	first := testAddr("192.168.1.3")
	second := testAddr("192.168.1.4")

	for i := 0; i < RateLimitBurst; i++ {
		l.allow(first, clock.Now())
	}
	if l.allow(first, clock.Now()) {
		t.Fatal("packet was allowed, want dropped")
	}
	if !l.allow(second, clock.Now()) {
		t.Fatal("packet of the second source was dropped, want allowed")
	}
}

// TestRateLimiterIdleEntriesRemoved checks that idle buckets are removed
// lazily.
func TestRateLimiterIdleEntriesRemoved(t *testing.T) {
	clock := newFakeClock()
	l := newRateLimiter(RateLimitPacketsPerSecond, RateLimitBurst, clock.Now)

	for i := 0; i < 10; i++ {
		l.allow(netip.AddrFrom4([4]byte{10, 0, 0, byte(i)}), clock.Now())
	}
	if l.size() != 10 {
		t.Fatalf("size = %d, want 10", l.size())
	}

	// After the idle TTL the entries are removed by the next sweep.
	clock.Advance(rateLimitIdleTTL + time.Second)
	l.allow(testAddr("10.0.1.1"), clock.Now())
	if l.size() != 1 {
		t.Fatalf("size = %d, want 1", l.size())
	}
}

// TestRateLimiterHardCap checks that the bucket map never grows beyond the
// hard cap.
func TestRateLimiterHardCap(t *testing.T) {
	clock := newFakeClock()
	l := newRateLimiter(RateLimitPacketsPerSecond, RateLimitBurst, clock.Now)

	for i := 0; i < maxRateLimitEntries+500; i++ {
		var addr [4]byte
		addr[0] = byte(i >> 16)
		addr[1] = byte(i >> 8)
		addr[2] = byte(i)
		addr[3] = byte(i >> 24)
		l.allow(netip.AddrFrom4(addr), clock.Now())
		if l.size() > maxRateLimitEntries {
			t.Fatalf("size = %d, want at most %d", l.size(), maxRateLimitEntries)
		}
	}
	if l.size() != maxRateLimitEntries {
		t.Fatalf("size = %d, want %d", l.size(), maxRateLimitEntries)
	}
}

// TestPipelineRateLimit checks that the pipeline drops excess packets of one
// source IP and counts them.
func TestPipelineRateLimit(t *testing.T) {
	clock := newFakeClock()
	p, _ := newTestPipeline(t, clock, registry.DefaultMaxDevices)
	src := testAddr("192.168.1.5")

	for i := 0; i < RateLimitBurst; i++ {
		if outcome := p.Process([]byte(validPlaintext), src); outcome != OutcomeAccepted {
			t.Fatalf("packet %d: outcome = %q, want %q", i, outcome, OutcomeAccepted)
		}
	}
	if outcome := p.Process([]byte(validPlaintext), src); outcome != Outcome(protocol.DropRateLimited) {
		t.Fatalf("outcome = %q, want %q", outcome, Outcome(protocol.DropRateLimited))
	}
	counters := p.Counters()
	if counters.RateLimited != 1 {
		t.Fatalf("rate_limited = %d, want 1", counters.RateLimited)
	}
	if counters.Total != RateLimitBurst+1 {
		t.Fatalf("total = %d, want %d", counters.Total, RateLimitBurst+1)
	}
}
