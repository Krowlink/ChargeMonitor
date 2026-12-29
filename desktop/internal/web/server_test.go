package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/krowlink/chargemonitor/desktop/internal/config"
	"github.com/krowlink/chargemonitor/desktop/internal/crypto"
	"github.com/krowlink/chargemonitor/desktop/internal/receiver"
	"github.com/krowlink/chargemonitor/desktop/internal/registry"
)

// fakeDevices is a DeviceSource returning a mutable snapshot.
type fakeDevices struct {
	mu      sync.Mutex
	devices []registry.Device
}

// newFakeDevices returns a DeviceSource holding the given devices.
func newFakeDevices(devices ...registry.Device) *fakeDevices {
	return &fakeDevices{devices: devices}
}

func (f *fakeDevices) Snapshot() []registry.Device {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]registry.Device, len(f.devices))
	copy(out, f.devices)
	return out
}

// Remove deletes a device from the snapshot.
func (f *fakeDevices) Remove(uid string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, d := range f.devices {
		if d.UID == uid {
			f.devices = append(f.devices[:i], f.devices[i+1:]...)
			return true
		}
	}
	return false
}

// fakeStatus is a StatusSource returning fixed values.
type fakeStatus struct {
	counters receiver.Counters
	udpErr   string
}

func (f fakeStatus) Counters() receiver.Counters { return f.counters }
func (f fakeStatus) UDPBindError() string        { return f.udpErr }

// fakeConfig is a ConfigSource returning fixed settings.
type fakeConfig struct {
	settings Settings
}

func (f fakeConfig) Settings() Settings { return f.settings }

// testKey returns a deterministic public key and its base64 encoding.
func testKey(t *testing.T) (string, string) {
	t.Helper()
	pub, _, err := crypto.GenerateKeyPair()
	if err != nil {
		t.Fatalf("generate key pair: %v", err)
	}
	encoded := crypto.EncodeKey(pub)
	return encoded, crypto.Fingerprint(pub)
}

// newTestServer returns a server wired to fakes together with an httptest
// server serving the same handler.
func newTestServer(t *testing.T, devices []registry.Device, status fakeStatus, cfg Settings) *httptest.Server {
	t.Helper()
	srv := New(newFakeDevices(devices...), status, fakeConfig{settings: cfg})
	ts := httptest.NewServer(srv.handler())
	t.Cleanup(ts.Close)
	return ts
}

func TestDevicesJSONShape(t *testing.T) {
	lastSeen := time.Unix(1_700_000_000, 0)
	devices := []registry.Device{
		{
			UID:              "a-uid",
			DisplayName:      "Pixel a-uid",
			Name:             "Pixel",
			Level:            42,
			State:            "charging",
			Online:           true,
			SourceIP:         netip.MustParseAddr("192.168.1.10"),
			LastSeen:         lastSeen,
			SecondsSinceSeen: 7,
		},
	}

	ts := newTestServer(t, devices, fakeStatus{}, Settings{})
	resp, err := http.Get(ts.URL + "/api/devices")
	if err != nil {
		t.Fatalf("GET /api/devices: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	if cc := resp.Header.Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", cc)
	}
	if nosniff := resp.Header.Get("X-Content-Type-Options"); nosniff != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q, want nosniff", nosniff)
	}

	var raw []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(raw) != 1 {
		t.Fatalf("len(devices) = %d, want 1", len(raw))
	}

	want := map[string]any{
		"uid":                "a-uid",
		"display_name":       "Pixel a-uid",
		"name":               "Pixel",
		"level":              float64(42),
		"state":              "charging",
		"online":             true,
		"source_ip":          "192.168.1.10",
		"last_seen_unix":     float64(lastSeen.Unix()),
		"seconds_since_seen": float64(7),
	}
	got := raw[0]
	if len(got) != len(want) {
		t.Errorf("field count = %d, want %d: %v", len(got), len(want), got)
	}
	for key, value := range want {
		if got[key] != value {
			t.Errorf("field %q = %v, want %v", key, got[key], value)
		}
	}
}

func TestDevicesEmptyList(t *testing.T) {
	ts := newTestServer(t, nil, fakeStatus{}, Settings{})
	resp, err := http.Get(ts.URL + "/api/devices")
	if err != nil {
		t.Fatalf("GET /api/devices: %v", err)
	}
	defer resp.Body.Close()

	var raw []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if raw == nil {
		t.Error("devices = null, want an empty array")
	}
	if len(raw) != 0 {
		t.Errorf("len(devices) = %d, want 0", len(raw))
	}
}

