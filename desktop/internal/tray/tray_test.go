package tray

import (
	"testing"
	"time"
)

// TestTooltip checks the text of the tooltip.
func TestTooltip(t *testing.T) {
	cases := []struct {
		name string
		opts Options
		want string
	}{
		{
			name: "no devices",
			opts: Options{},
			want: "ChargeMonitor - 0 devices online",
		},
		{
			name: "one device",
			opts: Options{
				OnlineDevices: func() int { return 1 },
			},
			want: "ChargeMonitor - 1 device online",
		},
		{
			name: "many devices",
			opts: Options{
				Title:         "ChargeMonitor PC",
				OnlineDevices: func() int { return 3 },
			},
			want: "ChargeMonitor PC - 3 devices online",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.opts.tooltip(); got != tc.want {
				t.Fatalf("tooltip = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestControllerQuit checks that a quit request is kept until the tray is
// ready and that it is only counted once.
func TestControllerQuit(t *testing.T) {
	ctl := NewController()

	ctl.Quit()
	ctl.Quit()

	select {
	case <-ctl.quit:
	case <-time.After(time.Second):
		t.Fatal("the quit request was not kept")
	}
}

// TestDashboardURL checks that the URL of the dashboard is taken from the
// source given in the options.
func TestDashboardURL(t *testing.T) {
	opts := Options{URL: func() string { return "http://localhost:8080" }}
	if got := opts.dashboardURL(); got != "http://localhost:8080" {
		t.Fatalf("URL = %q, want %q", got, "http://localhost:8080")
	}

	empty := Options{}
	if got := empty.dashboardURL(); got != "" {
		t.Fatalf("URL = %q, want an empty string", got)
	}
}

// TestIconBytes checks that the icon of the platform is embedded and is not
// empty.
func TestIconBytes(t *testing.T) {
	if len(iconBytes()) == 0 {
		t.Fatal("the icon of the platform is empty")
	}
	if len(iconICO) == 0 {
		t.Fatal("the Windows icon is empty")
	}
	if len(iconPNG) == 0 {
		t.Fatal("the Linux icon is empty")
	}
}

// TestOpenBrowserEmptyURL checks that an empty URL is refused.
func TestOpenBrowserEmptyURL(t *testing.T) {
	if err := OpenBrowser(""); err == nil {
		t.Fatal("an empty URL was accepted")
	}
}
