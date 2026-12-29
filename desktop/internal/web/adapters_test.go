package web

import (
	"testing"

	"github.com/krowlink/chargemonitor/desktop/internal/config"
	"github.com/krowlink/chargemonitor/desktop/internal/receiver"
	"github.com/krowlink/chargemonitor/desktop/internal/registry"
)

func TestRegistryIsADeviceSource(t *testing.T) {
	reg := registry.New(nil, registry.DefaultMaxDevices)
	var src DeviceSource = reg
	if src == nil {
		t.Fatal("registry.Registry does not satisfy DeviceSource")
	}
}

func TestMutableConfig(t *testing.T) {
	cfg := NewMutableConfig(Settings{UDPPort: 1, HTTPPort: 2})
	if got := cfg.Settings().UDPPort; got != 1 {
		t.Errorf("UDPPort = %d, want 1", got)
	}
	cfg.Set(Settings{UDPPort: 3, HTTPPort: 4, DashboardAccess: config.AccessLAN})
	got := cfg.Settings()
	if got.UDPPort != 3 || got.HTTPPort != 4 || got.DashboardAccess != config.AccessLAN {
		t.Errorf("Settings = %+v, want the updated values", got)
	}
}

func TestReceiverStatusWithoutSources(t *testing.T) {
	var st StatusSource = ReceiverStatus{}
	if c := st.Counters(); c.Total != 0 {
		t.Errorf("Counters = %+v, want the zero counters", c)
	}
	if err := st.UDPBindError(); err != "" {
		t.Errorf("UDPBindError = %q, want an empty string", err)
	}
}

func TestReceiverStatusWithPipeline(t *testing.T) {
	reg := registry.New(nil, registry.DefaultMaxDevices)
	pipe := receiver.New(reg, nil, nil)
	pipe.SetKeyPair([32]byte{}, [32]byte{})

	st := ReceiverStatus{Pipeline: pipe}
	if c := st.Counters(); c.Total != 0 {
		t.Errorf("Counters = %+v, want the zero counters", c)
	}
}
