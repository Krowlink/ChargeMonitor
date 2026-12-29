// Command chargemonitor is the PC receiver for the ChargeMonitor project.
//
// It listens for UDP packets from the Android sender, serves a web
// dashboard, shows a tray icon and opens the dashboard in the browser.
//
// The command line flags are documented in docs/desktop.md §2:
// --no-browser, --verbose and --config. The extra --version flag prints
// the build version and exits.
package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"net/netip"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"github.com/krowlink/chargemonitor/desktop/internal/config"
	"github.com/krowlink/chargemonitor/desktop/internal/crypto"
	"github.com/krowlink/chargemonitor/desktop/internal/receiver"
	"github.com/krowlink/chargemonitor/desktop/internal/registry"
	"github.com/krowlink/chargemonitor/desktop/internal/tray"
	"github.com/krowlink/chargemonitor/desktop/internal/web"
)

// version is the build version. It is overridden at build time with
// -ldflags "-X main.version=<version>".
var version = "dev"

// options are the settings given on the command line
// (docs/desktop.md §2).
type options struct {
	// noBrowser keeps the browser closed on start.
	noBrowser bool
	// verbose logs every outcome of the receiving pipeline.
	verbose bool
	// configPath is the configuration file to use. An empty string means
	// the default location of the user profile.
	configPath string
	// versionOnly prints the version and exits.
	versionOnly bool
}

// parseFlags reads the command line.
//
// The flags of the standard flag package are accepted in the forms
// "--no-browser", "-no-browser" and "--no-browser=true".
func parseFlags(args []string) (options, error) {
	fs := flag.NewFlagSet("chargemonitor", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)

	var opts options
	fs.BoolVar(&opts.noBrowser, "no-browser", false,
		"do not open the dashboard in the browser on start")
	fs.BoolVar(&opts.verbose, "verbose", false,
		"log every outcome of the receiving pipeline")
	fs.StringVar(&opts.configPath, "config", "",
		"use another configuration file (development and tests only)")
	fs.BoolVar(&opts.versionOnly, "version", false,
		"print the version and exit")

	if err := fs.Parse(args); err != nil {
		return opts, err
	}
	if fs.NArg() > 0 {
		return opts, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	return opts, nil
}

func main() {
	opts, err := parseFlags(os.Args[1:])
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			// The usage was printed by the flag package.
			os.Exit(0)
		}
		// The command line is not usable, so there is no log yet.
		fmt.Fprintf(os.Stderr, "chargemonitor: fatal: %v\n", err)
		os.Exit(2)
	}

	// The version is printed on stdout: the Windows build has no console,
	// so a user who runs it from a shell sees the answer there.
	if opts.versionOnly {
		fmt.Printf("chargemonitor %s\n", version)
		// The GUI build has no console, so the version is written to the
		// log file as well.
		logVersion(opts.configPath, version)
		return
	}

	logger, closeLog, err := newLogger(opts.configPath)
	if err != nil {
		// The log file could not be opened: fall back to stderr and say
		// so, the program keeps running.
		fmt.Fprintf(os.Stderr, "chargemonitor: cannot open the log file: %v\n", err)
		logger = log.New(os.Stderr, "chargemonitor: ", log.LstdFlags)
	}
	defer closeLog()

	if err := run(logger, opts); err != nil {
		logger.Printf("fatal: %v", err)
		os.Exit(1)
	}
}

// newLogger opens the log destination of the platform and returns a logger
// that writes to it.
//
// On Windows the log is a file in the config directory, because the GUI
// build has no console; on the other platforms it is stderr
// (docs/desktop.md §9). The first line of the log holds the version and
// the path of the configuration file.
func newLogger(configPath string) (*log.Logger, func(), error) {
	cfgPath := configPath
	if cfgPath == "" {
		var err error
		cfgPath, err = config.DefaultPath()
		if err != nil {
			return nil, nil, fmt.Errorf("config path: %w", err)
		}
	}

	writer, closeLog, note, err := openLog(cfgPath)
	if err != nil {
		return nil, nil, err
	}

	logger := log.New(writer, "chargemonitor: ", log.LstdFlags)
	// The first line of the log holds the version and the config path.
	logger.Printf("chargemonitor %s starting, config %s", version, cfgPath)
	if note != "" {
		logger.Printf("%s", note)
	}
	return logger, closeLog, nil
}

