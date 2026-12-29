package web

import (
	"encoding/json"
	"net/http"
	"net/netip"
	"strings"
	"testing"

	"github.com/krowlink/chargemonitor/desktop/internal/config"
	"github.com/krowlink/chargemonitor/desktop/internal/crypto"
	"github.com/krowlink/chargemonitor/desktop/internal/receiver"
	"github.com/krowlink/chargemonitor/desktop/internal/registry"
)

// TestWithRealRegistryAndReceiver wires the web server to the real registry
// and the real receiver packages.
func TestWithRealRegistryAndReceiver(t *testing.T) {
	reg := registry.New(nil, registry.DefaultMaxDevices)
	pipe := receiver.New(reg, nil, nil)
	pub, priv, err := crypto.GenerateKeyPair()
	if err != nil {
		t.Fatalf("generate key pair: %v", err)
	}
	pipe.SetKeyPair(pub, priv)

	// A UDP port that is already taken makes the listener fail to bind; the
	// error must reach the dashboard.
	udpPort := freeUDPPort(t)
	blocker := receiver.NewListener(nil)
	if err := blocker.Start(udpPort); err != nil {
		t.Fatalf("blocker Start: %v", err)
	}
	t.Cleanup(blocker.Stop)

	listener := receiver.NewListener(func(data []byte, src netip.Addr) {
		pipe.Process(data, src)
	})
	if err := listener.Start(udpPort); err == nil {
		t.Fatal("the listener bound a port that was already taken")
	}
	t.Cleanup(listener.Stop)

	cfgSource := NewMutableConfig(Settings{
		UDPPort:          udpPort,
		HTTPPort:         freePort(t),
		DashboardAccess:  config.AccessLocalhost,
		RequireEncrypted: false,
		PublicKeyBase64:  crypto.EncodeKey(pub),
	})

	srv := New(reg, ReceiverStatus{Pipeline: pipe, Listener: listener}, cfgSource)
	if err := srv.Start(cfgSource.Settings()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(srv.Stop)

	resp, err := http.Get(srv.URL() + "/api/status")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()

	var raw map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		t.Fatalf("decode: %v", err)
	}

	errs, ok := raw["bind_errors"].([]any)
	if !ok {
		t.Fatalf("bind_errors = %v, want an array", raw["bind_errors"])
	}
	if len(errs) != 1 {
		t.Fatalf("len(bind_errors) = %d, want 1 (the UDP bind error): %v", len(errs), errs)
	}
	if !strings.Contains(errs[0].(string), "bind") {
		t.Errorf("bind_errors[0] = %v, want the UDP bind error", errs[0])
	}
}

// TestHTTPBindErrorReachesTheDashboard checks that a failed HTTP bind is
// reported by the status endpoint of the still-running server.
func TestHTTPBindErrorReachesTheDashboard(t *testing.T) {
	srv := New(newFakeDevices(), fakeStatus{}, fakeConfig{})
	port := freePort(t)
	if err := srv.Start(Settings{HTTPPort: port, DashboardAccess: config.AccessLocalhost}); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(srv.Stop)

	blocker := New(newFakeDevices(), fakeStatus{}, fakeConfig{})
	blockerPort := freePort(t)
	if err := blocker.Start(Settings{HTTPPort: blockerPort, DashboardAccess: config.AccessLocalhost}); err != nil {
		t.Fatalf("Start blocker: %v", err)
	}
	t.Cleanup(blocker.Stop)

	if err := srv.Restart(Settings{HTTPPort: blockerPort, DashboardAccess: config.AccessLocalhost}); err == nil {
		t.Fatal("Restart on an occupied port returned no error")
	}

	resp, err := http.Get(srv.URL() + "/api/status")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()

	var raw map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		t.Fatalf("decode: %v", err)
	}
	errs, ok := raw["bind_errors"].([]any)
	if !ok {
		t.Fatalf("bind_errors = %v, want an array", raw["bind_errors"])
	}
	if len(errs) != 1 {
		t.Fatalf("len(bind_errors) = %d, want 1 (the HTTP bind error): %v", len(errs), errs)
	}
	if !strings.Contains(errs[0].(string), "http listen") {
		t.Errorf("bind_errors[0] = %v, want the HTTP bind error", errs[0])
	}
}
