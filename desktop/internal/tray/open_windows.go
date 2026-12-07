//go:build windows

package tray

import "os/exec"

// openBrowser opens the URL with the protocol handler of Windows.
//
// The rundll32 program is started without waiting for it: the browser it
// launches is a separate process that outlives the receiver.
func openBrowser(url string) error {
	cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() {
		_ = cmd.Wait()
	}()
	return nil
}
