package main

import (
	"fmt"
	"log"
	"net"
	"sync"

	"github.com/krowlink/chargemonitor/desktop/internal/config"
	"github.com/krowlink/chargemonitor/desktop/internal/crypto"
	"github.com/krowlink/chargemonitor/desktop/internal/receiver"
	"github.com/krowlink/chargemonitor/desktop/internal/web"
)

// applier is the web.Applier of the program: it applies the changes of the
// settings endpoints to the running receiver (docs/desktop.md §6).
//
// The settings apply live:
//
//   - a new UDP port rebinds the listener;
//   - a new "accept only encrypted" mode is installed in the pipeline;
//   - a new HTTP port or access mode restarts the dashboard server, after
//     the answer of the request has been sent.
//
// The configuration file is written only when every step succeeded. When a
// step fails, the steps that already succeeded are rolled back, so that the
// previous settings stay active.
//
// An applier is safe for concurrent use.
type applier struct {
	logger *log.Logger

	cfgPath  string
	pipe     *receiver.Pipeline
	listener *receiver.Listener
	srv      *web.Server
	settings *web.MutableConfig

	mu  sync.Mutex
	cfg config.Config
	// previous is the configuration that was in effect before the last
	// successful ApplySettings call. It is the state the program goes back
	// to when the restart of the dashboard fails.
	previous config.Config
}

// newApplier returns an applier for the running program.
//
// cfg is the configuration in effect at the start.
func newApplier(
	logger *log.Logger,
	cfgPath string,
	cfg config.Config,
	pipe *receiver.Pipeline,
	listener *receiver.Listener,
	srv *web.Server,
	settings *web.MutableConfig,
) *applier {
	return &applier{
		logger:   logger,
		cfgPath:  cfgPath,
		cfg:      cfg,
		previous: cfg,
		pipe:     pipe,
		listener: listener,
		srv:      srv,
		settings: settings,
	}
}

// Config returns the configuration currently in effect.
func (a *applier) Config() config.Config {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfg
}

// ApplySettings applies the new configuration.
//
// The steps are applied in the order of docs/desktop.md §6: the UDP listener
// is rebound, the pipeline gets the new "accept only encrypted" mode and the
// configuration is persisted. The restart of the HTTP server happens after
// the answer of the request has been sent; see RestartHTTP.
//
// When a step fails, the steps that already succeeded are rolled back and the
// error is returned. The previous settings stay active.
func (a *applier) ApplySettings(old, new config.Config) error {
	if err := config.Validate(new); err != nil {
		return err
	}

	udpChanged := new.UDPPort != old.UDPPort
	requireChanged := new.RequireEncrypted != old.RequireEncrypted
	httpChanged := new.HTTPPort != old.HTTPPort || new.DashboardAccess != old.DashboardAccess

	if udpChanged {
		if err := a.listener.Rebind(new.UDPPort); err != nil {
			return fmt.Errorf("cannot listen on UDP port %d: %w", new.UDPPort, err)
		}
	}

	if requireChanged {
		a.pipe.SetRequireEncrypted(new.RequireEncrypted)
	}

	if httpChanged {
		// The dashboard moves to a new address. The address is checked
		// before anything is changed, so that an occupied port is reported
		// to the client instead of breaking the running server.
		if err := a.checkHTTPAvailable(old, new); err != nil {
			a.rollback(old, udpChanged, requireChanged)
			return err
		}
	}

	if err := config.Save(a.cfgPath, new); err != nil {
		a.rollback(old, udpChanged, requireChanged)
		return fmt.Errorf("cannot save the configuration: %w", err)
	}

	a.mu.Lock()
	a.previous = old
	a.cfg = new
	a.mu.Unlock()
	a.publishSettings(new)

	return nil
}

