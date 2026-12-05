// Package web serves the ChargeMonitor dashboard: an embedded static page and
// a read-only JSON API (docs/desktop.md §6).
//
// The server talks to the rest of the program through three small interfaces
// (DeviceSource, StatusSource, ConfigSource) so that it can be tested with
// fakes and so that the concrete packages stay independent of it.
package web

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/kurevg/chargemonitor/desktop/internal/config"
	"github.com/kurevg/chargemonitor/desktop/internal/crypto"
	"github.com/kurevg/chargemonitor/desktop/internal/receiver"
	"github.com/kurevg/chargemonitor/desktop/internal/registry"
)

//go:embed static
var staticFiles embed.FS

// DeviceSource provides the current device snapshot.
//
// registry.Registry satisfies it.
type DeviceSource interface {
	// Snapshot returns the known devices, sorted by display name.
	Snapshot() []registry.Device
}

// StatusSource provides the runtime status of the receiver.
type StatusSource interface {
	// Counters returns a snapshot of the receiver counters.
	Counters() receiver.Counters
	// UDPBindError returns the last UDP listener error, or an empty string
	// when the listener is healthy (docs/desktop.md §4).
	UDPBindError() string
}

// Settings are the configuration values the dashboard needs. The private key
// is deliberately absent: it is never part of the API (docs/desktop.md §3).
type Settings struct {
	// UDPPort is the port of the UDP receiver.
	UDPPort int
	// HTTPPort is the port of the dashboard HTTP server.
	HTTPPort int
	// DashboardAccess is "localhost" or "lan".
	DashboardAccess config.AccessMode
	// RequireEncrypted reports whether plaintext packets are rejected.
	RequireEncrypted bool
	// PublicKeyBase64 is the receiver public key, standard base64 encoded.
	PublicKeyBase64 string
	// Notice carries the configuration notice message, empty when there is
	// none.
	Notice string
}

// ConfigSource provides the configuration values shown by the API.
type ConfigSource interface {
	// Settings returns the current settings.
	Settings() Settings
}

// Server is the dashboard HTTP server.
//
// A Server is safe for concurrent use.
type Server struct {
	devices DeviceSource
	status  StatusSource
	config  ConfigSource

	mu           sync.Mutex
	srv          *http.Server
	url          string
	addr         string
	httpBindErr  error
	shutdownWait time.Duration
}

// New returns a Server reading from the three sources. It does not listen
// yet; call Start.
func New(devices DeviceSource, status StatusSource, cfg ConfigSource) *Server {
	return &Server{
		devices:      devices,
		status:       status,
		config:       cfg,
		shutdownWait: 3 * time.Second,
	}
}

// BindAddress returns the listen address for the given access mode and port.
//
// "localhost" binds 127.0.0.1, "lan" binds 0.0.0.0 (docs/desktop.md §3). An
// unknown mode is refused: serving the dashboard on all interfaces by
// accident would expose it to the network.
func BindAddress(mode config.AccessMode, port int) (string, error) {
	if port <= 0 || port > 65535 {
		return "", fmt.Errorf("http port %d is out of range", port)
	}
	switch mode {
	case config.AccessLocalhost:
		return net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), nil
	case config.AccessLAN:
		return net.JoinHostPort("0.0.0.0", strconv.Itoa(port)), nil
	default:
		return "", fmt.Errorf("unknown dashboard access mode %q", mode)
	}
}

// Start binds the HTTP server and serves the dashboard in the background.
//
// A bind error is returned to the caller and remembered for the status
// endpoint.
func (s *Server) Start(cfg Settings) error {
	return s.start(cfg, true)
}

// Restart binds a new HTTP server with the given settings.
//
// If the new bind fails, the error is returned and the running server keeps
// serving; the error is shown by the status endpoint. Restarting with the
// same address is a no-op: the running server already serves it.
func (s *Server) Restart(cfg Settings) error {
	return s.start(cfg, false)
}

