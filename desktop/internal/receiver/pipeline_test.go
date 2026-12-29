package receiver

import (
	"encoding/base64"
	"encoding/json"
	"net/netip"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/krowlink/chargemonitor/desktop/internal/crypto"
	"github.com/krowlink/chargemonitor/desktop/internal/protocol"
	"github.com/krowlink/chargemonitor/desktop/internal/registry"
)

// fakeClock is a manually advanced clock.
type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func newFakeClock() *fakeClock {
	return &fakeClock{t: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)}
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

// testVector is the shared sealed box vector of testdata/protocol.
type testVector struct {
	PublicKey  string `json:"public_key"`
	PrivateKey string `json:"private_key"`
	Plaintext  string `json:"plaintext"`
	Ciphertext string `json:"ciphertext"`
	Datagram   string `json:"datagram"`
}

func loadVector(t *testing.T) testVector {
	t.Helper()
	path := filepath.Join("..", "..", "..", "testdata", "protocol", "sealed_box_vector.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read vector: %v", err)
	}
	var v testVector
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatalf("parse vector: %v", err)
	}
	return v
}

func decodeKey(t *testing.T, s string) [32]byte {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		t.Fatalf("decode key: %v", err)
	}
	var k [32]byte
	copy(k[:], raw)
	return k
}

func decodeB64(t *testing.T, s string) []byte {
	t.Helper()
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		t.Fatalf("decode base64: %v", err)
	}
	return b
}

// validPlaintext is a valid protocol v1 packet in plaintext form.
const validPlaintext = `{"v":1,"uid":"3f2c9a1e-7b44-4c1d-9a5e-0d2b6c8e1f10","name":"Pixel 7","level":73,"state":"charging","seq":1042,"interval":300}`

// otherPlaintext is a valid packet of a second device.
const otherPlaintext = `{"v":1,"uid":"11111111-2222-3333-4444-555555555555","name":"Tablet","level":10,"state":"discharging","seq":7,"interval":300}`

func testAddr(s string) netip.Addr {
	return netip.MustParseAddr(s)
}

// newTestPipeline creates a pipeline with a fake clock and a registry.
func newTestPipeline(t *testing.T, clock *fakeClock, maxDevices int) (*Pipeline, *registry.Registry) {
	t.Helper()
	reg := registry.New(clock.Now, maxDevices)
	return New(reg, clock.Now, nil), reg
}

// TestProcessAcceptsPlaintext checks that a valid plaintext packet is stored.
func TestProcessAcceptsPlaintext(t *testing.T) {
	clock := newFakeClock()
	p, reg := newTestPipeline(t, clock, registry.DefaultMaxDevices)

	outcome := p.Process([]byte(validPlaintext), testAddr("192.168.1.10"))
	if outcome != OutcomeAccepted {
		t.Fatalf("outcome = %q, want %q", outcome, OutcomeAccepted)
	}
	if reg.Len() != 1 {
		t.Fatalf("registry length = %d, want 1", reg.Len())
	}
	devices := reg.Snapshot()
	if devices[0].UID != "3f2c9a1e-7b44-4c1d-9a5e-0d2b6c8e1f10" {
		t.Fatalf("uid = %q", devices[0].UID)
	}
	if devices[0].Level != 73 || devices[0].State != protocol.StateCharging {
		t.Fatalf("unexpected device: %+v", devices[0])
	}
	if devices[0].SourceIP != testAddr("192.168.1.10") {
		t.Fatalf("source ip = %v", devices[0].SourceIP)
	}

	counters := p.Counters()
	if counters.Total != 1 || counters.Accepted != 1 {
		t.Fatalf("counters = %+v", counters)
	}
}

// TestProcessAcceptsSealedVector decrypts the shared sealed box vector.
func TestProcessAcceptsSealedVector(t *testing.T) {
	vector := loadVector(t)
	priv := decodeKey(t, vector.PrivateKey)
	pub := decodeKey(t, vector.PublicKey)
	if crypto.PublicFromPrivate(priv) != pub {
		t.Fatal("vector public key does not match the private key")
	}
	datagram := decodeB64(t, vector.Datagram)

	clock := newFakeClock()
	p, reg := newTestPipeline(t, clock, registry.DefaultMaxDevices)
	p.SetKeyPair(pub, priv)

	outcome := p.Process(datagram, testAddr("192.168.1.20"))
	if outcome != OutcomeAccepted {
		t.Fatalf("outcome = %q, want %q", outcome, OutcomeAccepted)
	}
	if reg.Len() != 1 {
		t.Fatalf("registry length = %d, want 1", reg.Len())
	}
	devices := reg.Snapshot()
	if devices[0].Name != "Pixel 7" || devices[0].Level != 73 {
		t.Fatalf("unexpected device: %+v", devices[0])
	}
}

