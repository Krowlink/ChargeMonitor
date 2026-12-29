// Package config loads, validates and saves the ChargeMonitor PC configuration
// file described in docs/desktop.md §3.
//
// The configuration lives in a single JSON file in the user profile directory
// (see DefaultPath). It holds the private key of the receiver and the
// dashboard settings. The file is written atomically, so a crash can never
// truncate the key.
//
// An unreadable file (unparsable JSON, unknown version, invalid value) is
// preserved as "config.json.bad" and replaced by defaults with a NEW key pair;
// the caller receives a Notice that explains what happened.
package config

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"

	"github.com/krowlink/chargemonitor/desktop/internal/crypto"
)

const (
	// Version is the current configuration file version.
	Version = 1

	// DefaultUDPPort is the default port of the UDP receiver
	// (docs/architecture.md §4).
	DefaultUDPPort = 8888

	// DefaultHTTPPort is the default port of the dashboard HTTP server
	// (docs/architecture.md §4).
	DefaultHTTPPort = 8080

	// MinPort and MaxPort are the allowed port numbers
	// (docs/architecture.md §4, PORT_RANGE).
	MinPort = 1024
	MaxPort = 65535
)

// AccessMode selects who may reach the dashboard
// (docs/desktop.md §3, docs/architecture.md §3 D17).
type AccessMode string

const (
	// AccessLocalhost binds the dashboard to 127.0.0.1 (default).
	AccessLocalhost AccessMode = "localhost"

	// AccessLAN binds the dashboard to 0.0.0.0; other machines then get a
	// read-only view.
	AccessLAN AccessMode = "lan"
)

// ValidAccessModes lists the accepted values of dashboard_access.
func ValidAccessModes() []AccessMode {
	return []AccessMode{AccessLocalhost, AccessLAN}
}

// Config is the content of the configuration file.
type Config struct {
	// Version is the configuration file format version.
	Version int `json:"version"`

	// PrivateKeyBase64 is the receiver private key, standard base64 encoded.
	// It is never returned by the API, never shown on the dashboard and
	// never logged.
	PrivateKeyBase64 string `json:"private_key"`

	// UDPPort is the port of the UDP receiver.
	UDPPort int `json:"udp_port"`

	// HTTPPort is the port of the dashboard HTTP server.
	HTTPPort int `json:"http_port"`

	// DashboardAccess is "localhost" or "lan".
	DashboardAccess AccessMode `json:"dashboard_access"`

	// RequireEncrypted rejects plaintext packets when it is true.
	RequireEncrypted bool `json:"require_encrypted"`
}

// NoticeKind classifies a notice returned by Load.
type NoticeKind string

const (
	// NoticeNone means that the configuration file was read normally.
	NoticeNone NoticeKind = ""

	// NoticeCreated means that no configuration file existed and defaults
	// (including a new key pair) were written.
	NoticeCreated NoticeKind = "created"

	// NoticeReset means that the configuration file was unreadable, was
	// preserved as "config.json.bad" and was replaced by defaults with a
	// NEW key pair.
	NoticeReset NoticeKind = "reset"
)

// Notice explains what happened while the configuration file was loaded.
// The dashboard shows it (docs/desktop.md §7).
type Notice struct {
	// Kind classifies the notice.
	Kind NoticeKind `json:"kind"`

	// Message is a human-readable English explanation.
	Message string `json:"message"`
}

// String returns the notice message, or an empty string for NoticeNone.
func (n Notice) String() string {
	return n.Message
}

// Default returns the default configuration with a freshly generated key
// pair.
func Default() (Config, error) {
	_, priv, err := crypto.GenerateKeyPair()
	if err != nil {
		return Config{}, fmt.Errorf("config: cannot generate a key pair: %w", err)
	}
	return Config{
		Version:          Version,
		PrivateKeyBase64: crypto.EncodeKey(priv),
		UDPPort:          DefaultUDPPort,
		HTTPPort:         DefaultHTTPPort,
		DashboardAccess:  AccessLocalhost,
		RequireEncrypted: false,
	}, nil
}

// DefaultPath returns the default location of the configuration file:
// os.UserConfigDir()/chargemonitor/config.json (docs/desktop.md §3).
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("config: cannot determine the user config directory: %w", err)
	}
	return filepath.Join(dir, "chargemonitor", "config.json"), nil
}

// Validate checks a configuration for values that the program cannot use.
// It is reusable by the web layer for the settings endpoints
// (docs/desktop.md §6).
func Validate(cfg Config) error {
	if cfg.Version != Version {
		return fmt.Errorf("config: unsupported version %d (expected %d)", cfg.Version, Version)
	}
	if err := validatePort("udp_port", cfg.UDPPort); err != nil {
		return err
	}
	if err := validatePort("http_port", cfg.HTTPPort); err != nil {
		return err
	}
	switch cfg.DashboardAccess {
	case AccessLocalhost, AccessLAN:
	default:
		return fmt.Errorf("config: invalid dashboard_access %q (expected %q or %q)",
			string(cfg.DashboardAccess), string(AccessLocalhost), string(AccessLAN))
	}
	if _, err := decodePrivateKey(cfg.PrivateKeyBase64); err != nil {
		return err
	}
	return nil
}

func validatePort(name string, port int) error {
	if port < MinPort || port > MaxPort {
		return fmt.Errorf("config: %s must be within %d..%d, got %d", name, MinPort, MaxPort, port)
	}
	return nil
}

// PrivateKey returns the decoded private key of the configuration.
func (c Config) PrivateKey() ([32]byte, error) {
	return decodePrivateKey(c.PrivateKeyBase64)
}