func TestStatusJSONShape(t *testing.T) {
	publicKey, fingerprint := testKey(t)
	counters := receiver.Counters{Total: 10, Accepted: 7, RateLimited: 1, BadJSON: 2}
	cfg := Settings{
		UDPPort:          8888,
		HTTPPort:         8080,
		DashboardAccess:  config.AccessLocalhost,
		RequireEncrypted: true,
		PublicKeyBase64:  publicKey,
		Notice:           "config.json was unreadable and was replaced",
	}

	ts := newTestServer(t, nil, fakeStatus{counters: counters, udpErr: "udp: address already in use"}, cfg)
	resp, err := http.Get(ts.URL + "/api/status")
	if err != nil {
		t.Fatalf("GET /api/status: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	if cc := resp.Header.Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", cc)
	}

	var raw map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		t.Fatalf("decode: %v", err)
	}

	want := map[string]any{
		"public_key":        publicKey,
		"fingerprint":       fingerprint,
		"udp_port":          float64(8888),
		"http_port":         float64(8080),
		"dashboard_access":  "localhost",
		"require_encrypted": true,
		"config_notice":     "config.json was unreadable and was replaced",
		// The test client is on the loopback interface with a good Host
		// header, so it may change the state of the program.
		"can_modify": true,
	}
	for key, value := range want {
		if raw[key] != value {
			t.Errorf("field %q = %v, want %v", key, raw[key], value)
		}
	}

	if _, ok := raw["private_key"]; ok {
		t.Error("status contains a private_key field")
	}

	counterRaw, ok := raw["counters"].(map[string]any)
	if !ok {
		t.Fatalf("counters = %v, want an object", raw["counters"])
	}
	if counterRaw["total"] != float64(10) {
		t.Errorf("counters.total = %v, want 10", counterRaw["total"])
	}
	if counterRaw["accepted"] != float64(7) {
		t.Errorf("counters.accepted = %v, want 7", counterRaw["accepted"])
	}
	if counterRaw["rate_limited"] != float64(1) {
		t.Errorf("counters.rate_limited = %v, want 1", counterRaw["rate_limited"])
	}
	if counterRaw["bad_json"] != float64(2) {
		t.Errorf("counters.bad_json = %v, want 2", counterRaw["bad_json"])
	}
	for _, key := range []string{
		"total", "accepted", "rate_limited", "too_large", "bad_format",
		"plaintext_rejected", "decrypt_failed", "bad_json", "bad_field", "registry_full",
	} {
		if _, ok := counterRaw[key]; !ok {
			t.Errorf("counters is missing %q", key)
		}
	}

	errorsRaw, ok := raw["bind_errors"].([]any)
	if !ok {
		t.Fatalf("bind_errors = %v, want an array", raw["bind_errors"])
	}
	if len(errorsRaw) != 1 {
		t.Fatalf("len(bind_errors) = %d, want 1", len(errorsRaw))
	}
	if !strings.Contains(errorsRaw[0].(string), "address already in use") {
		t.Errorf("bind_errors[0] = %v, want the UDP bind error", errorsRaw[0])
	}
}

func TestStatusEmptyNoticeAndBindErrors(t *testing.T) {
	publicKey, _ := testKey(t)
	cfg := Settings{PublicKeyBase64: publicKey, DashboardAccess: config.AccessLocalhost}
	ts := newTestServer(t, nil, fakeStatus{}, cfg)
	resp, err := http.Get(ts.URL + "/api/status")
	if err != nil {
		t.Fatalf("GET /api/status: %v", err)
	}
	defer resp.Body.Close()

	var raw map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if raw["config_notice"] != "" {
		t.Errorf("config_notice = %v, want an empty string", raw["config_notice"])
	}
	errs, ok := raw["bind_errors"].([]any)
	if !ok {
		t.Fatalf("bind_errors = %v, want an array", raw["bind_errors"])
	}
	if len(errs) != 0 {
		t.Errorf("len(bind_errors) = %d, want 0", len(errs))
	}
}

