package web

import (
	"net/http"
	"strings"
	"testing"

	"github.com/krowlink/chargemonitor/desktop/internal/config"
)

func TestRestartKeepsServingOnTheSameAddress(t *testing.T) {
	srv := New(newFakeDevices(), fakeStatus{}, fakeConfig{})
	port := freePort(t)
	cfg := Settings{HTTPPort: port, DashboardAccess: config.AccessLocalhost}
	if err := srv.Start(cfg); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(srv.Stop)

	first := srv.URL()
	if err := srv.Restart(cfg); err != nil {
		t.Fatalf("Restart: %v", err)
	}
	if srv.URL() != first {
		t.Errorf("URL = %q, want %q", srv.URL(), first)
	}

	resp, err := http.Get(first + "/api/status")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200", resp.StatusCode)
	}
}

func TestRestartOnAFreePort(t *testing.T) {
	srv := New(newFakeDevices(), fakeStatus{}, fakeConfig{})
	port := freePort(t)
	if err := srv.Start(Settings{HTTPPort: port, DashboardAccess: config.AccessLocalhost}); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(srv.Stop)

	newPort := freePort(t)
	if err := srv.Restart(Settings{HTTPPort: newPort, DashboardAccess: config.AccessLocalhost}); err != nil {
		t.Fatalf("Restart: %v", err)
	}
	if !strings.Contains(srv.URL(), ":"+itoa(newPort)) {
		t.Errorf("URL = %q, want it to contain port %d", srv.URL(), newPort)
	}

	resp, err := http.Get(srv.URL() + "/api/status")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200", resp.StatusCode)
	}
}

func TestRestartKeepsTheOldServerOnABindError(t *testing.T) {
	srv := New(newFakeDevices(), fakeStatus{}, fakeConfig{})
	port := freePort(t)
	cfg := Settings{HTTPPort: port, DashboardAccess: config.AccessLocalhost}
	if err := srv.Start(cfg); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(srv.Stop)

	// Occupy another port so that the restart cannot bind it.
	blocker := New(newFakeDevices(), fakeStatus{}, fakeConfig{})
	blockerPort := freePort(t)
	if err := blocker.Start(Settings{HTTPPort: blockerPort, DashboardAccess: config.AccessLocalhost}); err != nil {
		t.Fatalf("Start blocker: %v", err)
	}
	t.Cleanup(blocker.Stop)

	err := srv.Restart(Settings{HTTPPort: blockerPort, DashboardAccess: config.AccessLocalhost})
	if err == nil {
		t.Fatal("Restart on an occupied port returned no error")
	}

	// The old server still serves.
	resp, err := http.Get(srv.URL() + "/api/status")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200", resp.StatusCode)
	}
}

func TestRestartSwitchesToLAN(t *testing.T) {
	srv := New(newFakeDevices(), fakeStatus{}, fakeConfig{})
	port := freePort(t)
	if err := srv.Start(Settings{HTTPPort: port, DashboardAccess: config.AccessLocalhost}); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(srv.Stop)

	if err := srv.Restart(Settings{HTTPPort: port, DashboardAccess: config.AccessLAN}); err != nil {
		t.Fatalf("Restart: %v", err)
	}
	if addr := srv.Addr(); addr != "0.0.0.0:"+itoa(port) {
		t.Errorf("Addr = %q, want 0.0.0.0:%d", addr, port)
	}
}