// run loads the configuration, starts the receiver, shows the tray and
// blocks until the process is asked to stop.
//
// The tray **Quit** item and the SIGINT/SIGTERM signals share one
// shutdown path: both stop the HTTP server and the UDP listener.
func run(logger *log.Logger, opts options) error {
	cfgPath := opts.configPath
	if cfgPath == "" {
		var err error
		cfgPath, err = config.DefaultPath()
		if err != nil {
			return fmt.Errorf("config path: %w", err)
		}
	}
	cfg, notice, err := config.Load(cfgPath)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	if notice.Kind != config.NoticeNone {
		logger.Printf("notice: %s", notice.Message)
	}

	reg := registry.New(nil, registry.DefaultMaxDevices)

	// Every pipeline outcome is logged only in the verbose mode; without it
	// the log holds the start, the stop and the errors.
	var onEvent receiver.EventFunc
	if opts.verbose {
		onEvent = func(src netip.Addr, outcome receiver.Outcome) {
			logger.Printf("packet from %s: %s", src, outcome)
		}
	}
	pipe := receiver.New(reg, nil, onEvent)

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

	// The dashboard is opened in the browser on start unless the
	// --no-browser flag is given (docs/desktop.md §8).
	if !opts.noBrowser {
		url := srv.URL()
		if url == "" {
			logger.Printf("the dashboard is not running, cannot open the browser")
		} else if err := tray.OpenBrowser(url); err != nil {
			// A failure to open the browser is only logged: the program
			// keeps running.
			logger.Printf("cannot open the browser: %v", err)
		}
	}

	// The tray and the signals share one shutdown path.
	ctl := tray.NewController()
	stopped := make(chan struct{})
	var stopOnce sync.Once
	shutdown := func() {
		stopOnce.Do(func() {
			close(stopped)

			logger.Printf("shutting down")
			srv.Stop()
			listener.Stop()
			ctl.Quit()
		})
	}

	trayOpts := tray.Options{
		Logger:        logger,
		Title:         "ChargeMonitor",
		URL:           srv.URL,
		OnlineDevices: onlineDevices(reg),
		OpenURL: func(url string) {
			if err := tray.OpenBrowser(url); err != nil {
				logger.Printf("cannot open the browser: %v", err)
			}
		},
		Quit: shutdown,
	}

	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM)

	// The tray must run on the main goroutine: the systray library locks
	// the OS thread and builds its window and its message loop there.
	// Every other part of the program runs in goroutines, so the main
	// goroutine waits for the tray here.
	go func() {
		select {
		case sig := <-sigs:
			logger.Printf("got signal %s", sig)
			shutdown()
		case <-stopped:
		}
	}()

	if err := tray.Run(trayOpts, ctl); err != nil {
		// The tray cannot be created: the program continues headless and
		// prints the dashboard URL (docs/desktop.md §8).
		logger.Printf("no tray icon: %v", err)
		if url := srv.URL(); url != "" {
			logger.Printf("dashboard at %s", url)
		}
		<-stopped
		return nil
	}

	// The tray stopped on its own (the user picked **Quit** or the shell
	// closed it): the program stops with it.
	shutdown()
	return nil
}

// onlineDevices returns a function that counts the devices that are
// online.
func onlineDevices(reg *registry.Registry) func() int {
	return func() int {
		n := 0
		for _, d := range reg.Snapshot() {
			if d.Online {
				n++
			}
		}
		return n
	}
}