// PublicKey returns the public key derived from the private key. It is the
// value that is copied to the phones; it is not secret.
func (c Config) PublicKey() ([32]byte, error) {
	priv, err := c.PrivateKey()
	if err != nil {
		return [32]byte{}, err
	}
	return crypto.PublicFromPrivate(priv), nil
}

// decodePrivateKey decodes a standard base64 private key of exactly 32 bytes.
func decodePrivateKey(encoded string) ([32]byte, error) {
	if encoded == "" {
		return [32]byte{}, errors.New("config: the private key is empty")
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return [32]byte{}, fmt.Errorf("config: the private key is not valid base64: %w", err)
	}
	if len(raw) != crypto.KeySize {
		return [32]byte{}, fmt.Errorf("config: the private key must decode to exactly %d bytes, got %d",
			crypto.KeySize, len(raw))
	}
	var key [32]byte
	copy(key[:], raw)
	return key, nil
}

// Load reads the configuration file.
//
// A missing file is created with the defaults and a new key pair. An
// unreadable file (unparsable JSON, unknown version, invalid port, invalid
// dashboard_access or an invalid private key) is renamed to "config.json.bad";
// the defaults with a NEW key pair are saved instead and the returned Notice
// explains that the phones need the new public key.
//
// An error is returned only when the configuration directory cannot be
// created or written.
func Load(path string) (Config, Notice, error) {
	var empty Config

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return empty, Notice{}, fmt.Errorf("config: cannot create the directory %s: %w", dir, err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			cfg, gerr := Default()
			if gerr != nil {
				return empty, Notice{}, gerr
			}
			if serr := Save(path, cfg); serr != nil {
				return empty, Notice{}, serr
			}
			return cfg, Notice{
				Kind: NoticeCreated,
				Message: fmt.Sprintf(
					"No configuration file was found, so one was created at %s with the default settings "+
						"and a new key pair. Copy the new public key to your phones.",
					path),
			}, nil
		}
		// The file exists but cannot be read: treat it as unreadable.
		return reset(path, fmt.Sprintf("the file could not be read (%v)", err))
	}

	cfg, reason, ok := parse(data)
	if !ok {
		return reset(path, reason)
	}
	return cfg, Notice{Kind: NoticeNone, Message: ""}, nil
}

// parse reads a configuration file and reports the reason why it is
// unreadable. The second result is empty and the third is true when the
// configuration is valid.
func parse(data []byte) (Config, string, bool) {
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Sprintf("the file is not valid JSON (%v)", err), false
	}
	if cfg.Version != Version {
		return Config{}, fmt.Sprintf("the configuration version %d is unknown (expected %d)",
			cfg.Version, Version), false
	}
	if err := validatePort("udp_port", cfg.UDPPort); err != nil {
		return Config{}, fmt.Sprintf("udp_port is invalid (%v)", err), false
	}
	if err := validatePort("http_port", cfg.HTTPPort); err != nil {
		return Config{}, fmt.Sprintf("http_port is invalid (%v)", err), false
	}
	switch cfg.DashboardAccess {
	case AccessLocalhost, AccessLAN:
	default:
		return Config{}, fmt.Sprintf("dashboard_access %q is invalid (expected %q or %q)",
			string(cfg.DashboardAccess), string(AccessLocalhost), string(AccessLAN)), false
	}
	if _, err := decodePrivateKey(cfg.PrivateKeyBase64); err != nil {
		return Config{}, fmt.Sprintf("the private key is invalid (%v)", err), false
	}
	return cfg, "", true
}

// reset preserves an unreadable configuration file as "config.json.bad" and
// saves the defaults with a NEW key pair.
func reset(path, reason string) (Config, Notice, error) {
	badPath := path + ".bad"
	if err := os.Rename(path, badPath); err != nil {
		return Config{}, Notice{}, fmt.Errorf("config: cannot preserve the unreadable file %s as %s: %w",
			path, badPath, err)
	}

	cfg, err := Default()
	if err != nil {
		return Config{}, Notice{}, err
	}
	if err := Save(path, cfg); err != nil {
		return Config{}, Notice{}, err
	}

	return cfg, Notice{
		Kind: NoticeReset,
		Message: fmt.Sprintf(
			"The configuration file could not be used because %s. It was preserved as %s and the default "+
				"settings were saved with a NEW key pair. Every phone must be updated with the new public key.",
			reason, badPath),
	}, nil
}

// Save writes the configuration file atomically: the content is written to a
// temporary file in the same directory, flushed, synced and then renamed over
// the target, so a crash cannot truncate the file (docs/desktop.md §3).
// On Linux the file mode is 0600.
func Save(path string, cfg Config) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("config: cannot create the directory %s: %w", dir, err)
	}

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("config: cannot encode the configuration: %w", err)
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(dir, ".config-*.tmp")
	if err != nil {
		return fmt.Errorf("config: cannot create a temporary file in %s: %w", dir, err)
	}
	tmpName := tmp.Name()
	cleanup := func() {
		tmp.Close()
		os.Remove(tmpName)
	}

	if runtime.GOOS != "windows" {
		if err := tmp.Chmod(0o600); err != nil {
			cleanup()
			return fmt.Errorf("config: cannot set the file mode of %s: %w", tmpName, err)
		}
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return fmt.Errorf("config: cannot write %s: %w", tmpName, err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("config: cannot flush %s: %w", tmpName, err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("config: cannot close %s: %w", tmpName, err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("config: cannot replace %s: %w", path, err)
	}
	syncDir(dir)
	return nil
}

// syncDir flushes the directory entry so that the rename survives a crash.
// It is best effort: Windows and some file systems do not support it.
func syncDir(dir string) {
	if runtime.GOOS == "windows" {
		return
	}
	d, err := os.Open(dir)
	if err != nil {
		return
	}
	defer d.Close()
	_ = d.Sync()
}