// TestProcessAcceptsGeneratedSealedPacket seals a packet with the crypto
// package and feeds the result through the pipeline.
func TestProcessAcceptsGeneratedSealedPacket(t *testing.T) {
	pub, priv, err := crypto.GenerateKeyPair()
	if err != nil {
		t.Fatalf("generate key pair: %v", err)
	}
	sealed, err := crypto.Seal(pub, []byte(validPlaintext))
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	datagram := append([]byte{0x01}, sealed...)

	clock := newFakeClock()
	p, reg := newTestPipeline(t, clock, registry.DefaultMaxDevices)
	p.SetKeyPair(pub, priv)

	if outcome := p.Process(datagram, testAddr("192.168.1.30")); outcome != OutcomeAccepted {
		t.Fatalf("outcome = %q, want %q", outcome, OutcomeAccepted)
	}
	if reg.Len() != 1 {
		t.Fatalf("registry length = %d, want 1", reg.Len())
	}
}

// TestDropReasons walks through all eight drop reasons with real inputs.
func TestDropReasons(t *testing.T) {
	vector := loadVector(t)
	priv := decodeKey(t, vector.PrivateKey)
	pub := decodeKey(t, vector.PublicKey)

	// A sealed datagram that was sealed for a different key pair.
	otherPub, _, err := crypto.GenerateKeyPair()
	if err != nil {
		t.Fatalf("generate key pair: %v", err)
	}
	sealedForOther, err := crypto.Seal(otherPub, []byte(validPlaintext))
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	sealedForOtherDatagram := append([]byte{0x01}, sealedForOther...)

	oversized := make([]byte, protocol.MaxDatagramBytes+1)
	copy(oversized, []byte(`{"pad":"`))
	for i := len(`{"pad":"`); i < len(oversized)-1; i++ {
		oversized[i] = 'a'
	}
	oversized[len(oversized)-1] = '}'

	badFormat := append([]byte{'Z'}, []byte(validPlaintext)...)
	badJSON := []byte(`{"v":1,"uid":"3f2c9a1e-7b44-4c1d-9a5e-0d2b6c8e1f10","name":"Pixel 7",`)
	badField := []byte(`{"v":1,"uid":"3f2c9a1e-7b44-4c1d-9a5e-0d2b6c8e1f10","name":"Pixel 7","level":101,"state":"charging","seq":1042,"interval":300}`)

	tests := []struct {
		name    string
		data    []byte
		setup   func(p *Pipeline)
		want    Outcome
		counter func(Counters) int64
		// wantRegistry is the expected number of stored devices after the
		// test case.
		wantRegistry int
	}{
		{
			name:    "rate_limited",
			data:    []byte(validPlaintext),
			setup:   nil,
			want:    Outcome(protocol.DropRateLimited),
			counter: func(c Counters) int64 { return c.RateLimited },
			// The burst that fills the bucket is accepted and stored.
			wantRegistry: 1,
		},
		{
			name:    "too_large",
			data:    oversized,
			setup:   nil,
			want:    Outcome(protocol.DropTooLarge),
			counter: func(c Counters) int64 { return c.TooLarge },
		},
		{
			name:    "bad_format",
			data:    badFormat,
			setup:   nil,
			want:    Outcome(protocol.DropBadFormat),
			counter: func(c Counters) int64 { return c.BadFormat },
		},
		{
			name:    "plaintext_rejected",
			data:    []byte(validPlaintext),
			setup:   func(p *Pipeline) { p.SetRequireEncrypted(true) },
			want:    Outcome(protocol.DropPlaintextRejected),
			counter: func(c Counters) int64 { return c.PlaintextRejected },
		},
		{
			name:    "decrypt_failed",
			data:    sealedForOtherDatagram,
			setup:   func(p *Pipeline) { p.SetKeyPair(pub, priv) },
			want:    Outcome(protocol.DropDecryptFailed),
			counter: func(c Counters) int64 { return c.DecryptFailed },
		},
		{
			name:    "bad_json",
			data:    badJSON,
			setup:   nil,
			want:    Outcome(protocol.DropBadJSON),
			counter: func(c Counters) int64 { return c.BadJSON },
		},
		{
			name:    "bad_field",
			data:    badField,
			setup:   nil,
			want:    Outcome(protocol.DropBadField),
			counter: func(c Counters) int64 { return c.BadField },
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			clock := newFakeClock()
			p, reg := newTestPipeline(t, clock, registry.DefaultMaxDevices)
			if tc.setup != nil {
				tc.setup(p)
			}
			if tc.name == "rate_limited" {
				// Exhaust the burst of the source IP first.
				for i := 0; i < RateLimitBurst; i++ {
					p.Process([]byte(validPlaintext), testAddr("192.168.1.40"))
				}
			}
			outcome := p.Process(tc.data, testAddr("192.168.1.40"))
			if outcome != tc.want {
				t.Fatalf("outcome = %q, want %q", outcome, tc.want)
			}
			if got := tc.counter(p.Counters()); got != 1 {
				t.Fatalf("counter = %d, want 1", got)
			}
			if reg.Len() != tc.wantRegistry {
				t.Fatalf("registry length = %d, want %d", reg.Len(), tc.wantRegistry)
			}
		})
	}
}