// RestartHTTP restarts the dashboard HTTP server with the given
// configuration.
//
// It is called after the answer of the settings request has been sent, so
// that the client receives the new dashboard URL instead of a broken
// connection.
//
// When the restart fails, the previous settings are restored: the listener is
// rebound to the old port, the pipeline gets the old mode, the old
// configuration is written back to the file and the server is bound to the
// old address again.
func (a *applier) RestartHTTP(cfg config.Config) error {
	a.mu.Lock()
	old := a.previous
	a.mu.Unlock()
	
	err := a.srv.Restart(settingsOf(cfg))
	if err == nil {
		return nil
	}

	a.logger.Printf("cannot restart the dashboard: %v", err)

	// The new address did not work: go back to the previous settings.
	a.rollback(old, cfg.UDPPort != old.UDPPort, cfg.RequireEncrypted != old.RequireEncrypted)
	if saveErr := config.Save(a.cfgPath, old); saveErr != nil {
		a.logger.Printf("cannot save the configuration: %v", saveErr)
	}
	a.mu.Lock()
	a.cfg = old
	a.mu.Unlock()
	a.publishSettings(old)
	if restartErr := a.srv.Restart(settingsOf(old)); restartErr != nil {
		a.logger.Printf("cannot restart the dashboard on the old address: %v", restartErr)
	}
	return err
}

// RegenerateKey generates a new key pair, installs it in the pipeline and
// persists the configuration.
//
// The new key invalidates every phone: the phones must be updated with the
// new public key (docs/protocol.md §6).
func (a *applier) RegenerateKey() (string, string, error) {
	pub, priv, err := crypto.GenerateKeyPair()
	if err != nil {
		return "", "", fmt.Errorf("cannot generate a new key pair: %w", err)
	}

	a.mu.Lock()
	cfg := a.cfg
	cfg.PrivateKeyBase64 = crypto.EncodeKey(priv)
	a.mu.Unlock()

	// The file is written before the pipeline is switched, so that a
	// failing write leaves the program and the file consistent.
	if err := config.Save(a.cfgPath, cfg); err != nil {
		return "", "", fmt.Errorf("cannot save the configuration: %w", err)
	}

	a.pipe.SetKeyPair(pub, priv)

	a.mu.Lock()
	a.previous = a.cfg
	a.cfg = cfg
	a.mu.Unlock()
	a.publishSettings(cfg)

	return crypto.EncodeKey(pub), crypto.Fingerprint(pub), nil
}

// rollback undoes the steps of a failed change.
//
// The listener is rebound to the old port and the pipeline gets the old
// "accept only encrypted" mode.
func (a *applier) rollback(old config.Config, udpChanged, requireChanged bool) {
	if udpChanged {
		if err := a.listener.Rebind(old.UDPPort); err != nil {
			a.logger.Printf("cannot roll back the UDP port to %d: %v", old.UDPPort, err)
		}
	}
	if requireChanged {
		a.pipe.SetRequireEncrypted(old.RequireEncrypted)
	}
}

// publishSettings copies the configuration into the settings source shown by
// the API.
func (a *applier) publishSettings(cfg config.Config) {
	pub, err := cfg.PublicKey()
	if err != nil {
		a.logger.Printf("cannot read the public key: %v", err)
		return
	}
	settings := a.settings.Settings()
	settings.UDPPort = cfg.UDPPort
	settings.HTTPPort = cfg.HTTPPort
	settings.DashboardAccess = cfg.DashboardAccess
	settings.RequireEncrypted = cfg.RequireEncrypted
	settings.PublicKeyBase64 = crypto.EncodeKey(pub)
	a.settings.Set(settings)
}

// settingsOf converts a configuration into the settings shown by the API.
func settingsOf(cfg config.Config) web.Settings {
	settings := web.Settings{
		UDPPort:          cfg.UDPPort,
		HTTPPort:         cfg.HTTPPort,
		DashboardAccess:  cfg.DashboardAccess,
		RequireEncrypted: cfg.RequireEncrypted,
	}
	if pub, err := cfg.PublicKey(); err == nil {
		settings.PublicKeyBase64 = crypto.EncodeKey(pub)
	}
	return settings
}

// checkHTTPAvailable reports whether the dashboard can bind the address of
// the new configuration.
//
// The address of the running server cannot be checked this way: it is
// already taken by the server itself. That case is left to the restart,
// which stops the old server before binding the new one.
func (a *applier) checkHTTPAvailable(old, new config.Config) error {
	if new.HTTPPort == old.HTTPPort {
		// Only the access mode changes: the same port is reused and the
		// restart handles the two addresses.
		return nil
	}
	addr, err := web.BindAddress(new.DashboardAccess, new.HTTPPort)
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("cannot serve the dashboard on %s: %w", addr, err)
	}
	if err := ln.Close(); err != nil {
		return fmt.Errorf("cannot serve the dashboard on %s: %w", addr, err)
	}
	return nil
}
