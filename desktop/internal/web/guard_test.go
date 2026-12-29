package web

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/krowlink/chargemonitor/desktop/internal/config"
	"github.com/krowlink/chargemonitor/desktop/internal/registry"
)

// testUID is a canonical lowercase UID (docs/protocol.md §4).
const testUID = "3f2c9a1e-7b44-4c1d-9a5e-0d2b6c8e1f10"

// guardRequest builds a request with the given peer address, Host and Origin.
func guardRequest(method, target, remoteAddr, host, origin string) *http.Request {
	r := httptest.NewRequest(method, target, nil)
	r.RemoteAddr = remoteAddr
	r.Host = host
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	return r
}

// doRequest sends a request to the handler of a server and returns the
// response recorder.
func doRequest(srv *Server, r *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	srv.handler().ServeHTTP(rec, r)
	return rec
}

// removePath is the path of the remove endpoint for the test UID.
func removePath() string { return "/api/devices/" + testUID + "/remove" }

// TestGuardAllowsLoopbackPeer checks that a request from the PC itself with
// a good Host header passes the guard.
func TestGuardAllowsLoopbackPeer(t *testing.T) {
	srv := New(newFakeDevices(), fakeStatus{}, fakeConfig{})
	r := guardRequest(http.MethodPost, removePath(), "127.0.0.1:5000", "localhost:8080", "")
	rec := doRequest(srv, r)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
}

// TestGuardAllowsIPv6Loopback checks that the IPv6 loopback peer and the
// "[::1]" Host header are accepted.
func TestGuardAllowsIPv6Loopback(t *testing.T) {
	srv := New(newFakeDevices(), fakeStatus{}, fakeConfig{})
	r := guardRequest(http.MethodPost, removePath(), "[::1]:5000", "[::1]:8080", "")
	rec := doRequest(srv, r)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
}

// TestGuardRejectsForeignPeer checks that a request from another machine on
// the LAN is refused.
func TestGuardRejectsForeignPeer(t *testing.T) {
	srv := New(newFakeDevices(), fakeStatus{}, fakeConfig{})
	r := guardRequest(http.MethodPost, removePath(), "192.168.1.10:5000", "localhost:8080", "")
	rec := doRequest(srv, r)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body["error"] == "" {
		t.Error("the error body has no message")
	}
}

// TestGuardRejectsForeignHost checks that a foreign Host header is refused:
// this is the DNS-rebinding case, where an attacker-controlled name resolves
// to the loopback address of the PC.
func TestGuardRejectsForeignHost(t *testing.T) {
	srv := New(newFakeDevices(), fakeStatus{}, fakeConfig{})
	for _, host := range []string{
		"evil.example.com",
		"evil.example.com:8080",
		"192.168.1.10:8080",
		"localhost.evil.com",
	} {
		r := guardRequest(http.MethodPost, removePath(), "127.0.0.1:5000", host, "")
		rec := doRequest(srv, r)
		if rec.Code != http.StatusForbidden {
			t.Errorf("Host %q: status = %d, want 403", host, rec.Code)
		}
	}
}

// TestGuardRejectsForeignOrigin checks that a foreign Origin header is
// refused, even when the peer and the Host header are good.
func TestGuardRejectsForeignOrigin(t *testing.T) {
	srv := New(newFakeDevices(), fakeStatus{}, fakeConfig{})
	for _, origin := range []string{
		"http://evil.example.com",
		"http://192.168.1.10:8080",
		"https://localhost.evil.com",
	} {
		r := guardRequest(http.MethodPost, removePath(), "127.0.0.1:5000", "localhost:8080", origin)
		rec := doRequest(srv, r)
		if rec.Code != http.StatusForbidden {
			t.Errorf("Origin %q: status = %d, want 403", origin, rec.Code)
		}
	}
}

// TestGuardAllowsLocalOrigin checks that an Origin header naming the local
// machine is accepted.
func TestGuardAllowsLocalOrigin(t *testing.T) {
	srv := New(newFakeDevices(), fakeStatus{}, fakeConfig{})
	for _, origin := range []string{
		"http://localhost:8080",
		"http://127.0.0.1:8080",
		"http://[::1]:8080",
	} {
		r := guardRequest(http.MethodPost, removePath(), "127.0.0.1:5000", "localhost:8080", origin)
		rec := doRequest(srv, r)
		if rec.Code != http.StatusOK {
			t.Errorf("Origin %q: status = %d, want 200: %s", origin, rec.Code, rec.Body.String())
		}
	}
}

