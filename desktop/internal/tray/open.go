package tray

import "errors"

// OpenBrowser opens the given URL in the default browser of the desktop.
//
// A failure is only reported to the caller: the program keeps running and
// the dashboard URL stays available (docs/desktop.md §8).
func OpenBrowser(url string) error {
	if url == "" {
		return errors.New("tray: there is no URL to open")
	}
	return openBrowser(url)
}
