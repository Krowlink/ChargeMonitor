package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/krowlink/chargemonitor/desktop/internal/config"
	"github.com/krowlink/chargemonitor/desktop/internal/crypto"
)

// fakeApplier is a SettingsManager that records the calls instead of
// changing anything.
type fakeApplier struct {
	mu sync.Mutex

	cfg config.Config

	applyErr   error
	keyErr     error
	restartErr error

	applied    []config.Config
	appliedOld []config.Config
	restarts   []config.Config
	keyCalls   int
}

// newFakeApplier returns a fake applier holding the given configuration.
func newFakeApplier(cfg config.Config) *fakeApplier {
	return &fakeApplier{cfg: cfg}
}

// Config returns the configuration held by the fake.
func (f *fakeApplier) Config() config.Config {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.cfg
}

// ApplySettings records the call and fails when applyErr is set.
func (f *fakeApplier) ApplySettings(old, new config.Config) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.applyErr != nil {
		return f.applyErr
	}
	f.appliedOld = append(f.appliedOld, old)
	f.applied = append(f.applied, new)
	f.cfg = new
	return nil
}

// RegenerateKey returns a fixed key pair.
func (f *fakeApplier) RegenerateKey() (string, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.keyCalls++
	if f.keyErr != nil {
		return "", "", f.keyErr
	}
	pub, _, err := crypto.GenerateKeyPair()
	if err != nil {
		return "", "", err
	}
	return crypto.EncodeKey(pub), crypto.Fingerprint(pub), nil
}

// RestartHTTP records the call and fails when restartErr is set.
func (f *fakeApplier) RestartHTTP(cfg config.Config) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.restartErr != nil {
		return f.restartErr
	}
	f.restarts = append(f.restarts, cfg)
	return nil
}

// appliedCount returns the number of successful ApplySettings calls.
func (f *fakeApplier) appliedCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.applied)
}

// restartCount returns the number of successful RestartHTTP calls.
func (f *fakeApplier) restartCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.restarts)
}

// testConfig returns a valid configuration for the tests.
func testConfig(t *testing.T) config.Config {
	t.Helper()
	cfg, err := config.Default()
	if err != nil {
		t.Fatalf("config.Default: %v", err)
	}
	return cfg
}

// newSettingsServer returns a server with a fake applier wired to it.
//
// The requests are sent with a loopback peer and a good Host header, so
// that they pass the guard (docs/desktop.md §6).
func newSettingsServer(t *testing.T, applier SettingsManager) *httptest.Server {
	t.Helper()
	srv := New(newFakeDevices(), fakeStatus{}, fakeConfig{})
	srv.SetSettingsManager(applier)
	ts := httptest.NewServer(srv.handler())
	t.Cleanup(ts.Close)
	return ts
}

// postSettings sends a settings request and returns the response.
func postSettings(t *testing.T, ts *httptest.Server, body string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, ts.URL+"/api/settings", strings.NewReader(body))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Host = "localhost:8080"
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST /api/settings: %v", err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

// postKeyRegenerate sends a key regeneration request.
func postKeyRegenerate(t *testing.T, ts *httptest.Server) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, ts.URL+"/api/key/regenerate", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Host = "localhost:8080"
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST /api/key/regenerate: %v", err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

// decodeBody decodes a JSON response body into a map.
func decodeBody(t *testing.T, resp *http.Response) map[string]any {
	t.Helper()
	var raw map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return raw
}

// TestSettingsAppliesTheChange checks that a valid body is applied and that
// the new settings are returned.
func TestSettingsAppliesTheChange(t *testing.T) {
	cfg := testConfig(t)
	applier := newFakeApplier(cfg)
	ts := newSettingsServer(t, applier)

	resp := postSettings(t, ts, `{"require_encrypted":true}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", resp.StatusCode, resp.Body)
	}

	raw := decodeBody(t, resp)
	if raw["require_encrypted"] != true {
		t.Errorf("require_encrypted = %v, want true", raw["require_encrypted"])
	}
	if raw["udp_port"] != float64(cfg.UDPPort) {
		t.Errorf("udp_port = %v, want %d", raw["udp_port"], cfg.UDPPort)
	}
	if _, ok := raw["url"]; ok {
		t.Errorf("the answer contains a url although the HTTP port did not change: %v", raw["url"])
	}

	if applier.appliedCount() != 1 {
		t.Fatalf("applied = %d, want 1", applier.appliedCount())
	}
	applied := applier.applied[0]
	if !applied.RequireEncrypted {
		t.Error("the applied configuration does not require encrypted packets")
	}
	if applied.UDPPort != cfg.UDPPort {
		t.Errorf("applied udp_port = %d, want %d", applied.UDPPort, cfg.UDPPort)
	}
}

// TestSettingsKeepsAbsentFields checks that the fields that are absent from
// the body keep their value.
func TestSettingsKeepsAbsentFields(t *testing.T) {
	cfg := testConfig(t)
	cfg.RequireEncrypted = true
	applier := newFakeApplier(cfg)
	ts := newSettingsServer(t, applier)

	resp := postSettings(t, ts, `{"udp_port":9999}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", resp.StatusCode, resp.Body)
	}

	applied := applier.applied[0]
	if applied.UDPPort != 9999 {
		t.Errorf("applied udp_port = %d, want 9999", applied.UDPPort)
	}
	if !applied.RequireEncrypted {
		t.Error("the applied configuration lost require_encrypted")
	}
	if applied.HTTPPort != cfg.HTTPPort {
		t.Errorf("applied http_port = %d, want %d", applied.HTTPPort, cfg.HTTPPort)
	}
	if applied.DashboardAccess != cfg.DashboardAccess {
		t.Errorf("applied dashboard_access = %q, want %q", applied.DashboardAccess, cfg.DashboardAccess)
	}
}

