//go:build linux

package tray

import "os/exec"

// openBrowser opens the URL with xdg-open, the standard opener of the
// freedesktop.org desktop.
//
// The command is started without waiting for it: the browser it launches is
// a separate process that outlives the receiver.
func openBrowser(url string) error {
	cmd := exec.Command("xdg-open", url)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() {
		_ = cmd.Wait()
	}()
	return nil
}
