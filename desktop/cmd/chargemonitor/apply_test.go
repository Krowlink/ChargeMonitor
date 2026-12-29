package main

import (
	"log"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/krowlink/chargemonitor/desktop/internal/config"
	"github.com/krowlink/chargemonitor/desktop/internal/crypto"
	"github.com/krowlink/chargemonitor/desktop/internal/receiver"
	"github.com/krowlink/chargemonitor/desktop/internal/registry"
	"github.com/krowlink/chargemonitor/desktop/internal/web"
)

// testLogger returns a logger that writes to the test output.
func testLogger(t *testing.T) *log.Logger {
	t.Helper()
	return log.New(os.Stderr, "chargemonitor-test: ", 0)
}

// freePort returns a TCP port that is currently free.
func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

// itoa formats an int as a decimal string.
func itoa(v int) string { return strconv.Itoa(v) }

// freeUDPPort returns a UDP port that is currently free.
func freeUDPPort(t *testing.T) int {
	t.Helper()
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen udp: %v", err)
	}
	defer conn.Close()
	return conn.LocalAddr().(*net.UDPAddr).Port
}

// testApplier wires an applier to a temporary configuration file, a
// pipeline, a UDP listener and a dashboard server.
//
// It returns the applier and the configuration path.
func testApplier(t *testing.T) (*applier, string, *receiver.Pipeline, *receiver.Listener) {
	t.Helper()

	cfgPath := filepath.Join(t.TempDir(), "config.json")
	cfg, err := config.Default()
	if err != nil {
		t.Fatalf("config.Default: %v", err)
	}
	cfg.UDPPort = freeUDPPort(t)
	cfg.HTTPPort = freePort(t)
	cfg.DashboardAccess = config.AccessLocalhost
	if err := config.Save(cfgPath, cfg); err != nil {
		t.Fatalf("config.Save: %v", err)
	}

	reg := registry.New(nil, registry.DefaultMaxDevices)
	pipe := receiver.New(reg, nil, nil)
	pub, priv, err := crypto.GenerateKeyPair()
	if err != nil {
		t.Fatalf("generate key pair: %v", err)
	}
	pipe.SetKeyPair(pub, priv)

	listener := receiver.NewListener(func(data []byte, src netip.Addr) {
		pipe.Process(data, src)
	})
	if err := listener.Start(cfg.UDPPort); err != nil {
		t.Fatalf("listener.Start: %v", err)
	}
	t.Cleanup(listener.Stop)

	settings := web.NewMutableConfig(settingsOf(cfg))
	srv := web.New(reg, web.ReceiverStatus{Pipeline: pipe, Listener: listener}, settings)
	if err := srv.Start(settings.Settings()); err != nil {
		t.Fatalf("srv.Start: %v", err)
	}
	t.Cleanup(srv.Stop)

	a := newApplier(testLogger(t), cfgPath, cfg, pipe, listener, srv, settings)
	return a, cfgPath, pipe, listener
}

// TestApplySettingsRollsBackWhenTheHTTPPortIsTaken checks that a failing
// change leaves the previous settings active.
//
// The HTTP port of the new configuration is occupied by another server, so
// the change fails. The UDP port and the "accept only encrypted" mode must
// be rolled back, and the configuration file must keep the old values.
func TestApplySettingsRollsBackWhenTheHTTPPortIsTaken(t *testing.T) {
	a, cfgPath, pipe, listener := testApplier(t)

	old := a.Config()

	// Occupy another port so that the new HTTP port cannot be bound.
	blocker, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer blocker.Close()
	takenPort := blocker.Addr().(*net.TCPAddr).Port

	newCfg := old
	newCfg.UDPPort = freeUDPPort(t)
	newCfg.HTTPPort = takenPort
	newCfg.RequireEncrypted = true

	err = a.ApplySettings(old, newCfg)
	if err == nil {
		t.Fatal("ApplySettings on an occupied port returned no error")
	}
	if !strings.Contains(err.Error(), "cannot serve the dashboard") {
		t.Errorf("error = %v, want it to mention the dashboard", err)
	}

	// The UDP port is back on the old value.
	if got := listener.Port(); got != old.UDPPort {
		t.Errorf("the listener port = %d, want %d (the old port)", got, old.UDPPort)
	}

	// The "accept only encrypted" mode is back on the old value.
	if pipe.RequireEncrypted() != old.RequireEncrypted {
		t.Errorf("require_encrypted = %v, want %v (the old value)",
			pipe.RequireEncrypted(), old.RequireEncrypted)
	}

	// The configuration file still holds the old values.
	saved, _, err := config.Load(cfgPath)
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	if saved.UDPPort != old.UDPPort {
		t.Errorf("the saved udp_port = %d, want %d", saved.UDPPort, old.UDPPort)
	}
	if saved.HTTPPort != old.HTTPPort {
		t.Errorf("the saved http_port = %d, want %d", saved.HTTPPort, old.HTTPPort)
	}
	if saved.RequireEncrypted != old.RequireEncrypted {
		t.Errorf("the saved require_encrypted = %v, want %v",
			saved.RequireEncrypted, old.RequireEncrypted)
	}

	// The applier still reports the old configuration.
	if got := a.Config(); got.HTTPPort != old.HTTPPort || got.RequireEncrypted != old.RequireEncrypted {
		t.Errorf("the applier reports %+v, want the old configuration", got)
	}
}

