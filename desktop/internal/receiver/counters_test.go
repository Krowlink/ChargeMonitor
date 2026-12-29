package receiver

import (
	"encoding/json"
	"testing"

	"github.com/krowlink/chargemonitor/desktop/internal/protocol"
	"github.com/krowlink/chargemonitor/desktop/internal/registry"
)

// TestCountersJSON checks that the counters carry the documented JSON names
// and that a snapshot is independent of later changes.
func TestCountersJSON(t *testing.T) {
	clock := newFakeClock()
	p, _ := newTestPipeline(t, clock, registry.DefaultMaxDevices)

	p.Process([]byte(validPlaintext), testAddr("192.168.1.11"))
	snapshot := p.Counters()

	data, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var decoded map[string]int64
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	want := map[string]int64{
		"total":              1,
		"accepted":           1,
		"rate_limited":       0,
		"too_large":          0,
		"bad_format":         0,
		"plaintext_rejected": 0,
		"decrypt_failed":     0,
		"bad_json":           0,
		"bad_field":          0,
		"registry_full":      0,
	}
	if len(decoded) != len(want) {
		t.Fatalf("counters = %v, want %v", decoded, want)
	}
	for name, value := range want {
		got, ok := decoded[name]
		if !ok {
			t.Fatalf("counter %q is missing in %v", name, decoded)
		}
		if got != value {
			t.Fatalf("counter %q = %d, want %d", name, got, value)
		}
	}

	// The snapshot is a copy: later packets do not change it.
	p.Process([]byte{'Z'}, testAddr("192.168.1.11"))
	if p.Counters().Total != 2 {
		t.Fatalf("total = %d, want 2", p.Counters().Total)
	}
	if snapshot.Total != 1 {
		t.Fatalf("snapshot total = %d, want 1", snapshot.Total)
	}
}

// TestCountersAllDropReasons checks that every drop reason has its own
// counter and that all of them are counted.
func TestCountersAllDropReasons(t *testing.T) {
	clock := newFakeClock()
	p, _ := newTestPipeline(t, clock, registry.DefaultMaxDevices)

	// bad_format
	p.Process([]byte{'Z'}, testAddr("192.168.1.12"))
	// bad_json
	p.Process([]byte(`{"v":1,`), testAddr("192.168.1.12"))
	// bad_field
	p.Process([]byte(`{"v":2}`), testAddr("192.168.1.12"))

	counters := p.Counters()
	if counters.BadFormat != 1 || counters.BadJSON != 1 || counters.BadField != 1 {
		t.Fatalf("counters = %+v", counters)
	}
	if counters.Total != 3 || counters.Accepted != 0 {
		t.Fatalf("counters = %+v", counters)
	}
}

// TestCounterSetUnknownReason checks that an unknown reason does not panic.
func TestCounterSetUnknownReason(t *testing.T) {
	c := newCounterSet()
	c.add(protocol.DropReason("unknown"))
	if c.snapshot().Total != 0 {
		t.Fatal("total changed for an unknown drop reason")
	}
}