// TestDropRegistryFull fills the registry with online devices and checks that
// a new device is dropped with registry_full.
func TestDropRegistryFull(t *testing.T) {
	clock := newFakeClock()
	p, reg := newTestPipeline(t, clock, 1)

	if outcome := p.Process([]byte(validPlaintext), testAddr("192.168.1.50")); outcome != OutcomeAccepted {
		t.Fatalf("outcome = %q, want %q", outcome, OutcomeAccepted)
	}
	outcome := p.Process([]byte(otherPlaintext), testAddr("192.168.1.50"))
	if outcome != Outcome(protocol.DropRegistryFull) {
		t.Fatalf("outcome = %q, want %q", outcome, Outcome(protocol.DropRegistryFull))
	}
	if reg.Len() != 1 {
		t.Fatalf("registry length = %d, want 1", reg.Len())
	}
	if p.Counters().RegistryFull != 1 {
		t.Fatalf("registry_full counter = %d, want 1", p.Counters().RegistryFull)
	}
}

// TestRegistryEviction checks that an offline entry is evicted instead of
// dropping the packet.
func TestRegistryEviction(t *testing.T) {
	clock := newFakeClock()
	p, reg := newTestPipeline(t, clock, 1)

	if outcome := p.Process([]byte(validPlaintext), testAddr("192.168.1.60")); outcome != OutcomeAccepted {
		t.Fatalf("outcome = %q, want %q", outcome, OutcomeAccepted)
	}
	// The device is offline after 3 x 300 s.
	clock.Advance(1000 * time.Second)
	if outcome := p.Process([]byte(otherPlaintext), testAddr("192.168.1.60")); outcome != OutcomeAccepted {
		t.Fatalf("outcome = %q, want %q", outcome, OutcomeAccepted)
	}
	if reg.Len() != 1 {
		t.Fatalf("registry length = %d, want 1", reg.Len())
	}
	devices := reg.Snapshot()
	if devices[0].UID != "11111111-2222-3333-4444-555555555555" {
		t.Fatalf("uid = %q, want the new device", devices[0].UID)
	}
}

// TestRequireEncryptedToggledAtRuntime switches the gate on and off while
// the pipeline runs.
func TestRequireEncryptedToggledAtRuntime(t *testing.T) {
	clock := newFakeClock()
	p, reg := newTestPipeline(t, clock, registry.DefaultMaxDevices)

	if outcome := p.Process([]byte(validPlaintext), testAddr("192.168.1.70")); outcome != OutcomeAccepted {
		t.Fatalf("outcome = %q, want %q", outcome, OutcomeAccepted)
	}
	p.SetRequireEncrypted(true)
	if !p.RequireEncrypted() {
		t.Fatal("RequireEncrypted() = false, want true")
	}
	if outcome := p.Process([]byte(otherPlaintext), testAddr("192.168.1.70")); outcome != Outcome(protocol.DropPlaintextRejected) {
		t.Fatalf("outcome = %q, want %q", outcome, Outcome(protocol.DropPlaintextRejected))
	}
	if reg.Len() != 1 {
		t.Fatalf("registry length = %d, want 1", reg.Len())
	}
	p.SetRequireEncrypted(false)
	if outcome := p.Process([]byte(otherPlaintext), testAddr("192.168.1.70")); outcome != OutcomeAccepted {
		t.Fatalf("outcome = %q, want %q", outcome, OutcomeAccepted)
	}
	if reg.Len() != 2 {
		t.Fatalf("registry length = %d, want 2", reg.Len())
	}
}

