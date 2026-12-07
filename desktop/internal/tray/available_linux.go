//go:build linux

package tray

import (
	"errors"
	"fmt"

	"github.com/godbus/dbus/v5"
)

// watcherName is the well-known name of the service that lists the items
// of the system tray (org.kde.StatusNotifierWatcher).
const watcherName = "org.kde.StatusNotifierWatcher"

// watcherPath is the object path of that service.
const watcherPath = "/StatusNotifierWatcher"

// available reports whether a system tray can be used on this machine.
//
// The systray library talks to the StatusNotifierItem specification over
// D-Bus. When there is no session bus, or when no service owns the
// watcher name, there is no system tray: the caller continues headless
// (docs/desktop.md §8).
//
// The session bus is never started on purpose: a program that has no
// desktop must not spawn a D-Bus daemon of its own.
func available() error {
	conn, err := dbus.SessionBusPrivateNoAutoStartup()
	if err != nil {
		return fmt.Errorf("tray: no session bus: %w", err)
	}
	defer conn.Close()

	obj := conn.Object(watcherName, dbus.ObjectPath(watcherPath))
	call := obj.Call("org.freedesktop.DBus.NameHasOwner", 0, watcherName)
	if call.Err != nil {
		return fmt.Errorf("tray: no system tray service (%s): %w", watcherName, call.Err)
	}
	owned, ok := call.Body[0].(bool)
	if !ok {
		return errors.New("tray: the system tray service gave an unexpected answer")
	}
	if !owned {
		return fmt.Errorf("tray: no system tray service (%s)", watcherName)
	}
	return nil
}