// TestSettingsRejectsUnknownFields checks that a body with an unknown field
// is refused.
func TestSettingsRejectsUnknownFields(t *testing.T) {
	applier := newFakeApplier(testConfig(t))
	ts := newSettingsServer(t, applier)

	resp := postSettings(t, ts, `{"require_encrypted":true,"private_key":"AAAA"}`)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", resp.StatusCode, resp.Body)
	}
	if applier.appliedCount() != 0 {
		t.Errorf("applied = %d, want 0", applier.appliedCount())
	}
}

// TestSettingsRejectsInvalidValues checks that the values that the program
// cannot use are refused before anything is applied.
func TestSettingsRejectsInvalidValues(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"udp port too low", `{"udp_port":80}`},
		{"udp port too high", `{"udp_port":70000}`},
		{"http port too low", `{"http_port":1023}`},
		{"http port too high", `{"http_port":65536}`},
		{"unknown access mode", `{"dashboard_access":"public"}`},
		{"wrong type", `{"udp_port":"8888"}`},
		{"broken json", `{"udp_port":`},
		{"empty body", ``},
		{"trailing data", `{"require_encrypted":true} {}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			applier := newFakeApplier(testConfig(t))
			ts := newSettingsServer(t, applier)

			resp := postSettings(t, ts, tc.body)
			if resp.StatusCode != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400: %s", resp.StatusCode, resp.Body)
			}
			if applier.appliedCount() != 0 {
				t.Errorf("applied = %d, want 0", applier.appliedCount())
			}
			raw := decodeBody(t, resp)
			if raw["error"] == "" {
				t.Error("the error body has no message")
			}
		})
	}
}

// TestSettingsRejectsABodyThatIsTooLarge checks that the size limit of the
// body is enforced.
func TestSettingsRejectsABodyThatIsTooLarge(t *testing.T) {
	applier := newFakeApplier(testConfig(t))
	ts := newSettingsServer(t, applier)

	body := `{"require_encrypted":true,"padding":"` + strings.Repeat("x", maxRequestBody) + `"}`
	resp := postSettings(t, ts, body)
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413: %s", resp.StatusCode, resp.Body)
	}
	if applier.appliedCount() != 0 {
		t.Errorf("applied = %d, want 0", applier.appliedCount())
	}
}

// TestSettingsKeepsTheOldSettingsOnFailure checks that a failing applier
// leaves the previous settings active.
func TestSettingsKeepsTheOldSettingsOnFailure(t *testing.T) {
	cfg := testConfig(t)
	applier := newFakeApplier(cfg)
	applier.applyErr = errors.New("the UDP port 8888 is already in use")
	ts := newSettingsServer(t, applier)

	resp := postSettings(t, ts, `{"require_encrypted":true}`)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("status = %d, want 409: %s", resp.StatusCode, resp.Body)
	}
	raw := decodeBody(t, resp)
	message, _ := raw["error"].(string)
	if !strings.Contains(message, "already in use") {
		t.Errorf("error = %q, want it to mention the cause", message)
	}
	if applier.appliedCount() != 0 {
		t.Errorf("applied = %d, want 0", applier.appliedCount())
	}
	if applier.Config().RequireEncrypted != cfg.RequireEncrypted {
		t.Error("the configuration changed although the applier failed")
	}
}

func waitForRestarts(t *testing.T, a *fakeApplier, want int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if a.restartCount() >= want {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// TestSettingsReportsTheNewURL checks that the answer holds the new URL when
// the HTTP port or the access mode changes.
func TestSettingsReportsTheNewURL(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"new port", `{"http_port":9091}`},
		{"new access mode", `{"dashboard_access":"lan"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := testConfig(t)
			applier := newFakeApplier(cfg)
			ts := newSettingsServer(t, applier)

			resp := postSettings(t, ts, tc.body)
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("status = %d, want 200: %s", resp.StatusCode, resp.Body)
			}
			raw := decodeBody(t, resp)
			url, ok := raw["url"].(string)
			if !ok || url == "" {
				t.Fatalf("url = %v, want the new dashboard URL", raw["url"])
			}
			if !strings.HasPrefix(url, "http://") {
				t.Errorf("url = %q, want an http:// URL", url)
			}
			waitForRestarts(t, applier, 1)
			if got := applier.restartCount(); got != 1 {
				t.Errorf("restarts = %d, want 1", got)
			}
		})
	}
}