// TestApplySettingsKeepsTheOldSettingsWhenTheUDPPortIsTaken checks that a
// failing UDP rebind leaves the previous settings active.
func TestApplySettingsKeepsTheOldSettingsWhenTheUDPPortIsTaken(t *testing.T) {
	a, cfgPath, pipe, listener := testApplier(t)

	old := a.Config()

	// Occupy a UDP port so that the rebind fails. The blocker binds
	// 0.0.0.0 with udp4, exactly like the listener does, so that the two
	// sockets collide.
	blocker, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
	if err != nil {
		t.Fatalf("listen udp: %v", err)
	}
	defer blocker.Close()
	takenPort := blocker.LocalAddr().(*net.UDPAddr).Port

	newCfg := old
	newCfg.UDPPort = takenPort
	newCfg.RequireEncrypted = true

	err = a.ApplySettings(old, newCfg)
	if err == nil {
		t.Fatal("ApplySettings on an occupied UDP port returned no error")
	}

	if got := listener.Port(); got != old.UDPPort {
		t.Errorf("the listener port = %d, want %d (the old port)", got, old.UDPPort)
	}
	if pipe.RequireEncrypted() != old.RequireEncrypted {
		t.Errorf("require_encrypted = %v, want %v (the old value)",
			pipe.RequireEncrypted(), old.RequireEncrypted)
	}

	saved, _, err := config.Load(cfgPath)
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	if saved.UDPPort != old.UDPPort {
		t.Errorf("the saved udp_port = %d, want %d", saved.UDPPort, old.UDPPort)
	}
}

// TestApplySettingsPersistsTheNewConfiguration checks that a successful
// change is written to the configuration file and reaches the pipeline.
func TestApplySettingsPersistsTheNewConfiguration(t *testing.T) {
	a, cfgPath, pipe, listener := testApplier(t)

	old := a.Config()
	newCfg := old
	newCfg.RequireEncrypted = true
	newUDPPort := freeUDPPort(t)
	newCfg.UDPPort = newUDPPort

	if err := a.ApplySettings(old, newCfg); err != nil {
		t.Fatalf("ApplySettings: %v", err)
	}

	if !pipe.RequireEncrypted() {
		t.Error("the pipeline does not reject plaintext packets")
	}
	if got := listener.Port(); got != newUDPPort {
		t.Errorf("the listener port = %d, want %d", got, newUDPPort)
	}

	saved, _, err := config.Load(cfgPath)
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	if !saved.RequireEncrypted {
		t.Error("the saved configuration does not require encrypted packets")
	}
	if saved.UDPPort != newUDPPort {
		t.Errorf("the saved udp_port = %d, want %d", saved.UDPPort, newUDPPort)
	}
}

// TestRestartHTTPGoesBackToTheOldAddress checks that a failing restart
// restores the previous settings.
//
// The new HTTP port is free while the settings are applied and is taken
// afterwards, so that the restart itself fails.
func TestRestartHTTPGoesBackToTheOldAddress(t *testing.T) {
	a, cfgPath, pipe, _ := testApplier(t)

	old := a.Config()

	newCfg := old
	newCfg.HTTPPort = freePort(t)
	newCfg.RequireEncrypted = true

	if err := a.ApplySettings(old, newCfg); err != nil {
		t.Fatalf("ApplySettings: %v", err)
	}

	// Occupy the new port so that the restart cannot bind it.
	blocker, err := net.Listen("tcp", "127.0.0.1:"+itoa(newCfg.HTTPPort))
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer blocker.Close()

	if err := a.RestartHTTP(newCfg); err == nil {
		t.Fatal("RestartHTTP on an occupied port returned no error")
	}

	// The old settings are back.
	if got := a.Config(); got.HTTPPort != old.HTTPPort {
		t.Errorf("the applier reports http_port = %d, want %d", got.HTTPPort, old.HTTPPort)
	}
	if pipe.RequireEncrypted() != old.RequireEncrypted {
		t.Errorf("require_encrypted = %v, want %v", pipe.RequireEncrypted(), old.RequireEncrypted)
	}

	saved, _, err := config.Load(cfgPath)
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	if saved.HTTPPort != old.HTTPPort {
		t.Errorf("the saved http_port = %d, want %d", saved.HTTPPort, old.HTTPPort)
	}
	if saved.RequireEncrypted != old.RequireEncrypted {
		t.Errorf("the saved require_encrypted = %v, want %v",
			saved.RequireEncrypted, old.RequireEncrypted)
	}
}

// TestRegenerateKeyInstallsAndPersistsTheNewKey checks that a new key pair
// is installed in the pipeline and written to the configuration file.
func TestRegenerateKeyInstallsAndPersistsTheNewKey(t *testing.T) {
	a, cfgPath, pipe, _ := testApplier(t)

	old := a.Config()
	oldPub, err := old.PublicKey()
	if err != nil {
		t.Fatalf("old.PublicKey: %v", err)
	}

	pub, fingerprint, err := a.RegenerateKey()
	if err != nil {
		t.Fatalf("RegenerateKey: %v", err)
	}
	if pub == "" || fingerprint == "" {
		t.Fatalf("RegenerateKey returned %q and %q, want a public key and a fingerprint", pub, fingerprint)
	}

	decoded, err := crypto.ParsePublicKey(pub)
	if err != nil {
		t.Fatalf("the public key is not valid base64: %v", err)
	}
	if decoded == oldPub {
		t.Error("the new public key is the old one")
	}
	if fingerprint != crypto.Fingerprint(decoded) {
		t.Errorf("fingerprint = %q, want %q", fingerprint, crypto.Fingerprint(decoded))
	}
	if !pipe.HasKey() {
		t.Error("the pipeline has no key pair")
	}

	saved, _, err := config.Load(cfgPath)
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	savedPub, err := saved.PublicKey()
	if err != nil {
		t.Fatalf("saved.PublicKey: %v", err)
	}
	if savedPub != decoded {
		t.Error("the saved public key is not the new one")
	}
}
