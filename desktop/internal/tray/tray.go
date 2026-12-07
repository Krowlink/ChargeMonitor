// Package tray shows the ChargeMonitor icon in the system tray.
//
// The tray is best-effort: when it cannot be created (for example on a
// Linux desktop without a system tray host) the program continues without
// it and prints the dashboard URL (docs/desktop.md §8).
//
// The tray is built on fyne.io/systray, which talks to the notification
// area of the desktop. On Windows it uses Shell_NotifyIcon and needs an
// .ico image; on Linux it uses the StatusNotifierItem specification over
// D-Bus and needs a PNG image.
package tray

import (
	_ "embed"
	"fmt"
	"log"
	"runtime"
	"sync"
	"time"

	"fyne.io/systray"
)

// iconICO is the Windows icon of the tray.
//
//go:embed icon.ico
var iconICO []byte

// iconPNG is the Linux icon of the tray.
//
//go:embed icon.png
var iconPNG []byte

const (
	// DefaultRefreshInterval is the interval between two refreshes of the
	// tooltip.
	DefaultRefreshInterval = 5 * time.Second

	// ReadyTimeout is the time the tray waits for the icon to be created.
	// When the icon is not there in time, the program continues headless.
	ReadyTimeout = 5 * time.Second
)

// Options configures the tray icon.
type Options struct {
	// Logger receives the messages of the tray. It may be nil.
	Logger *log.Logger

	// Title is the name of the application. It is shown in the tooltip.
	Title string

	// URL returns the URL of the dashboard, or an empty string when the
	// dashboard is not running.
	URL func() string

	// OnlineDevices returns the number of devices that are online. It is
	// shown in the tooltip.
	OnlineDevices func() int

	// OpenURL is called when the user picks "Open dashboard".
	OpenURL func(url string)

	// Quit is called when the user picks "Quit".
	Quit func()

	// RefreshInterval is the interval between two refreshes of the
	// tooltip. Zero means DefaultRefreshInterval.
	RefreshInterval time.Duration
}

// Controller controls a tray icon.
//
// A controller is created before the tray is started, so that a quit
// request that arrives before the icon is up is not lost.
type Controller struct {
	quit     chan struct{}
	quitOnce sync.Once
}

// NewController returns a controller of a tray that is not running yet.
func NewController() *Controller {
	return &Controller{quit: make(chan struct{})}
}

// Quit asks the tray to stop.
//
// It is safe to call it more than once and before the tray is running: the
// tray stops as soon as it is up.
func (c *Controller) Quit() {
	c.quitOnce.Do(func() { close(c.quit) })
}

// Run shows the tray icon and blocks until the tray quits.
//
// Run must be called from the main goroutine: the systray library locks the
// OS thread in its init function and creates its window and its message
// loop on that thread.
//
// An error is returned when the tray cannot be created at all. The caller
// continues headless in that case.
func Run(opts Options, ctl *Controller) error {
	if err := available(); err != nil {
		return err
	}
	if opts.RefreshInterval <= 0 {
		opts.RefreshInterval = DefaultRefreshInterval
	}

	// The tray is stopped only after it is up: systray.Quit() must not be
	// called before the icon exists.
	ready := make(chan struct{})
	go func() {
		<-ctl.quit
		<-ready
		systray.Quit()
	}()

	// The systray library reports a failed icon in its own log only. The
	// watchdog makes the failure visible in the log of the program, so that
	// the user knows that the program runs headless.
	go func() {
		select {
		case <-ready:
		case <-time.After(ReadyTimeout):
			opts.logf("the tray icon was not created, the program runs headless")
		}
	}()

	systray.Run(func() {
		close(ready)
		opts.onReady()
	}, func() {})

	return nil
}

// onReady fills the tray with the icon, the menu and the tooltip and
// starts the refresh of the tooltip.
func (opts Options) onReady() {
	systray.SetTitle(opts.Title)

	open := systray.AddMenuItem("Open dashboard", "Open the ChargeMonitor dashboard in the browser")
	quit := systray.AddMenuItem("Quit", "Stop ChargeMonitor")

	go func() {
		for range open.ClickedCh {
			url := opts.dashboardURL()
			if url == "" {
				opts.logf("the dashboard is not running")
				continue
			}
			if opts.OpenURL != nil {
				opts.OpenURL(url)
			}
		}
	}()

	go func() {
		for range quit.ClickedCh {
			if opts.Quit != nil {
				opts.Quit()
			}
			return
		}
	}()

	go opts.refresh()
}

// refresh keeps the icon and the tooltip up to date.
//
// The systray library calls the ready callback before the system tray of
// the desktop is ready on Linux, so the first calls of SetIcon and
// SetTooltip can be lost. The icon and the tooltip are therefore applied
// again during the first ticks.
func (opts Options) refresh() {
	// The first attempts are short: the icon must appear at once.
	delays := []time.Duration{
		0,
		100 * time.Millisecond,
		300 * time.Millisecond,
		time.Second,
		2 * time.Second,
	}
	for _, d := range delays {
		if d > 0 {
			time.Sleep(d)
		}
		systray.SetIcon(iconBytes())
		systray.SetTooltip(opts.tooltip())
	}

	ticker := time.NewTicker(opts.RefreshInterval)
	defer ticker.Stop()
	for range ticker.C {
		systray.SetTooltip(opts.tooltip())
	}
}

// tooltip returns the text shown when the pointer rests on the icon.
func (opts Options) tooltip() string {
	name := opts.Title
	if name == "" {
		name = "ChargeMonitor"
	}
	n := 0
	if opts.OnlineDevices != nil {
		n = opts.OnlineDevices()
	}
	if n == 1 {
		return fmt.Sprintf("%s - 1 device online", name)
	}
	return fmt.Sprintf("%s - %d devices online", name, n)
}

// dashboardURL returns the URL of the dashboard, or an empty string.
func (opts Options) dashboardURL() string {
	if opts.URL == nil {
		return ""
	}
	return opts.URL()
}

// logf writes a message to the logger of the tray.
func (opts Options) logf(format string, args ...any) {
	if opts.Logger == nil {
		return
	}
	opts.Logger.Printf(format, args...)
}

// iconBytes returns the icon of the platform.
//
// Windows needs an .ico image, Linux a PNG image.
func iconBytes() []byte {
	if runtime.GOOS == "windows" {
		return iconICO
	}
	return iconPNG
}
