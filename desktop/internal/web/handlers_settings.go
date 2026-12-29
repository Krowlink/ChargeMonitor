package web

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"

	"github.com/krowlink/chargemonitor/desktop/internal/config"
)

// Applier applies the changes requested by the settings endpoints to the
// running program (docs/desktop.md §6).
//
// The web package does not know how the program is built, so the concrete
// implementation lives in the command package. The interface exists so that
// the handlers can be tested with a fake.
type Applier interface {
	// ApplySettings applies the new configuration and persists it.
	//
	// The configuration that was in effect before the change is passed as
	// old, so that the applier can roll back the steps that already
	// succeeded. On failure the previous settings stay active.
	ApplySettings(old, new config.Config) error

	// RegenerateKey generates a new key pair, installs it in the receiver
	// and returns the new public key and its fingerprint.
	RegenerateKey() (pub string, fingerprint string, err error)

	// RestartHTTP restarts the dashboard HTTP server with the given
	// configuration.
	//
	// It is called after the answer of the request has been sent: the
	// client must receive the new dashboard URL before the server moves to
	// the new address.
	RestartHTTP(cfg config.Config) error
}

// SettingsManager is the runtime interface of the settings endpoints: it
// applies the changes and reports the configuration currently in effect.
type SettingsManager interface {
	Applier

	// Config returns the configuration currently in effect.
	Config() config.Config
}

// settingsRequest is the JSON body of POST /api/settings.
//
// The fields are pointers: a field that is absent from the body keeps its
// current value (docs/desktop.md §6). Only the four settable fields are
// accepted; any other field is rejected by the strict decoder.
type settingsRequest struct {
	UDPPort          *int    `json:"udp_port"`
	HTTPPort         *int    `json:"http_port"`
	DashboardAccess  *string `json:"dashboard_access"`
	RequireEncrypted *bool   `json:"require_encrypted"`
}

// settingsResult is the JSON answer of POST /api/settings.
//
// It holds the settings in effect after the change and, when the dashboard
// moved, the URL of the new address.
type settingsResult struct {
	UDPPort          int    `json:"udp_port"`
	HTTPPort         int    `json:"http_port"`
	DashboardAccess  string `json:"dashboard_access"`
	RequireEncrypted bool   `json:"require_encrypted"`
	URL              string `json:"url,omitempty"`
}

// keyResult is the JSON answer of POST /api/key/regenerate.
type keyResult struct {
	PublicKey   string `json:"public_key"`
	Fingerprint string `json:"fingerprint"`
}

// errBodyTooLarge is returned when the body of a request is larger than
// maxRequestBody.
var errBodyTooLarge = errors.New("the request body is too large")

// SetSettingsManager wires the manager that applies the settings changes.
//
// Without a manager the settings endpoints refuse every request: the program
// cannot change its own settings.
func (s *Server) SetSettingsManager(m SettingsManager) {
	s.mu.Lock()
	s.settings = m
	s.mu.Unlock()
}

// settingsManager returns the manager of the settings endpoints, or nil when
// none was wired.
func (s *Server) settingsManager() SettingsManager {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.settings
}

// DashboardURL returns the URL the dashboard has with the given access mode
// and port.
//
// It is the URL shown to the user when the server moves to a new address.
func DashboardURL(mode config.AccessMode, port int) string {
	if mode == config.AccessLAN {
		if ip := localIPv4(); ip != "" {
			return "http://" + net.JoinHostPort(ip, strconv.Itoa(port))
		}
	}
	return "http://" + net.JoinHostPort("localhost", strconv.Itoa(port))
}

