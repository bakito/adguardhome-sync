package config

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/bakito/adguardhome-sync/internal/types"
)

func TestEnrichReplicasFromEnv(t *testing.T) {
	t.Setenv("REPLICA0_URL", "https://origin-env:443")

	_, err := enrichReplicasFromEnv(nil)

	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "numbered replica env variables must have a number id >= 1") {
		t.Errorf("expected error containing 'numbered replica env variables must have a number id >= 1', got '%s'", err.Error())
	}
}

func TestEnrichReplicasFromEnv_SparseIDs(t *testing.T) {
	t.Setenv("REPLICA2_URL", "https://two.example")
	t.Setenv("REPLICA2_API_PATH", "/two")
	t.Setenv("REPLICA3_URL", "https://three.example")
	t.Setenv("REPLICA3_API_PATH", "/three")

	replicas, err := enrichReplicasFromEnv(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(replicas) != 2 {
		t.Fatalf("got %d replicas, want 2", len(replicas))
	}
	paths := make(map[string]string)
	for _, replica := range replicas {
		paths[replica.URL] = replica.APIPath
	}
	if paths["https://two.example"] != "/two" || paths["https://three.example"] != "/three" {
		t.Errorf("unexpected replica paths: %v", paths)
	}
}

func TestEnrichReplicasFromEnv_MatchingFileDefaults(t *testing.T) {
	defaults := types.NewFeatures(true)
	defaults.Theme = false
	initial := []types.Replica{
		{URL: "https://one.example", APIPath: "/one"},
		{URL: "https://two.example", APIPath: "/two", Features: &defaults},
	}
	t.Setenv("REPLICA1_API_PATH", "/unrelated")
	t.Setenv("REPLICA2_URL", "https://new.example")
	t.Setenv("REPLICA2_FEATURES_DNS_REWRITES", "false")

	replicas, err := enrichReplicasFromEnv(initial)
	if err != nil {
		t.Fatal(err)
	}
	if len(replicas) != 1 {
		t.Fatalf("got %d replicas, want 1", len(replicas))
	}
	r := replicas[0]
	if r.URL != "https://new.example" || r.APIPath != "/two" {
		t.Errorf("got URL %q and API path %q, want https://new.example and /two", r.URL, r.APIPath)
	}
	if r.Features == nil || r.Features.DNS.Rewrites || r.Features.Theme {
		t.Error("expected the environment to disable rewrites and the file to keep theme disabled")
	}
	if !defaults.DNS.Rewrites {
		t.Error("environment overrides changed the original file defaults")
	}
}

func TestGet_InvalidNumberedReplicaWithTimeout(t *testing.T) {
	t.Setenv("HTTP_CLIENT_TIMEOUT", "30s")

	t.Run("numbered URL", func(t *testing.T) {
		t.Setenv("REPLICA1_URL", "https://one.example")
		t.Setenv("REPLICA1_FEATURES_THEME", "invalid")

		_, err := Get(filepath.Join(t.TempDir(), "config.yaml"), nil)
		if err == nil || !strings.Contains(err.Error(), "Theme") {
			t.Fatalf("expected a theme parse error, got %v", err)
		}
	})

	t.Run("URL from YAML", func(t *testing.T) {
		t.Setenv("REPLICA1_DHCP_SERVER_ENABLED", "invalid")

		_, err := Get("../../testdata/config_test_replicas.yaml", nil)
		if err == nil || !strings.Contains(err.Error(), "DHCPServerEnabled") {
			t.Fatalf("expected a DHCP server setting parse error, got %v", err)
		}
	})
}

func TestEnrichReplicasFromEnv_OrdersByNumber(t *testing.T) {
	// Set the higher number first: the order of variables in the process
	// environment must not decide the replica order.
	t.Setenv("REPLICA3_URL", "https://three.example")
	t.Setenv("REPLICA2_URL", "https://two.example")

	replicas, err := enrichReplicasFromEnv(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(replicas) != 2 {
		t.Fatalf("got %d replicas, want 2", len(replicas))
	}
	if replicas[0].URL != "https://two.example" || replicas[1].URL != "https://three.example" {
		t.Errorf("got replica order %q, %q; want REPLICA2 before REPLICA3", replicas[0].URL, replicas[1].URL)
	}
}