// start binds the server and swaps it in.
//
// When replace is true (Start) the running server is stopped first. When it
// is false (Restart) the running server keeps serving until the new socket
// is bound, so that a failed bind leaves the previous server untouched. The
// only exception is a change of the access mode on the same port: the two
// addresses cannot be bound at the same time, so the old server is stopped
// first.
func (s *Server) start(cfg Settings, replace bool) error {
	addr, err := BindAddress(cfg.DashboardAccess, cfg.HTTPPort)
	if err != nil {
		s.setBindError(err)
		return err
	}

	s.mu.Lock()
	old := s.srv
	oldAddr := s.addr
	s.mu.Unlock()

	if !replace && old != nil && oldAddr == addr {
		// The new address is the running one: nothing to do.
		return nil
	}

	samePort := old != nil && portOfAddr(oldAddr) == portOfAddr(addr)

	if replace || samePort {
		if old != nil {
			shutdown(old, s.shutdownWait)
		}
		s.mu.Lock()
		s.srv = nil
		s.url = ""
		s.addr = ""
		s.mu.Unlock()
	}

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		err = fmt.Errorf("http listen %s: %w", addr, err)
		s.setBindError(err)
		return err
	}

	srv := &http.Server{
		Handler:           s.handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	s.mu.Lock()
	s.srv = srv
	s.addr = addr
	s.url = dashboardURL(cfg.DashboardAccess, ln)
	s.httpBindErr = nil
	s.mu.Unlock()

	if !replace && old != nil && !samePort {
		shutdown(old, s.shutdownWait)
	}

	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			s.setBindError(err)
		}
	}()
	return nil
}

// portOfAddr returns the port part of a "host:port" address.
func portOfAddr(addr string) int {
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return 0
	}
	n, err := strconv.Atoi(port)
	if err != nil {
		return 0
	}
	return n
}

// Stop shuts the server down. It is safe to call on a server that was never
// started.
func (s *Server) Stop() {
	s.mu.Lock()
	srv := s.srv
	s.srv = nil
	s.url = ""
	s.addr = ""
	s.mu.Unlock()

	if srv != nil {
		shutdown(srv, s.shutdownWait)
	}
}

// URL returns the URL of the dashboard, or an empty string when the server is
// not running.
func (s *Server) URL() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.url
}

// Addr returns the address the server is bound to, or an empty string when
// the server is not running.
func (s *Server) Addr() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.addr
}

// setBindError remembers the last HTTP error so that it can be shown by the
// status endpoint.
func (s *Server) setBindError(err error) {
	s.mu.Lock()
	s.httpBindErr = err
	s.mu.Unlock()
}

// shutdown stops an HTTP server.
func shutdown(srv *http.Server, wait time.Duration) {
	if wait <= 0 {
		wait = 3 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		// The graceful shutdown timed out; close the connections anyway.
		_ = srv.Close()
	}
}

// dashboardURL returns the URL to show to the user.
func dashboardURL(mode config.AccessMode, ln net.Listener) string {
	port := portOf(ln)
	if mode == config.AccessLAN {
		if ip := localIPv4(); ip != "" {
			return "http://" + net.JoinHostPort(ip, strconv.Itoa(port))
		}
	}
	return "http://" + net.JoinHostPort("localhost", strconv.Itoa(port))
}

// portOf returns the TCP port the listener is bound to.
func portOf(ln net.Listener) int {
	if ln == nil {
		return 0
	}
	if addr, ok := ln.Addr().(*net.TCPAddr); ok {
		return addr.Port
	}
	return 0
}

// localIPv4 returns the first non-loopback IPv4 address of the machine, or an
// empty string when there is none.
func localIPv4() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ipnet, ok := addr.(*net.IPNet)
			if !ok {
				continue
			}
			ip := ipnet.IP.To4()
			if ip == nil || ip.IsLoopback() || ip.IsUnspecified() {
				continue
			}
			return ip.String()
		}
	}
	return ""
}

// handler builds the HTTP handler of the dashboard.
func (s *Server) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/devices", s.handleDevices)
	mux.HandleFunc("/api/status", s.handleStatus)
	mux.Handle("/", s.staticHandler())
	return s.withCommonHeaders(mux)
}

// staticHandler serves the embedded static files.
func (s *Server) staticHandler() http.Handler {
	sub, err := fs.Sub(staticFiles, "static")
	if err != nil {
		// The embedded tree is a compile-time constant, so this cannot
		// happen; serve nothing rather than panic.
		return http.NotFoundHandler()
	}
	return http.FileServerFS(sub)
}

// withCommonHeaders adds the security headers and rejects every method
// except GET.
func (s *Server) withCommonHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if isAPIPath(r.URL.Path) {
			w.Header().Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

// isAPIPath reports whether the path belongs to the JSON API.
func isAPIPath(path string) bool {
	return len(path) >= len("/api/") && path[:len("/api/")] == "/api/"
}

// writeJSON writes a JSON response.
func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(value); err != nil {
		// The status code is already written, so there is nothing to do
		// but stop.
		return
	}
}

// fingerprintOf returns the fingerprint of a base64 public key, or an empty
// string when the key cannot be decoded.
func fingerprintOf(publicKeyBase64 string) string {
	pub, err := crypto.ParsePublicKey(publicKeyBase64)
	if err != nil {
		return ""
	}
	return crypto.Fingerprint(pub)
}
