package web

import (
	"net"
	"net/http"
	"net/url"
	"strings"
)

// maxRequestBody is the maximum size of a request body accepted by the API.
// docs/desktop.md §6: "Request bodies are limited (for example 4 KB)".
const maxRequestBody = 4 << 10

// guardError is the short JSON error returned for a rejected request.
type guardError struct {
	Error string `json:"error"`
}

// peerIsLoopback reports whether the TCP peer address of the request is a
// loopback address.
//
// The peer address comes from the listening socket, so it cannot be forged
// by the client: it is the address of the machine that opened the connection.
func peerIsLoopback(remoteAddr string) bool {
	if remoteAddr == "" {
		return false
	}
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		// An address without a port is unusual; use it as-is.
		host = remoteAddr
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	return ip.IsLoopback()
}

// hostAllowed reports whether the given Host header value (host with an
// optional port) names the local machine.
//
// Accepted values are "localhost", "127.0.0.1" and "[::1]" (with or without
// a port). Everything else is refused: a foreign Host header is the signature
// of a DNS-rebinding attack, where a name controlled by the attacker resolves
// to the loopback address of this PC.
func hostAllowed(hostport string) bool {
	host := hostport
	if strings.HasPrefix(host, "[") {
		// An IPv6 literal: "[::1]" or "[::1]:8080".
		end := strings.Index(host, "]")
		if end < 0 {
			return false
		}
		literal := host[:end+1]
		rest := host[end+1:]
		if rest != "" && !strings.HasPrefix(rest, ":") {
			return false
		}
		if rest != "" && !validPort(rest[1:]) {
			return false
		}
		return literal == "[::1]"
	}
	if i := strings.LastIndex(host, ":"); i >= 0 {
		// A host with a port: "localhost:8080".
		if !validPort(host[i+1:]) {
			return false
		}
		host = host[:i]
	}
	switch strings.ToLower(host) {
	case "localhost", "127.0.0.1":
		return true
	}
	return false
}

// validPort reports whether s is a decimal TCP port.
func validPort(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// originAllowed reports whether the Origin header names the local machine.
//
// The Origin header is present on requests issued by a browser from another
// page, so it must match the same rule as the Host header.
func originAllowed(origin string) bool {
	if origin == "" {
		// No Origin header: nothing to check.
		return true
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	if u.Scheme == "" || u.Host == "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	switch host {
	case "localhost", "127.0.0.1", "::1":
		return true
	}
	return false
}

// requestAllowed reports whether the request may perform a state change.
//
// The rules are the ones of docs/desktop.md §6: the TCP peer must be a
// loopback address, the Host header must name the local machine and, when
// present, the Origin header must name it too.
func requestAllowed(r *http.Request) bool {
	if r == nil {
		return false
	}
	if !peerIsLoopback(r.RemoteAddr) {
		return false
	}
	if !hostAllowed(r.Host) {
		return false
	}
	return originAllowed(r.Header.Get("Origin"))
}

// guard returns a middleware that lets a request through only when the
// request is allowed to change the state of the program.
//
// A refused request is answered with 403 and a short JSON error.
func guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !requestAllowed(r) {
			writeJSONError(w, http.StatusForbidden, "request not allowed from this client")
			return
		}
		next.ServeHTTP(w, r)
	})
}
