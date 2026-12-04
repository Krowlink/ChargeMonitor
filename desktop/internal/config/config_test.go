package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// writeConfigFile writes raw bytes to a file in a temporary directory.
func writeConfigFile(t *testing.T, name string, content []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatalf("cannot write %s: %v", path, err)
	}
	return path
}

// validConfigJSON returns a configuration file content with a valid key.
func validConfigJSON(t *testing.T) []byte {
	t.Helper()
	cfg, err := Default()
	if err != nil {
		t.Fatalf("Default: %v", err)
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	return data
}

func TestLoadMissingFileCreatesDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "chargemonitor", "config.json")

	cfg, notice, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if notice.Kind != NoticeCreated {
		t.Errorf("notice kind = %q, want %q", notice.Kind, NoticeCreated)
	}
	if notice.Message == "" {
		t.Error("the notice message is empty")
	}
	if cfg.Version != Version {
		t.Errorf("version = %d, want %d", cfg.Version, Version)
	}
	if cfg.UDPPort != DefaultUDPPort || cfg.HTTPPort != DefaultHTTPPort {
		t.Errorf("ports = %d/%d, want %d/%d", cfg.UDPPort, cfg.HTTPPort, DefaultUDPPort, DefaultHTTPPort)
	}
	if cfg.DashboardAccess != AccessLocalhost {
		t.Errorf("dashboard_access = %q, want %q", cfg.DashboardAccess, AccessLocalhost)
	}
	if cfg.RequireEncrypted {
		t.Error("require_encrypted = true, want false")
	}
	if _, err := cfg.PrivateKey(); err != nil {
		t.Errorf("PrivateKey: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("the configuration file was not created: %v", err)
	}
}

func TestLoadValidFileRoundTrip(t *testing.T) {
	path := writeConfigFile(t, "config.json", validConfigJSON(t))

	cfg, notice, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if notice.Kind != NoticeNone {
		t.Errorf("notice kind = %q, want %q", notice.Kind, NoticeNone)
	}
	if notice.Message != "" {
		t.Errorf("notice message = %q, want empty", notice.Message)
	}
	if err := Validate(cfg); err != nil {
		t.Errorf("Validate: %v", err)
	}

	priv, err := cfg.PrivateKey()
	if err != nil {
		t.Fatalf("PrivateKey: %v", err)
	}
	pub, err := cfg.PublicKey()
	if err != nil {
		t.Fatalf("PublicKey: %v", err)
	}
	if pub == priv {
		t.Error("the public key equals the private key")
	}
}

func TestSaveAndLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")

	cfg, err := Default()
	if err != nil {
		t.Fatalf("Default: %v", err)
	}
	cfg.UDPPort = 9999
	cfg.HTTPPort = 9000
	cfg.DashboardAccess = AccessLAN
	cfg.RequireEncrypted = true

	if err := Save(path, cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}

	loaded, notice, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if notice.Kind != NoticeNone {
		t.Errorf("notice kind = %q, want %q", notice.Kind, NoticeNone)
	}
	if loaded.UDPPort != cfg.UDPPort || loaded.HTTPPort != cfg.HTTPPort {
		t.Errorf("ports = %d/%d, want %d/%d", loaded.UDPPort, loaded.HTTPPort, cfg.UDPPort, cfg.HTTPPort)
	}
	if loaded.DashboardAccess != cfg.DashboardAccess {
		t.Errorf("dashboard_access = %q, want %q", loaded.DashboardAccess, cfg.DashboardAccess)
	}
	if loaded.RequireEncrypted != cfg.RequireEncrypted {
		t.Errorf("require_encrypted = %v, want %v", loaded.RequireEncrypted, cfg.RequireEncrypted)
	}
	if loaded.PrivateKeyBase64 != cfg.PrivateKeyBase64 {
		t.Error("the private key was not preserved")
	}
}