// TestKeyPairSwappedAtRuntime replaces the key pair while the pipeline runs.
func TestKeyPairSwappedAtRuntime(t *testing.T) {
	vector := loadVector(t)
	priv := decodeKey(t, vector.PrivateKey)
	pub := decodeKey(t, vector.PublicKey)

	newPub, newPriv, err := crypto.GenerateKeyPair()
	if err != nil {
		t.Fatalf("generate key pair: %v", err)
	}
	sealedNew, err := crypto.Seal(newPub, []byte(validPlaintext))
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	newDatagram := append([]byte{0x01}, sealedNew...)

	clock := newFakeClock()
	p, reg := newTestPipeline(t, clock, registry.DefaultMaxDevices)

	// Without a key pair the sealed packet cannot be opened.
	if outcome := p.Process(newDatagram, testAddr("192.168.1.80")); outcome != Outcome(protocol.DropDecryptFailed) {
		t.Fatalf("outcome = %q, want %q", outcome, Outcome(protocol.DropDecryptFailed))
	}

	p.SetKeyPair(pub, priv)
	if !p.HasKey() {
		t.Fatal("HasKey() = false, want true")
	}
	// The old key pair cannot open the new packet.
	if outcome := p.Process(newDatagram, testAddr("192.168.1.80")); outcome != Outcome(protocol.DropDecryptFailed) {
		t.Fatalf("outcome = %q, want %q", outcome, Outcome(protocol.DropDecryptFailed))
	}

	p.SetKeyPair(newPub, newPriv)
	if outcome := p.Process(newDatagram, testAddr("192.168.1.80")); outcome != OutcomeAccepted {
		t.Fatalf("outcome = %q, want %q", outcome, OutcomeAccepted)
	}
	if reg.Len() != 1 {
		t.Fatalf("registry length = %d, want 1", reg.Len())
	}
}

// TestEventCallback checks that the callback receives every outcome.
func TestEventCallback(t *testing.T) {
	vector := loadVector(t)
	priv := decodeKey(t, vector.PrivateKey)
	pub := decodeKey(t, vector.PublicKey)

	var mu sync.Mutex
	var events []Outcome

	clock := newFakeClock()
	reg := registry.New(clock.Now, registry.DefaultMaxDevices)
	p := New(reg, clock.Now, func(src netip.Addr, outcome Outcome) {
		mu.Lock()
		defer mu.Unlock()
		events = append(events, outcome)
	})
	p.SetKeyPair(pub, priv)

	p.Process([]byte(validPlaintext), testAddr("192.168.1.90"))
	p.Process([]byte{'Z'}, testAddr("192.168.1.90"))
	p.Process([]byte(validPlaintext), testAddr("192.168.1.90"))

	mu.Lock()
	defer mu.Unlock()
	want := []Outcome{OutcomeAccepted, Outcome(protocol.DropBadFormat), OutcomeAccepted}
	if len(events) != len(want) {
		t.Fatalf("events = %v, want %v", events, want)
	}
	for i := range want {
		if events[i] != want[i] {
			t.Fatalf("events = %v, want %v", events, want)
		}
	}
}

// TestConcurrentSettingsAndProcessing checks that the runtime settings can be
// changed while packets are processed. Run with -race.
func TestConcurrentSettingsAndProcessing(t *testing.T) {
	clock := newFakeClock()
	reg := registry.New(clock.Now, registry.DefaultMaxDevices)
	p := New(reg, clock.Now, nil)

	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				p.Process([]byte(validPlaintext), testAddr("192.168.1.100"))
			}
		}(i)
	}
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				p.SetRequireEncrypted(j%2 == 0)
				pub, priv, err := crypto.GenerateKeyPair()
				if err != nil {
					return
				}
				p.SetKeyPair(pub, priv)
				_ = p.Counters()
				_ = p.RequireEncrypted()
			}
		}()
	}
	wg.Wait()
}
