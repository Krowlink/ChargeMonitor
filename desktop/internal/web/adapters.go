package web

import (
	"sync"

	"github.com/krowlink/chargemonitor/desktop/internal/receiver"
)

// ReceiverStatus adapts the receiver pipeline and the UDP listener to the
// StatusSource interface.
//
// A ReceiverStatus is safe for concurrent use.
type ReceiverStatus struct {
	// Pipeline provides the counters. It may be nil.
	Pipeline *receiver.Pipeline
	// Listener provides the last UDP bind error. It may be nil.
	Listener *receiver.Listener
}

// Counters returns a snapshot of the receiver counters.
func (r ReceiverStatus) Counters() receiver.Counters {
	if r.Pipeline == nil {
		return receiver.Counters{}
	}
	return r.Pipeline.Counters()
}

// UDPBindError returns the last UDP listener error as a human-readable
// message, or an empty string when the listener is healthy.
func (r ReceiverStatus) UDPBindError() string {
	if r.Listener == nil {
		return ""
	}
	err := r.Listener.LastError()
	if err == nil {
		return ""
	}
	return err.Error()
}

// MutableConfig is a ConfigSource whose settings can be replaced at runtime.
//
// A MutableConfig is safe for concurrent use.
type MutableConfig struct {
	mu       sync.RWMutex
	settings Settings
}

// NewMutableConfig returns a MutableConfig holding the given settings.
func NewMutableConfig(settings Settings) *MutableConfig {
	return &MutableConfig{settings: settings}
}

// Settings returns the current settings.
func (m *MutableConfig) Settings() Settings {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.settings
}

// Set replaces the current settings.
func (m *MutableConfig) Set(settings Settings) {
	m.mu.Lock()
	m.settings = settings
	m.mu.Unlock()
}
