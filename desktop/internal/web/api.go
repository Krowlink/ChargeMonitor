package web

import (
	"net/http"
)

// deviceJSON is the JSON shape of one device in GET /api/devices
// (docs/desktop.md §6).
type deviceJSON struct {
	UID              string `json:"uid"`
	DisplayName      string `json:"display_name"`
	Name             string `json:"name"`
	Level            int    `json:"level"`
	State            string `json:"state"`
	Online           bool   `json:"online"`
	SourceIP         string `json:"source_ip"`
	LastSeenUnix     int64  `json:"last_seen_unix"`
	SecondsSinceSeen int64  `json:"seconds_since_seen"`
}

// statusJSON is the JSON shape of GET /api/status (docs/desktop.md §6).
type statusJSON struct {
	PublicKey        string       `json:"public_key"`
	Fingerprint      string       `json:"fingerprint"`
	UDPPort          int          `json:"udp_port"`
	HTTPPort         int          `json:"http_port"`
	DashboardAccess  string       `json:"dashboard_access"`
	RequireEncrypted bool         `json:"require_encrypted"`
	Counters         countersJSON `json:"counters"`
	BindErrors       []string     `json:"bind_errors"`
	ConfigNotice     string       `json:"config_notice"`
	CanModify        bool         `json:"can_modify"`
}

// countersJSON mirrors receiver.Counters. The JSON names are the ones of
// the receiver package.
type countersJSON struct {
	Total             int64 `json:"total"`
	Accepted          int64 `json:"accepted"`
	RateLimited       int64 `json:"rate_limited"`
	TooLarge          int64 `json:"too_large"`
	BadFormat         int64 `json:"bad_format"`
	PlaintextRejected int64 `json:"plaintext_rejected"`
	DecryptFailed     int64 `json:"decrypt_failed"`
	BadJSON           int64 `json:"bad_json"`
	BadField          int64 `json:"bad_field"`
	RegistryFull      int64 `json:"registry_full"`
}

// handleDevices serves GET /api/devices.
func (s *Server) handleDevices(w http.ResponseWriter, r *http.Request) {
	devices := []deviceJSON{}
	if s.devices != nil {
		for _, d := range s.devices.Snapshot() {
			devices = append(devices, deviceJSON{
				UID:              d.UID,
				DisplayName:      d.DisplayName,
				Name:             d.Name,
				Level:            d.Level,
				State:            string(d.State),
				Online:           d.Online,
				SourceIP:         d.SourceIP.String(),
				LastSeenUnix:     d.LastSeen.Unix(),
				SecondsSinceSeen: d.SecondsSinceSeen,
			})
		}
	}
	writeJSON(w, devices)
}

// handleStatus serves GET /api/status.
func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	st := statusJSON{
		BindErrors: []string{},
		// can_modify tells the dashboard whether the controls for the
		// state-changing endpoints may be enabled: the request must satisfy
		// the same rule as the guard (docs/desktop.md §6).
		CanModify: requestAllowed(r),
	}

	if s.config != nil {
		cfg := s.config.Settings()
		st.PublicKey = cfg.PublicKeyBase64
		st.Fingerprint = fingerprintOf(cfg.PublicKeyBase64)
		st.UDPPort = cfg.UDPPort
		st.HTTPPort = cfg.HTTPPort
		st.DashboardAccess = string(cfg.DashboardAccess)
		st.RequireEncrypted = cfg.RequireEncrypted
		st.ConfigNotice = cfg.Notice
	}

	if s.status != nil {
		c := s.status.Counters()
		st.Counters = countersJSON{
			Total:             c.Total,
			Accepted:          c.Accepted,
			RateLimited:       c.RateLimited,
			TooLarge:          c.TooLarge,
			BadFormat:         c.BadFormat,
			PlaintextRejected: c.PlaintextRejected,
			DecryptFailed:     c.DecryptFailed,
			BadJSON:           c.BadJSON,
			BadField:          c.BadField,
			RegistryFull:      c.RegistryFull,
		}
		if msg := s.status.UDPBindError(); msg != "" {
			st.BindErrors = append(st.BindErrors, msg)
		}
	}

	s.mu.Lock()
	if s.httpBindErr != nil {
		st.BindErrors = append(st.BindErrors, s.httpBindErr.Error())
	}
	s.mu.Unlock()

	writeJSON(w, st)
}
