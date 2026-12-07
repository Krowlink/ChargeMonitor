//go:build !windows

// Logging for every platform except Windows.
//
// The program keeps its console on these platforms, so the log goes to
// stderr (docs/desktop.md §9).
package main

import (
	"io"
	"os"
)

// openLog returns stderr as the log destination.
//
// The configuration path is not used here: the config directory holds
// the configuration file only.
func openLog(configPath string) (io.Writer, func(), string, error) {
	return os.Stderr, func() {}, "", nil
}

// logVersion writes the version to stderr.
//
// The program keeps its console on these platforms, so the version is
// already printed there; nothing more is needed.
func logVersion(configPath, version string) {}
