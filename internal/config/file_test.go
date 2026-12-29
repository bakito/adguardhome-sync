package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
)

func TestConfigFilePathWithSpecifiedPath(t *testing.T) {
	path := uuid.NewString()
	result, err := configFilePath(path)
	if err != nil {
		t.Fatalf("configFilePath(%s) error = %v, want nil", path, err)
	}
	if result != path {
		t.Errorf("configFilePath(%s) result = %s, want %s", path, result, path)
	}
}

func TestConfigFilePathWithEmptyPath(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("failed to os.UserHomeDir(): %v", err)
	}
	result, err := configFilePath("")
	if err != nil {
		t.Fatalf("configFilePath('') error = %v, want nil", err)
	}
	expected := filepath.Join(home, ".adguardhome-sync.yaml")
	if result != expected {
		t.Errorf("configFilePath('') result = %s, want %s", result, expected)
	}
}

func TestAllowUnauthenticated(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("api: {allowUnauthenticated: true}"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Get(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Get().API.AllowUnauthenticated {
		t.Error("expected opt-in from YAML")
	}
	t.Setenv("API_ALLOW_UNAUTHENTICATED", "false")
	cfg, err = Get(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Get().API.AllowUnauthenticated {
		t.Error("environment should override the YAML opt-in")
	}
}

func TestDashboardTheme(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	for _, tc := range []struct {
		yaml string
		dark bool
	}{
		{"api: {port: 8080}", true},
		{"api: {darkMode: false}", false},
		{"api: {darkMode: true}", true},
	} {
		if err := os.WriteFile(path, []byte(tc.yaml), 0o600); err != nil {
			t.Fatal(err)
		}
		cfg := initialConfig()
		_, err := readFile(cfg, path)
		if err != nil {
			t.Fatal(err)
		}
		if got := cfg.API.DarkMode; got != tc.dark {
			t.Errorf("%s: dark mode = %t, want %t", tc.yaml, got, tc.dark)
		}
	}
}
