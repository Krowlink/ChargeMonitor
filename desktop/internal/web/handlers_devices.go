package web

import (
	"io"
	"net/http"
	"net/url"
	"strings"
)

// removeJSON is the JSON shape of the answer of the remove endpoint.
type removeJSON struct {
	Removed bool `json:"removed"`
}

// handleRemoveDevice serves POST /api/devices/{uid}/remove.
//
// The endpoint needs no body: the UID is part of the path. A body is
// accepted but limited to maxRequestBody bytes (docs/desktop.md §6).
func (s *Server) handleRemoveDevice(w http.ResponseWriter, r *http.Request) {
	uid, ok := uidFromPath(r.URL.Path)
	if !ok {
		writeJSONError(w, http.StatusBadRequest, "invalid device uid")
		return
	}
	if !validUID(uid) {
		writeJSONError(w, http.StatusBadRequest, "invalid device uid")
		return
	}

	if r.ContentLength > maxRequestBody {
		writeJSONError(w, http.StatusRequestEntityTooLarge, "request body is too large")
		return
	}
	if r.Body != nil {
		// The endpoint needs no body, but a small one is tolerated; a
		// larger one is refused. The limit is enforced on the bytes read,
		// so that a chunked body is checked too.
		body, err := io.ReadAll(io.LimitReader(r.Body, maxRequestBody+1))
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "cannot read the request body")
			return
		}
		if len(body) > maxRequestBody {
			writeJSONError(w, http.StatusRequestEntityTooLarge, "request body is too large")
			return
		}
	}

	removed := false
	if s.devices != nil {
		removed = s.devices.Remove(uid)
	}
	writeJSON(w, removeJSON{Removed: removed})
}

// uidFromPath extracts the UID from an /api/devices/{uid}/remove path.
func uidFromPath(path string) (string, bool) {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) != 4 || parts[0] != "api" || parts[1] != "devices" || parts[3] != "remove" {
		return "", false
	}
	uid, err := url.PathUnescape(parts[2])
	if err != nil {
		return "", false
	}
	if uid == "" {
		return "", false
	}
	return uid, true
}

// validUID reports whether uid is a canonical lowercase UUID (8-4-4-4-12
// hex), the format documented for the UID in docs/protocol.md §4.
func validUID(uid string) bool {
	if len(uid) != 36 {
		return false
	}
	for i := 0; i < len(uid); i++ {
		c := uid[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
			continue
		}
		switch {
		case c >= '0' && c <= '9':
		case c >= 'a' && c <= 'f':
		default:
			return false
		}
	}
	return true
}
