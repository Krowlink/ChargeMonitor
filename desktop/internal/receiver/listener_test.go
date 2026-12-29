package receiver

import (
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/krowlink/chargemonitor/desktop/internal/crypto"
	"github.com/krowlink/chargemonitor/desktop/internal/protocol"
	"github.com/krowlink/chargemonitor/desktop/internal/registry"
)

// waitFor polls cond until it is true or the timeout expires.
func waitFor(t *testing.T, timeout time.Duration, cond func() bool) bool {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return true
		}
		time.Sleep(5 * time.Millisecond)
	}
	return cond()
}

// sendUDP sends a datagram to 127.0.0.1:<port>.
func sendUDP(t *testing.T, port int, data []byte) {
	t.Helper()
	conn, err := net.Dial("udp4", netip.AddrPortFrom(netip.AddrFrom4([4]byte{127, 0, 0, 1}), uint16(port)).String())
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()
	if _, err := conn.Write(data); err != nil {
		t.Fatalf("write: %v", err)
	}
}

// freePort returns a UDP port that is currently free.
func freePort(t *testing.T) int {
	t.Helper()
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer conn.Close()
	return conn.LocalAddr().(*net.UDPAddr).Port
}

func TestListenerReceivesDatagram(t *testing.T) {
	type received struct {
		data []byte
		src  netip.Addr
	}
	got := make(chan received, 4)

	l := NewListener(func(data []byte, src netip.Addr) {
		got <- received{data: append([]byte(nil), data...), src: src}
	})
	if err := l.Start(0); err != nil {
		t.Fatalf("start: %v", err)
	}
	defer l.Stop()

	port := l.Port()
	if port == 0 {
		t.Fatal("Port() reported 0 after a successful start")
	}

	sendUDP(t, port, []byte(`{"v":1}`))

	select {
	case r := <-got:
		if string(r.data) != `{"v":1}` {
			t.Fatalf("unexpected payload %q", r.data)
		}
		if !r.src.Is4() {
			t.Fatalf("unexpected source address %v", r.src)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no datagram received")
	}
}

func TestListenerDetectsOversizedDatagram(t *testing.T) {
	sizes := make(chan int, 4)
	l := NewListener(func(data []byte, src netip.Addr) {
		sizes <- len(data)
	})
	if err := l.Start(0); err != nil {
		t.Fatalf("start: %v", err)
	}
	defer l.Stop()

	// One byte more than the largest accepted datagram.
	sendUDP(t, l.Port(), make([]byte, protocol.MaxDatagramBytes+1))

	select {
	case n := <-sizes:
		if n != protocol.MaxDatagramBytes+1 {
			t.Fatalf("datagram was truncated to %d bytes", n)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no datagram received")
	}
}

func TestListenerRebind(t *testing.T) {
	got := make(chan int, 4)
	l := NewListener(func(data []byte, src netip.Addr) {
		got <- len(data)
	})
	if err := l.Start(0); err != nil {
		t.Fatalf("start: %v", err)
	}
	defer l.Stop()

	oldPort := l.Port()
	newPort := freePort(t)
	if err := l.Rebind(newPort); err != nil {
		t.Fatalf("rebind: %v", err)
	}
	if l.Port() != newPort {
		t.Fatalf("Port() = %d, want %d", l.Port(), newPort)
	}
	if l.LastError() != nil {
		t.Fatalf("LastError() = %v, want nil", l.LastError())
	}

	sendUDP(t, newPort, []byte("x"))
	select {
	case <-got:
	case <-time.After(2 * time.Second):
		t.Fatal("no datagram received on the new port")
	}

	// The old socket is closed, so a datagram sent there is not delivered.
	sendUDP(t, oldPort, []byte("y"))
	select {
	case n := <-got:
		t.Fatalf("datagram received on the old port (%d bytes)", n)
	case <-time.After(200 * time.Millisecond):
	}
}

func TestListenerRebindFailureKeepsOldSocket(t *testing.T) {
	got := make(chan int, 4)
	l := NewListener(func(data []byte, src netip.Addr) {
		got <- len(data)
	})
	if err := l.Start(0); err != nil {
		t.Fatalf("start: %v", err)
	}
	defer l.Stop()

	port := l.Port()

	// Occupy a port and try to rebind to it.
	blocker, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer blocker.Close()
	busy := blocker.LocalAddr().(*net.UDPAddr).Port

	if err := l.Rebind(busy); err == nil {
		t.Fatal("rebind to a busy port succeeded, want an error")
	}
	if l.LastError() == nil {
		t.Fatal("LastError() = nil after a failed rebind")
	}
	if l.Port() != port {
		t.Fatalf("Port() = %d after a failed rebind, want %d", l.Port(), port)
	}

	// The old socket still works.
	sendUDP(t, port, []byte("z"))
	select {
	case <-got:
	case <-time.After(2 * time.Second):
		t.Fatal("the old socket stopped working after a failed rebind")
	}
}

func TestListenerStartTwiceFails(t *testing.T) {
	l := NewListener(func(data []byte, src netip.Addr) {})
	if err := l.Start(0); err != nil {
		t.Fatalf("start: %v", err)
	}
	defer l.Stop()
	if err := l.Start(0); err == nil {
		t.Fatal("the second Start succeeded, want an error")
	}
}

func TestListenerStartOnBusyPortFails(t *testing.T) {
	blocker, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer blocker.Close()
	busy := blocker.LocalAddr().(*net.UDPAddr).Port

	l := NewListener(func(data []byte, src netip.Addr) {})
	if err := l.Start(busy); err == nil {
		l.Stop()
		t.Fatal("start on a busy port succeeded, want an error")
	}
	if l.LastError() == nil {
		t.Fatal("LastError() = nil after a failed start")
	}
	if l.Port() != 0 {
		t.Fatalf("Port() = %d after a failed start, want 0", l.Port())
	}
}

// TestListenerIntegrationPipeline starts a listener wired to a pipeline and a
// registry and sends real UDP datagrams to it.
func TestListenerIntegrationPipeline(t *testing.T) {
	reg := registry.New(nil, registry.DefaultMaxDevices)
	pipe := New(reg, nil, nil)

	pub, priv, err := crypto.GenerateKeyPair()
	if err != nil {
		t.Fatalf("generate key pair: %v", err)
	}
	pipe.SetKeyPair(pub, priv)

	l := NewListener(func(data []byte, src netip.Addr) {
		pipe.Process(data, src)
	})
	if err := l.Start(0); err != nil {
		t.Fatalf("start: %v", err)
	}
	defer l.Stop()

	port := l.Port()

	plaintext := []byte(`{"v":1,"uid":"3f2c9a1e-7b44-4c1d-9a5e-0d2b6c8e1f10","name":"Pixel 7","level":73,"state":"charging","seq":1,"interval":300}`)
	sendUDP(t, port, plaintext)

	sealed, err := crypto.Seal(pub, []byte(`{"v":1,"uid":"11111111-2222-4333-8444-555555555555","name":"Sealed Phone","level":42,"state":"discharging","seq":1,"interval":300}`))
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	sealedDatagram := append([]byte{0x01}, sealed...)
	sendUDP(t, port, sealedDatagram)

	if !waitFor(t, 2*time.Second, func() bool { return reg.Len() == 2 }) {
		t.Fatalf("registry holds %d devices, want 2", reg.Len())
	}

	devices := reg.Snapshot()
	if len(devices) != 2 {
		t.Fatalf("snapshot holds %d devices, want 2", len(devices))
	}
	names := map[string]bool{}
	for _, d := range devices {
		names[d.Name] = true
		if !d.SourceIP.Is4() {
			t.Fatalf("device %s has a non-IPv4 source address %v", d.Name, d.SourceIP)
		}
	}
	if !names["Pixel 7"] {
		t.Fatal("the plaintext device is missing from the registry")
	}
	if !names["Sealed Phone"] {
		t.Fatal("the sealed device is missing from the registry")
	}

	counters := pipe.Counters()
	if counters.Accepted != 2 {
		t.Fatalf("accepted counter = %d, want 2", counters.Accepted)
	}
	if counters.Total != 2 {
		t.Fatalf("total counter = %d, want 2", counters.Total)
	}
}

// TestListenerIntegrationPipelineDrops checks that an oversized datagram is
// counted as too_large instead of being truncated.
func TestListenerIntegrationPipelineDrops(t *testing.T) {
	reg := registry.New(nil, registry.DefaultMaxDevices)
	pipe := New(reg, nil, nil)

	l := NewListener(func(data []byte, src netip.Addr) {
		pipe.Process(data, src)
	})
	if err := l.Start(0); err != nil {
		t.Fatalf("start: %v", err)
	}
	defer l.Stop()

	oversized := make([]byte, protocol.MaxDatagramBytes+1)
	copy(oversized, []byte(`{"v":1,"uid":"3f2c9a1e-7b44-4c1d-9a5e-0d2b6c8e1f10"}`))
	sendUDP(t, l.Port(), oversized)

	if !waitFor(t, 2*time.Second, func() bool { return pipe.Counters().TooLarge == 1 }) {
		t.Fatalf("too_large counter = %d, want 1", pipe.Counters().TooLarge)
	}
	if reg.Len() != 0 {
		t.Fatalf("the registry holds %d devices, want 0", reg.Len())
	}
}
