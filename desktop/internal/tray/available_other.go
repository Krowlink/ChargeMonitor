//go:build !linux

package tray

// available reports whether a system tray can be used on this machine.
//
// On Windows the tray is provided by the shell itself, so there is nothing
// to check in advance: the systray library creates the icon with
// Shell_NotifyIcon and only fails when the shell is not reachable.
func available() error {
	return nil
}