// TestSettingsWithoutAManager checks that the endpoint refuses to change
// anything when no applier is wired.
func TestSettingsWithoutAManager(t *testing.T) {
	ts := newSettingsServer(t, nil)
	resp := postSettings(t, ts, `{"require_encrypted":true}`)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("status = %d, want 409: %s", resp.StatusCode, resp.Body)
	}
}

// TestSettingsAreProtectedByTheGuard checks that a request from another
// machine is refused.
func TestSettingsAreProtectedByTheGuard(t *testing.T) {
	applier := newFakeApplier(testConfig(t))
	srv := New(newFakeDevices(), fakeStatus{}, fakeConfig{})
	srv.SetSettingsManager(applier)

	r := guardRequest(http.MethodPost, "/api/settings", "192.168.1.10:5000", "localhost:8080", "")
	r.Body = http.NoBody
	rec := doRequest(srv, r)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
	if applier.appliedCount() != 0 {
		t.Errorf("applied = %d, want 0", applier.appliedCount())
	}
}

// TestRegenerateKeyReturnsTheNewKey checks that the endpoint returns the new
// public key and its fingerprint.
func TestRegenerateKeyReturnsTheNewKey(t *testing.T) {
	applier := newFakeApplier(testConfig(t))
	ts := newSettingsServer(t, applier)

	resp := postKeyRegenerate(t, ts)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", resp.StatusCode, resp.Body)
	}
	raw := decodeBody(t, resp)

	pub, _ := raw["public_key"].(string)
	if pub == "" {
		t.Fatal("the answer has no public key")
	}
	decoded, err := crypto.ParsePublicKey(pub)
	if err != nil {
		t.Fatalf("the public key is not valid base64: %v", err)
	}
	fingerprint, _ := raw["fingerprint"].(string)
	if fingerprint != crypto.Fingerprint(decoded) {
		t.Errorf("fingerprint = %q, want %q", fingerprint, crypto.Fingerprint(decoded))
	}
}

// TestRegenerateKeyFailure checks that a failing applier is reported and
// that nothing is returned.
func TestRegenerateKeyFailure(t *testing.T) {
	applier := newFakeApplier(testConfig(t))
	applier.keyErr = errors.New("cannot save the configuration")
	ts := newSettingsServer(t, applier)

	resp := postKeyRegenerate(t, ts)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("status = %d, want 409: %s", resp.StatusCode, resp.Body)
	}
	raw := decodeBody(t, resp)
	if _, ok := raw["public_key"]; ok {
		t.Errorf("the answer holds a public key although the change failed: %v", raw)
	}
}

// TestRegenerateKeyIsProtectedByTheGuard checks that a request from another
// machine is refused.
func TestRegenerateKeyIsProtectedByTheGuard(t *testing.T) {
	applier := newFakeApplier(testConfig(t))
	srv := New(newFakeDevices(), fakeStatus{}, fakeConfig{})
	srv.SetSettingsManager(applier)

	r := guardRequest(http.MethodPost, "/api/key/regenerate", "192.168.1.10:5000", "localhost:8080", "")
	rec := doRequest(srv, r)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
	if applier.keyCalls != 0 {
		t.Errorf("keyCalls = %d, want 0", applier.keyCalls)
	}
}

// TestKeyRegenerateRejectsABodyThatIsTooLarge checks that the size limit of
// the body is enforced.
func TestKeyRegenerateRejectsABodyThatIsTooLarge(t *testing.T) {
	applier := newFakeApplier(testConfig(t))
	ts := newSettingsServer(t, applier)

	req, err := http.NewRequest(http.MethodPost, ts.URL+"/api/key/regenerate",
		strings.NewReader(strings.Repeat("x", maxRequestBody+1)))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Host = "localhost:8080"
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST /api/key/regenerate: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413: %s", resp.StatusCode, resp.Body)
	}
	if applier.keyCalls != 0 {
		t.Errorf("keyCalls = %d, want 0", applier.keyCalls)
	}
}
