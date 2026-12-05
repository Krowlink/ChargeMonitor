// Command chargemonitor is the PC receiver for the ChargeMonitor project.
//
// It listens for UDP packets from the Android sender and serves a web
// dashboard. This version wires the configuration, the registry, the
// receiving pipeline and the UDP listener together; the web server and the
// tray are added in later tasks.
package main

import (
	"fmt"
	"log"
	"net/netip"
	"os"
	"os/signal"
	"syscall"

	"github.com/kurevg/chargemonitor/desktop/internal/config"
	"github.com/kurevg/chargemonitor/desktop/internal/crypto"
	"github.com/kurevg/chargemonitor/desktop/internal/receiver"
	"github.com/kurevg/chargemonitor/desktop/internal/registry"
	"github.com/kurevg/chargemonitor/desktop/internal/web"
)

// version is the build version. It is overridden at build time with
// -ldflags "-X main.version=<version>".
var version = "dev"

func main() {
	logger := log.New(os.Stderr, "chargemonitor: ", log.LstdFlags)
	logger.Printf("chargemonitor %s starting", version)

	if err := run(logger); err != nil {
		logger.Printf("fatal: %v", err)
		os.Exit(1)
	}
}

// run loads the configuration, starts the receiver and blocks until the
// process is asked to stop.
func run(logger *log.Logger) error {
	cfgPath, err := config.DefaultPath()
	if err != nil {
		return fmt.Errorf("config path: %w", err)
	}
	cfg, notice, err := config.Load(cfgPath)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	if notice.Kind != config.NoticeNone {
		logger.Printf("notice: %s", notice.Message)
	}

	reg := registry.New(nil, registry.DefaultMaxDevices)

	// Every pipeline outcome is logged for now; P14 moves this behind the
	// --verbose flag.
	pipe := receiver.New(reg, nil, func(src netip.Addr, outcome receiver.Outcome) {
		logger.Printf("packet from %s: %s", src, outcome)
	})

	priv, err := cfg.PrivateKey()
	if err != nil {
		return fmt.Errorf("private key: %w", err)
	}
	pub, err := cfg.PublicKey()
	if err != nil {
		return fmt.Errorf("public key: %w", err)
	}
	pipe.SetKeyPair(pub, priv)
	pipe.SetRequireEncrypted(cfg.RequireEncrypted)

	listener := receiver.NewListener(func(data []byte, src netip.Addr) {
		pipe.Process(data, src)
	})
	if err := listener.Start(cfg.UDPPort); err != nil {
		// A bind error must not stop the program: the error is shown on the
		// dashboard and in the log (docs/desktop.md §4).
		logger.Printf("cannot listen on UDP :%d: %v", cfg.UDPPort, err)
	} else {
		logger.Printf("listening on UDP :%d", listener.Port())
	}

	// The web server reads the settings from a mutable config source so that
	// later tasks can change them at runtime.
	settings := web.Settings{
		UDPPort:          cfg.UDPPort,
		HTTPPort:         cfg.HTTPPort,
		DashboardAccess:  cfg.DashboardAccess,
		RequireEncrypted: cfg.RequireEncrypted,
		PublicKeyBase64:  crypto.EncodeKey(pub),
	}
	if notice.Kind != config.NoticeNone {
		settings.Notice = notice.Message
	}
	cfgSource := web.NewMutableConfig(settings)

	srv := web.New(reg, web.ReceiverStatus{Pipeline: pipe, Listener: listener}, cfgSource)
	if err := srv.Start(settings); err != nil {
		// A bind error must not stop the program: the error is shown on the
		// dashboard and in the log (docs/desktop.md §4).
		logger.Printf("cannot serve the dashboard: %v", err)
	} else {
		logger.Printf("dashboard at %s", srv.URL())
	}

	// The applier changes the settings of the running program: it rebinds
	// the UDP listener, updates the pipeline and restarts the dashboard
	// (docs/desktop.md §6).
	applier := newApplier(logger, cfgPath, cfg, pipe, listener, srv, cfgSource)
	srv.SetSettingsManager(applier)

	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM)
	<-sigs

	logger.Printf("shutting down")
	srv.Stop()
	listener.Stop()
	return nil
}