// handleSettings serves POST /api/settings.
//
// The body holds any of the four settable fields; the fields that are absent
// keep their value. The body is decoded strictly (unknown fields are
// rejected) and its size is limited (docs/desktop.md §6).
//
// The new settings are validated, applied and only then persisted by the
// applier. When the change fails, the previous settings stay active.
func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	mgr := s.settingsManager()
	if mgr == nil {
		writeJSONError(w, http.StatusConflict, "the settings cannot be changed")
		return
	}

	req, err := decodeSettingsRequest(r)
	if err != nil {
		writeJSONError(w, decodeErrorStatus(err), err.Error())
		return
	}

	old := mgr.Config()
	newCfg := old
	if req.UDPPort != nil {
		newCfg.UDPPort = *req.UDPPort
	}
	if req.HTTPPort != nil {
		newCfg.HTTPPort = *req.HTTPPort
	}
	if req.DashboardAccess != nil {
		newCfg.DashboardAccess = config.AccessMode(*req.DashboardAccess)
	}
	if req.RequireEncrypted != nil {
		newCfg.RequireEncrypted = *req.RequireEncrypted
	}

	if err := config.Validate(newCfg); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	if err := mgr.ApplySettings(old, newCfg); err != nil {
		writeJSONError(w, http.StatusConflict, err.Error())
		return
	}

	result := settingsResult{
		UDPPort:          newCfg.UDPPort,
		HTTPPort:         newCfg.HTTPPort,
		DashboardAccess:  string(newCfg.DashboardAccess),
		RequireEncrypted: newCfg.RequireEncrypted,
	}
	httpChanged := newCfg.HTTPPort != old.HTTPPort || newCfg.DashboardAccess != old.DashboardAccess
	if httpChanged {
		result.URL = DashboardURL(newCfg.DashboardAccess, newCfg.HTTPPort)
	}

	writeJSON(w, result)

	if httpChanged {
		// The dashboard moves to a new address. The response is flushed
		// first, so that the client gets the new URL instead of a broken
		// connection; the restart itself happens in the background.
		_ = http.NewResponseController(w).Flush()
		go func() {
			_ = mgr.RestartHTTP(newCfg)
		}()
	}
}

// handleRegenerateKey serves POST /api/key/regenerate.
//
// A new key pair invalidates every phone: the phones must be updated with
// the new public key (docs/protocol.md §6).
func (s *Server) handleRegenerateKey(w http.ResponseWriter, r *http.Request) {
	mgr := s.settingsManager()
	if mgr == nil {
		writeJSONError(w, http.StatusConflict, "the key cannot be regenerated")
		return
	}

	// The endpoint needs no body, but a small one is tolerated; a larger
	// one is refused. The limit is enforced on the bytes read, so that a
	// chunked body is checked too.
	if r.ContentLength > maxRequestBody {
		writeJSONError(w, http.StatusRequestEntityTooLarge, errBodyTooLarge.Error())
		return
	}
	if r.Body != nil {
		body, err := io.ReadAll(io.LimitReader(r.Body, maxRequestBody+1))
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "cannot read the request body")
			return
		}
		if len(body) > maxRequestBody {
			writeJSONError(w, http.StatusRequestEntityTooLarge, errBodyTooLarge.Error())
			return
		}
	}

	pub, fingerprint, err := mgr.RegenerateKey()
	if err != nil {
		writeJSONError(w, http.StatusConflict, err.Error())
		return
	}

	writeJSON(w, keyResult{PublicKey: pub, Fingerprint: fingerprint})
}

// decodeSettingsRequest reads and strictly decodes the body of a settings
// request.
//
// Unknown fields are rejected and the body must hold exactly one JSON
// object.
func decodeSettingsRequest(r *http.Request) (settingsRequest, error) {
	var req settingsRequest

	if r.ContentLength > maxRequestBody {
		return req, errBodyTooLarge
	}
	if r.Body == nil {
		return req, errors.New("the request body is empty")
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxRequestBody+1))
	if err != nil {
		return req, errors.New("cannot read the request body")
	}
	if len(body) > maxRequestBody {
		return req, errBodyTooLarge
	}
	if len(body) == 0 {
		return req, errors.New("the request body is empty")
	}

	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		return req, errors.New("invalid request body: " + err.Error())
	}
	if dec.More() {
		return req, errors.New("invalid request body: unexpected data after the JSON object")
	}
	return req, nil
}

// decodeErrorStatus returns the HTTP status code for a body error.
func decodeErrorStatus(err error) int {
	if errors.Is(err, errBodyTooLarge) {
		return http.StatusRequestEntityTooLarge
	}
	return http.StatusBadRequest
}
