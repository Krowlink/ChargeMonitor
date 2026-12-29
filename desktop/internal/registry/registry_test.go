package registry

import (
	"fmt"
	"net/netip"
	"testing"
	"time"

	"github.com/krowlink/chargemonitor/desktop/internal/protocol"
)

type fakeClock struct {
	now time.Time
}

func newFakeClock() *fakeClock {
	return &fakeClock{now: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)}
}

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) Advance(d time.Duration) { c.now = c.now.Add(d) }

func msg(uid, name string, level int, state protocol.State, seq, interval int) protocol.Message {
	return protocol.Message{
		V:        protocol.Version,
		UID:      uid,
		Name:     name,
		Level:    level,
		State:    state,
		Seq:      seq,
		Interval: interval,
	}
}

func TestUpdateAddsDevice(t *testing.T) {
	clock := newFakeClock()
	r := New(clock.Now, DefaultMaxDevices)

	res := r.Update(msg("uid-1", "Pixel", 55, protocol.StateCharging, 1, 300), netip.MustParseAddr("192.168.1.10"))
	if res.Status != StatusAdded {
		t.Fatalf("status = %v, want added", res.Status)
	}
	if res.Reason != "" {
		t.Fatalf("reason = %q, want empty", res.Reason)
	}

	snap := r.Snapshot()
	if len(snap) != 1 {
		t.Fatalf("len(snapshot) = %d, want 1", len(snap))
	}
	d := snap[0]
	if d.UID != "uid-1" || d.Name != "Pixel" || d.Level != 55 || d.State != protocol.StateCharging || d.Seq != 1 {
		t.Fatalf("unexpected device: %+v", d)
	}
	if d.Interval != 300 {
		t.Fatalf("interval = %d, want 300", d.Interval)
	}
	if d.SourceIP != netip.MustParseAddr("192.168.1.10") {
		t.Fatalf("source ip = %v", d.SourceIP)
	}
	if !d.LastSeen.Equal(clock.now) {
		t.Fatalf("last seen = %v, want %v", d.LastSeen, clock.now)
	}
	if !d.Online {
		t.Fatal("device should be online")
	}
	if d.DisplayName != "Pixel" {
		t.Fatalf("display name = %q, want Pixel", d.DisplayName)
	}
	if d.SecondsSinceSeen != 0 {
		t.Fatalf("seconds since seen = %d, want 0", d.SecondsSinceSeen)
	}
}

func TestUpdateClampsInterval(t *testing.T) {
	clock := newFakeClock()
	r := New(clock.Now, DefaultMaxDevices)

	r.Update(msg("uid-1", "A", 50, protocol.StateDischarging, 1, 1), netip.Addr{})
	snap := r.Snapshot()
	if snap[0].Interval != 10 {
		t.Fatalf("interval = %d, want 10 (clamped)", snap[0].Interval)
	}

	r.Update(msg("uid-1", "A", 50, protocol.StateDischarging, 2, 100000), netip.Addr{})
	snap = r.Snapshot()
	if snap[0].Interval != 3600 {
		t.Fatalf("interval = %d, want 3600 (clamped)", snap[0].Interval)
	}
}

func TestUpdateInPlace(t *testing.T) {
	clock := newFakeClock()
	r := New(clock.Now, DefaultMaxDevices)
	src1 := netip.MustParseAddr("192.168.1.10")
	src2 := netip.MustParseAddr("192.168.1.20")

	r.Update(msg("uid-1", "Pixel", 55, protocol.StateCharging, 1, 300), src1)
	clock.Advance(10 * time.Second)

	res := r.Update(msg("uid-1", "Pixel 2", 44, protocol.StateFull, 2, 300), src2)
	if res.Status != StatusUpdated {
		t.Fatalf("status = %v, want updated", res.Status)
	}
	if r.Len() != 1 {
		t.Fatalf("len = %d, want 1", r.Len())
	}

	d := r.Snapshot()[0]
	if d.Name != "Pixel 2" || d.Level != 44 || d.State != protocol.StateFull || d.Seq != 2 {
		t.Fatalf("unexpected device: %+v", d)
	}
	if d.SourceIP != src2 {
		t.Fatalf("source ip = %v, want %v", d.SourceIP, src2)
	}
	if !d.LastSeen.Equal(clock.now) {
		t.Fatalf("last seen = %v, want %v", d.LastSeen, clock.now)
	}
}