// TestCanModifyFollowsTheGuard checks that GET /api/status reports can_modify
// from the same check as the guard.
func TestCanModifyFollowsTheGuard(t *testing.T) {
	srv := New(newFakeDevices(), fakeStatus{}, fakeConfig{})

	cases := []struct {
		name       string
		remoteAddr string
		host       string
		origin     string
		want       bool
	}{
		{"loopback", "127.0.0.1:5000", "localhost:8080", "", true},
		{"foreign peer", "192.168.1.10:5000", "localhost:8080", "", false},
		{"foreign host", "127.0.0.1:5000", "evil.example.com", "", false},
		{"foreign origin", "127.0.0.1:5000", "localhost:8080", "http://evil.example.com", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := guardRequest(http.MethodGet, "/api/status", tc.remoteAddr, tc.host, tc.origin)
			rec := doRequest(srv, r)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", rec.Code)
			}
			var body struct {
				CanModify bool `json:"can_modify"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if body.CanModify != tc.want {
				t.Errorf("can_modify = %v, want %v", body.CanModify, tc.want)
			}
		})
	}
}

// TestGetEndpointsWorkForRemoteClients checks that in lan mode the read-only
// endpoints stay usable for other machines.
func TestGetEndpointsWorkForRemoteClients(t *testing.T) {
	srv := New(newFakeDevices(), fakeStatus{}, fakeConfig{settings: Settings{DashboardAccess: config.AccessLAN}})
	for _, path := range []string{"/api/devices", "/api/status", "/"} {
		r := guardRequest(http.MethodGet, path, "192.168.1.10:5000", "192.168.1.5:8080", "")
		rec := doRequest(srv, r)
		if rec.Code != http.StatusOK {
			t.Errorf("%s: status = %d, want 200", path, rec.Code)
		}
	}
}

// TestAllPostRoutesAreGuarded checks that every registered POST route is
// protected by the guard: a request from another machine is refused.
func TestAllPostRoutesAreGuarded(t *testing.T) {
	srv := New(newFakeDevices(), fakeStatus{}, fakeConfig{})
	routes := srv.apiRoutes()
	postRoutes := 0
	for _, rt := range routes {
		if rt.method != http.MethodPost {
			continue
		}
		postRoutes++
		if !rt.stateChanging {
			t.Errorf("the POST route %s is not marked as state-changing", rt.pattern)
		}
		path := strings.Replace(rt.pattern, "{uid}", testUID, 1)
		r := guardRequest(http.MethodPost, path, "192.168.1.10:5000", "localhost:8080", "")
		rec := doRequest(srv, r)
		if rec.Code != http.StatusForbidden {
			t.Errorf("POST %s from a foreign peer: status = %d, want 403", path, rec.Code)
		}
	}
	if postRoutes == 0 {
		t.Error("there is no POST route at all")
	}
}

// TestRemoveDevice checks the removal of an existing and of an unknown
// device.
func TestRemoveDevice(t *testing.T) {
	devices := []registry.Device{
		{UID: testUID, Name: "Pixel", DisplayName: "Pixel", Level: 42, State: "charging", Online: true},
	}
	srv := New(newFakeDevices(devices...), fakeStatus{}, fakeConfig{})

	r := guardRequest(http.MethodPost, removePath(), "127.0.0.1:5000", "localhost:8080", "")
	rec := doRequest(srv, r)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body removeJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !body.Removed {
		t.Error("removed = false, want true for an existing device")
	}

	// The same request again: the device is gone now.
	r = guardRequest(http.MethodPost, removePath(), "127.0.0.1:5000", "localhost:8080", "")
	rec = doRequest(srv, r)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Removed {
		t.Error("removed = true, want false for a missing device")
	}
}

// TestRemoveDeviceRejectsInvalidUID checks that a UID which is not a
// canonical lowercase UUID is refused with 400.
func TestRemoveDeviceRejectsInvalidUID(t *testing.T) {
	srv := New(newFakeDevices(), fakeStatus{}, fakeConfig{})
	for _, uid := range []string{
		"not-a-uid",
		"3F2C9A1E-7B44-4C1D-9A5E-0D2B6C8E1F10",
		"3f2c9a1e-7b44-4c1d-9a5e-0d2b6c8e1f1",
		"3f2c9a1e7b444c1d9a5e0d2b6c8e1f10",
	} {
		path := "/api/devices/" + uid + "/remove"
		r := guardRequest(http.MethodPost, path, "127.0.0.1:5000", "localhost:8080", "")
		rec := doRequest(srv, r)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("uid %q: status = %d, want 400", uid, rec.Code)
		}
	}
}

// TestRemoveDeviceRejectsOversizedBody checks the body size limit of the
// remove endpoint.
func TestRemoveDeviceRejectsOversizedBody(t *testing.T) {
	srv := New(newFakeDevices(), fakeStatus{}, fakeConfig{})
	r := guardRequest(http.MethodPost, removePath(), "127.0.0.1:5000", "localhost:8080", "")
	r.Body = io.NopCloser(strings.NewReader(strings.Repeat("x", maxRequestBody+1)))
	r.ContentLength = maxRequestBody + 1
	rec := doRequest(srv, r)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("status = %d, want 413", rec.Code)
	}
}

// TestRemoveDeviceRejectsOtherMethods checks that only POST is allowed on
// the remove endpoint.
func TestRemoveDeviceRejectsOtherMethods(t *testing.T) {
	srv := New(newFakeDevices(), fakeStatus{}, fakeConfig{})
	for _, method := range []string{http.MethodGet, http.MethodPut, http.MethodDelete, http.MethodPatch} {
		r := guardRequest(method, removePath(), "127.0.0.1:5000", "localhost:8080", "")
		rec := doRequest(srv, r)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s: status = %d, want 405", method, rec.Code)
		}
		if allow := rec.Header().Get("Allow"); !strings.Contains(allow, http.MethodPost) {
			t.Errorf("%s: Allow = %q, want it to contain POST", method, allow)
		}
	}
}

// TestValidUID checks the UID format check.
func TestValidUID(t *testing.T) {
	if !validUID(testUID) {
		t.Errorf("validUID(%q) = false, want true", testUID)
	}
	for _, uid := range []string{"", "abc", "3f2c9a1e-7b44-4c1d-9a5e-0d2b6c8e1f1", "3F2C9A1E-7B44-4C1D-9A5E-0D2B6C8E1F10"} {
		if validUID(uid) {
			t.Errorf("validUID(%q) = true, want false", uid)
		}
	}
}

// TestStatusJSONShapeKeepsCanModify checks that the status endpoint still
// answers with the documented fields.
func TestStatusJSONShapeKeepsCanModify(t *testing.T) {
	srv := New(newFakeDevices(), fakeStatus{}, fakeConfig{})
	r := guardRequest(http.MethodGet, "/api/status", "127.0.0.1:5000", "localhost:8080", "")
	rec := doRequest(srv, r)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var raw map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if _, ok := raw["can_modify"]; !ok {
		t.Error("the status is missing the can_modify field")
	}
}

// TestPeerIsLoopback checks the peer address check.
func TestPeerIsLoopback(t *testing.T) {
	cases := map[string]bool{
		"127.0.0.1:5000":    true,
		"[::1]:5000":        true,
		"192.168.1.10:5000": false,
		"10.0.0.5:5000":     false,
		"":                  false,
		"not-an-address":    false,
	}
	for addr, want := range cases {
		if got := peerIsLoopback(addr); got != want {
			t.Errorf("peerIsLoopback(%q) = %v, want %v", addr, got, want)
		}
	}
}

// TestHostAllowed checks the Host header check.
func TestHostAllowed(t *testing.T) {
	cases := map[string]bool{
		"localhost":      true,
		"localhost:8080": true,
		"127.0.0.1":      true,
		"127.0.0.1:8080": true,
		"[::1]":          true,
		"[::1]:8080":     true,
		"LOCALHOST":      true,
		// Only the three documented names are accepted; the absolute form
		// "localhost." is refused.
		"localhost.":         false,
		"evil.example.com":   false,
		"evil.example.com:8": false,
		"192.168.1.10":       false,
		"192.168.1.10:8080":  false,
		"":                   false,
		"localhost:notaport": false,
	}
	for host, want := range cases {
		if got := hostAllowed(host); got != want {
			t.Errorf("hostAllowed(%q) = %v, want %v", host, got, want)
		}
	}
}

// TestOriginAllowed checks the Origin header check.
func TestOriginAllowed(t *testing.T) {
	cases := map[string]bool{
		"":                           true,
		"http://localhost:8080":      true,
		"http://127.0.0.1:8080":      true,
		"http://[::1]:8080":          true,
		"http://evil.example.com":    false,
		"http://192.168.1.10:8080":   false,
		"https://localhost.evil.com": false,
		"evil.example.com":           false,
	}
	for origin, want := range cases {
		if got := originAllowed(origin); got != want {
			t.Errorf("originAllowed(%q) = %v, want %v", origin, got, want)
		}
	}
}

// TestRegistryIsADeviceSourceStillHolds checks that the real registry
// satisfies the extended DeviceSource interface.
func TestRegistryIsADeviceSourceStillHolds(t *testing.T) {
	reg := registry.New(nil, registry.DefaultMaxDevices)
	var src DeviceSource = reg
	if src == nil {
		t.Fatal("registry.Registry does not satisfy DeviceSource")
	}
}

// TestRemoveUsesTheRealRegistry checks the removal against the real
// registry package.
func TestRemoveUsesTheRealRegistry(t *testing.T) {
	reg := registry.New(nil, registry.DefaultMaxDevices)
	srv := New(reg, fakeStatus{}, fakeConfig{})

	r := guardRequest(http.MethodPost, removePath(), "127.0.0.1:5000", "localhost:8080", "")
	rec := doRequest(srv, r)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body removeJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Removed {
		t.Error("removed = true, want false for an unknown device")
	}
}