// TestLoadUnreadableFile checks every unreadable case of docs/desktop.md §3:
// the file is preserved as "config.json.bad", defaults with a NEW key pair
// are saved and the notice explains what happened.
func TestLoadUnreadableFile(t *testing.T) {
	valid := string(validConfigJSON(t))

	cases := []struct {
		name    string
		content string
	}{
		{"unparsable JSON", "{not json"},
		{"unknown version", `{"version":99,"private_key":"` + keyOf(valid) + `","udp_port":8888,"http_port":8080,"dashboard_access":"localhost","require_encrypted":false}`},
		{"udp port too low", `{"version":1,"private_key":"` + keyOf(valid) + `","udp_port":80,"http_port":8080,"dashboard_access":"localhost","require_encrypted":false}`},
		{"http port too high", `{"version":1,"private_key":"` + keyOf(valid) + `","udp_port":8888,"http_port":70000,"dashboard_access":"localhost","require_encrypted":false}`},
		{"invalid dashboard access", `{"version":1,"private_key":"` + keyOf(valid) + `","udp_port":8888,"http_port":8080,"dashboard_access":"public","require_encrypted":false}`},
		{"private key not base64", `{"version":1,"private_key":"not base64!!","udp_port":8888,"http_port":8080,"dashboard_access":"localhost","require_encrypted":false}`},
		{"private key wrong length", `{"version":1,"private_key":"YWJj","udp_port":8888,"http_port":8080,"dashboard_access":"localhost","require_encrypted":false}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := writeConfigFile(t, "config.json", []byte(tc.content))

			cfg, notice, err := Load(path)
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if notice.Kind != NoticeReset {
				t.Errorf("notice kind = %q, want %q", notice.Kind, NoticeReset)
			}
			if !strings.Contains(notice.Message, "public key") {
				t.Errorf("the notice does not mention the public key: %q", notice.Message)
			}

			// The unreadable file is preserved.
			if _, err := os.Stat(path + ".bad"); err != nil {
				t.Errorf("the unreadable file was not preserved: %v", err)
			}

			// The defaults were saved.
			if err := Validate(cfg); err != nil {
				t.Errorf("the saved configuration is invalid: %v", err)
			}
			if cfg.UDPPort != DefaultUDPPort || cfg.HTTPPort != DefaultHTTPPort {
				t.Errorf("ports = %d/%d, want %d/%d", cfg.UDPPort, cfg.HTTPPort, DefaultUDPPort, DefaultHTTPPort)
			}
			if cfg.DashboardAccess != AccessLocalhost {
				t.Errorf("dashboard_access = %q, want %q", cfg.DashboardAccess, AccessLocalhost)
			}

			// A NEW key pair was generated.
			old, err := privateKeyOf(valid)
			if err != nil {
				t.Fatalf("cannot decode the original key: %v", err)
			}
			now, err := cfg.PrivateKey()
			if err != nil {
				t.Fatalf("PrivateKey: %v", err)
			}
			if now == old {
				t.Error("the private key was not regenerated")
			}

			// The new defaults are on disk.
			reloaded, notice2, err := Load(path)
			if err != nil {
				t.Fatalf("Load (second): %v", err)
			}
			if notice2.Kind != NoticeNone {
				t.Errorf("notice kind = %q, want %q", notice2.Kind, NoticeNone)
			}
			if reloaded.PrivateKeyBase64 != cfg.PrivateKeyBase64 {
				t.Error("the saved key pair was not preserved")
			}
		})
	}
}

// keyOf extracts the private key of a JSON configuration.
func keyOf(raw string) string {
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		return ""
	}
	s, _ := m["private_key"].(string)
	return s
}

// privateKeyOf decodes the private key of a JSON configuration.
func privateKeyOf(raw string) ([32]byte, error) {
	return decodePrivateKey(keyOf(raw))
}

func TestSaveLeavesNoTemporaryFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")

	cfg, err := Default()
	if err != nil {
		t.Fatalf("Default: %v", err)
	}
	for i := 0; i < 3; i++ {
		if err := Save(path, cfg); err != nil {
			t.Fatalf("Save: %v", err)
		}
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "config.json" {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Errorf("the directory contains %v, want only config.json", names)
	}
}

func TestSaveFileMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the file mode is not meaningful on Windows")
	}
	path := filepath.Join(t.TempDir(), "config.json")

	cfg, err := Default()
	if err != nil {
		t.Fatalf("Default: %v", err)
	}
	if err := Save(path, cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Errorf("file mode = %o, want 600", got)
	}
}

func TestValidate(t *testing.T) {
	base, err := Default()
	if err != nil {
		t.Fatalf("Default: %v", err)
	}
	if err := Validate(base); err != nil {
		t.Errorf("Validate(defaults): %v", err)
	}

	cases := []struct {
		name   string
		mutate func(*Config)
	}{
		{"udp port too low", func(c *Config) { c.UDPPort = 1023 }},
		{"udp port too high", func(c *Config) { c.UDPPort = 65536 }},
		{"http port too low", func(c *Config) { c.HTTPPort = 0 }},
		{"http port too high", func(c *Config) { c.HTTPPort = 65536 }},
		{"invalid dashboard access", func(c *Config) { c.DashboardAccess = "public" }},
		{"empty dashboard access", func(c *Config) { c.DashboardAccess = "" }},
		{"invalid private key", func(c *Config) { c.PrivateKeyBase64 = "not base64!!" }},
		{"unknown version", func(c *Config) { c.Version = 2 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := base
			tc.mutate(&cfg)
			if err := Validate(cfg); err == nil {
				t.Error("Validate returned no error")
			}
		})
	}
}

func TestValidatePortBoundaries(t *testing.T) {
	base, err := Default()
	if err != nil {
		t.Fatalf("Default: %v", err)
	}
	for _, port := range []int{MinPort, MaxPort} {
		cfg := base
		cfg.UDPPort = port
		cfg.HTTPPort = port
		if err := Validate(cfg); err != nil {
			t.Errorf("Validate(port %d): %v", port, err)
		}
	}
}

func TestDefaultPath(t *testing.T) {
	path, err := DefaultPath()
	if err != nil {
		t.Fatalf("DefaultPath: %v", err)
	}
	if filepath.Base(path) != "config.json" {
		t.Errorf("the file name is %q, want config.json", filepath.Base(path))
	}
	if filepath.Base(filepath.Dir(path)) != "chargemonitor" {
		t.Errorf("the directory name is %q, want chargemonitor", filepath.Base(filepath.Dir(path)))
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Skipf("os.UserConfigDir: %v", err)
	}
	want := filepath.Join(dir, "chargemonitor", "config.json")
	if path != want {
		t.Errorf("path = %q, want %q", path, want)
	}
}

func TestPrivateKeyErrors(t *testing.T) {
	cfg := Config{PrivateKeyBase64: ""}
	if _, err := cfg.PrivateKey(); err == nil {
		t.Error("PrivateKey returned no error for an empty key")
	}
	if _, err := cfg.PublicKey(); err == nil {
		t.Error("PublicKey returned no error for an empty key")
	}
}