func TestOfflineBoundary(t *testing.T) {
	clock := newFakeClock()
	r := New(clock.Now, DefaultMaxDevices)
	r.Update(msg("uid-1", "Pixel", 55, protocol.StateCharging, 1, 300), netip.Addr{})

	// Exactly 3 * interval is still online.
	clock.Advance(900 * time.Second)
	d := r.Snapshot()[0]
	if !d.Online {
		t.Fatal("device should be online at exactly 3 * interval")
	}
	if d.SecondsSinceSeen != 900 {
		t.Fatalf("seconds since seen = %d, want 900", d.SecondsSinceSeen)
	}

	// One second later it is offline.
	clock.Advance(time.Second)
	d = r.Snapshot()[0]
	if d.Online {
		t.Fatal("device should be offline past 3 * interval")
	}
	if d.SecondsSinceSeen != 901 {
		t.Fatalf("seconds since seen = %d, want 901", d.SecondsSinceSeen)
	}
}

func TestRegistryFullEvictsOldestOffline(t *testing.T) {
	clock := newFakeClock()
	r := New(clock.Now, 2)

	r.Update(msg("uid-1", "A", 50, protocol.StateCharging, 1, 10), netip.Addr{})
	clock.Advance(time.Second)
	r.Update(msg("uid-2", "B", 50, protocol.StateCharging, 1, 10), netip.Addr{})

	// Both are online, so a third device is rejected.
	res := r.Update(msg("uid-3", "C", 50, protocol.StateCharging, 1, 10), netip.Addr{})
	if res.Status != StatusRejected {
		t.Fatalf("status = %v, want rejected", res.Status)
	}
	if res.Reason != protocol.DropRegistryFull {
		t.Fatalf("reason = %q, want %q", res.Reason, protocol.DropRegistryFull)
	}
	if r.Len() != 2 {
		t.Fatalf("len = %d, want 2", r.Len())
	}
	if got := r.Snapshot(); len(got) != 2 || got[0].UID != "uid-1" || got[1].UID != "uid-2" {
		t.Fatalf("unexpected snapshot: %+v", got)
	}

	// Let both go offline; uid-1 has been silent longer.
	clock.Advance(31 * time.Second)
	res = r.Update(msg("uid-3", "C", 50, protocol.StateCharging, 1, 10), netip.Addr{})
	if res.Status != StatusAddedAfterEviction {
		t.Fatalf("status = %v, want added_after_eviction", res.Status)
	}
	if res.EvictedUID != "uid-1" {
		t.Fatalf("evicted = %q, want uid-1", res.EvictedUID)
	}
	if r.Len() != 2 {
		t.Fatalf("len = %d, want 2", r.Len())
	}
	snap := r.Snapshot()
	if len(snap) != 2 || snap[0].UID != "uid-2" || snap[1].UID != "uid-3" {
		t.Fatalf("unexpected snapshot: %+v", snap)
	}
}

func TestRegistryFullRejectsWhenNobodyOffline(t *testing.T) {
	clock := newFakeClock()
	r := New(clock.Now, 1)

	r.Update(msg("uid-1", "A", 50, protocol.StateCharging, 1, 10), netip.Addr{})
	clock.Advance(5 * time.Second)

	res := r.Update(msg("uid-2", "B", 50, protocol.StateCharging, 1, 10), netip.Addr{})
	if res.Status != StatusRejected || res.Reason != protocol.DropRegistryFull {
		t.Fatalf("result = %+v, want rejected/registry_full", res)
	}
	if r.Len() != 1 {
		t.Fatalf("len = %d, want 1", r.Len())
	}
	if snap := r.Snapshot(); snap[0].UID != "uid-1" {
		t.Fatalf("unexpected snapshot: %+v", snap)
	}

	// A known UID is still accepted while the registry is full.
	res = r.Update(msg("uid-1", "A2", 51, protocol.StateFull, 2, 10), netip.Addr{})
	if res.Status != StatusUpdated {
		t.Fatalf("status = %v, want updated", res.Status)
	}
}

