//go:build windows

// Logging for Windows builds.
//
// The Windows binary is linked with -H=windowsgui, so it has no console
// window and nothing written to stdout or stderr would ever be seen
// (docs/desktop.md §9). The log therefore goes to chargemonitor.log in
// the config directory, next to config.json.
package main

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"

	"github.com/krowlink/chargemonitor/desktop/internal/config"
)

const (
	// logFileName is the name of the log file in the config directory.
	logFileName = "chargemonitor.log"

	// maxLogFileSize is the size above which the log file is truncated
	// at startup (about 1 MB).
	maxLogFileSize = 1 << 20
)

// openLog opens the log file in the directory of the configuration file.
//
// A log file that is larger than maxLogFileSize is truncated before it is
// opened, so that the log cannot grow without bound. The returned note
// describes what was done and belongs to the first line of the log.
//
// The returned closer closes the log file; it is never nil.
func openLog(configPath string) (io.Writer, func(), string, error) {
	dir := filepath.Dir(configPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, nil, "", fmt.Errorf("log directory %s: %w", dir, err)
	}
	path := filepath.Join(dir, logFileName)

	note := ""
	if info, err := os.Stat(path); err == nil && info.Size() > maxLogFileSize {
		if err := os.Truncate(path, 0); err != nil {
			return nil, nil, "", fmt.Errorf("truncate log file %s: %w", path, err)
		}
		note = "log file truncated at startup (it was larger than 1 MB)"
	}

	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, nil, "", fmt.Errorf("open log file %s: %w", path, err)
	}
	return file, func() { _ = file.Close() }, note, nil
}

// logVersion writes the version into the log file.
//
// The GUI build has no console, so the version that the user asked for
// with --version would otherwise be lost. The line is written in the
// same shape as the start line, so the first line of the log always
// holds the version and the path of the configuration file.
func logVersion(configPath, version string) {
	if configPath == "" {
		var err error
		configPath, err = config.DefaultPath()
		if err != nil {
			return
		}
	}
	writer, closeLog, _, err := openLog(configPath)
	if err != nil {
		return
	}
	defer closeLog()

	logger := log.New(writer, "chargemonitor: ", log.LstdFlags)
	logger.Printf("chargemonitor %s, config %s", version, configPath)
}