func TestNoPrivateKeyInAnyResponse(t *testing.T) {
	publicKey, _ := testKey(t)
	priv, _, err := crypto.GenerateKeyPair()
	if err != nil {
		t.Fatalf("generate key pair: %v", err)
	}
	privateKey := crypto.EncodeKey(priv)

	cfg := Settings{PublicKeyBase64: publicKey, DashboardAccess: config.AccessLocalhost}
	ts := newTestServer(t, nil, fakeStatus{}, cfg)

	for _, path := range []string{"/", "/api/devices", "/api/status"} {
		resp, err := http.Get(ts.URL + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		buf := make([]byte, 1<<16)
		n, _ := resp.Body.Read(buf)
		body := string(buf[:n])
		resp.Body.Close()

		if strings.Contains(body, privateKey) {
			t.Errorf("%s contains the private key", path)
		}
		if strings.Contains(body, "private_key") {
			t.Errorf("%s mentions a private key field", path)
		}
	}
}

func TestBindAddressSelection(t *testing.T) {
	localhost, err := BindAddress(config.AccessLocalhost, 8080)
	if err != nil {
		t.Fatalf("BindAddress(localhost): %v", err)
	}
	if localhost != "127.0.0.1:8080" {
		t.Errorf("localhost address = %q, want 127.0.0.1:8080", localhost)
	}

	lan, err := BindAddress(config.AccessLAN, 8080)
	if err != nil {
		t.Fatalf("BindAddress(lan): %v", err)
	}
	if lan != "0.0.0.0:8080" {
		t.Errorf("lan address = %q, want 0.0.0.0:8080", lan)
	}

	if _, err := BindAddress(config.AccessMode("public"), 8080); err == nil {
		t.Error("BindAddress with an unknown mode returned no error")
	}
	if _, err := BindAddress(config.AccessLocalhost, 0); err == nil {
		t.Error("BindAddress with port 0 returned no error")
	}
}

func TestStartBindsAndURL(t *testing.T) {
	srv := New(newFakeDevices(), fakeStatus{}, fakeConfig{})
	port := freePort(t)
	cfg := Settings{HTTPPort: port, DashboardAccess: config.AccessLocalhost}
	if err := srv.Start(cfg); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(srv.Stop)

	url := srv.URL()
	if !strings.Contains(url, ":"+itoa(port)) {
		t.Errorf("URL = %q, want it to contain port %d", url, port)
	}
	if !strings.HasPrefix(url, "http://") {
		t.Errorf("URL = %q, want an http:// URL", url)
	}

	resp, err := http.Get(url + "/api/status")
	if err != nil {
		t.Fatalf("GET %s/api/status: %v", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200", resp.StatusCode)
	}
}

func TestStartReportsBindError(t *testing.T) {
	srv := New(newFakeDevices(), fakeStatus{}, fakeConfig{})
	port := freePort(t)

	// Occupy the port so that the bind fails.
	first := New(newFakeDevices(), fakeStatus{}, fakeConfig{})
	if err := first.Start(Settings{HTTPPort: port, DashboardAccess: config.AccessLocalhost}); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(first.Stop)

	err := srv.Start(Settings{HTTPPort: port, DashboardAccess: config.AccessLocalhost})
	if err == nil {
		t.Fatal("Start on an occupied port returned no error")
	}
	if !strings.Contains(err.Error(), "http listen") {
		t.Errorf("error = %v, want it to mention the http listen", err)
	}
	if srv.URL() != "" {
		t.Errorf("URL = %q, want an empty string after a failed bind", srv.URL())
	}
}

func TestOnlyGetIsAllowed(t *testing.T) {
	publicKey, _ := testKey(t)
	cfg := Settings{PublicKeyBase64: publicKey}
	ts := newTestServer(t, nil, fakeStatus{}, cfg)

	for _, method := range []string{
		http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodHead, http.MethodOptions,
	} {
		req, err := http.NewRequest(method, ts.URL+"/api/status", nil)
		if err != nil {
			t.Fatalf("new request %s: %v", method, err)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s: %v", method, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusMethodNotAllowed {
			t.Errorf("%s status = %d, want 405", method, resp.StatusCode)
		}
		if allow := resp.Header.Get("Allow"); allow != http.MethodGet {
			t.Errorf("%s Allow = %q, want GET", method, allow)
		}
	}
}

func TestStaticIndexIsServed(t *testing.T) {
	ts := newTestServer(t, nil, fakeStatus{}, Settings{})
	resp, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatalf("GET /: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if nosniff := resp.Header.Get("X-Content-Type-Options"); nosniff != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q, want nosniff", nosniff)
	}
	buf := make([]byte, 512)
	n, _ := resp.Body.Read(buf)
	if !strings.Contains(string(buf[:n]), "ChargeMonitor") {
		t.Errorf("body = %q, want it to mention ChargeMonitor", string(buf[:n]))
	}
}