func TestNameCollisions(t *testing.T) {
	clock := newFakeClock()
	r := New(clock.Now, DefaultMaxDevices)

	r.Update(msg("aabbccdd-1111-2222-3333-444455556666", "Phone", 50, protocol.StateCharging, 1, 300), netip.Addr{})
	r.Update(msg("11223344-1111-2222-3333-444455556666", "Phone", 50, protocol.StateCharging, 1, 300), netip.Addr{})

	snap := r.Snapshot()
	if len(snap) != 2 {
		t.Fatalf("len = %d, want 2", len(snap))
	}
	// Sorted by display name, case-insensitively; both display names differ
	// only in the suffix.
	if snap[0].DisplayName != "Phone (1122)" || snap[1].DisplayName != "Phone (aabb)" {
		t.Fatalf("unexpected display names: %q, %q", snap[0].DisplayName, snap[1].DisplayName)
	}

	// Removing one device makes the collision disappear.
	if !r.Remove("11223344-1111-2222-3333-444455556666") {
		t.Fatal("remove should report true")
	}
	snap = r.Snapshot()
	if len(snap) != 1 {
		t.Fatalf("len = %d, want 1", len(snap))
	}
	if snap[0].DisplayName != "Phone" {
		t.Fatalf("display name = %q, want Phone", snap[0].DisplayName)
	}
}

func TestSnapshotSortOrder(t *testing.T) {
	clock := newFakeClock()
	r := New(clock.Now, DefaultMaxDevices)

	r.Update(msg("uid-c", "beta", 50, protocol.StateCharging, 1, 300), netip.Addr{})
	r.Update(msg("uid-a", "Alpha", 50, protocol.StateCharging, 1, 300), netip.Addr{})
	r.Update(msg("uid-b", "alpha", 50, protocol.StateCharging, 1, 300), netip.Addr{})
	r.Update(msg("uid-d", "BETA", 50, protocol.StateCharging, 1, 300), netip.Addr{})

	snap := r.Snapshot()
	want := []string{"uid-a", "uid-b", "uid-c", "uid-d"}
	for i, uid := range want {
		if snap[i].UID != uid {
			t.Fatalf("snapshot[%d].UID = %q, want %q (full: %+v)", i, snap[i].UID, uid, snap)
		}
	}
}

func TestRemove(t *testing.T) {
	clock := newFakeClock()
	r := New(clock.Now, DefaultMaxDevices)

	r.Update(msg("uid-1", "A", 50, protocol.StateCharging, 1, 300), netip.Addr{})
	if r.Remove("missing") {
		t.Fatal("remove of unknown UID should report false")
	}
	if !r.Remove("uid-1") {
		t.Fatal("remove of known UID should report true")
	}
	if r.Len() != 0 {
		t.Fatalf("len = %d, want 0", r.Len())
	}
	if snap := r.Snapshot(); len(snap) != 0 {
		t.Fatalf("snapshot = %+v, want empty", snap)
	}
}

func TestConcurrentUpdates(t *testing.T) {
	clock := newFakeClock()
	r := New(clock.Now, 100)

	const workers = 4
	const iterations = 50
	done := make(chan struct{}, workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer func() { done <- struct{}{} }()
			for j := 0; j < iterations; j++ {
				uid := fmt.Sprintf("uid-%d-%d", i, j%10)
				r.Update(msg(uid, "dev", 50, protocol.StateCharging, j, 300), netip.Addr{})
				r.Snapshot()
				r.Remove(uid)
			}
		}(i)
	}
	for i := 0; i < workers; i++ {
		<-done
	}
}
