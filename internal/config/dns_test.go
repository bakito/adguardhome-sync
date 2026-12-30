package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestDNSConfigExcludedFields(t *testing.T) {
	const single = "replica: {url: 'http://replica', dnsConfigExcludedFields: [upstream_mode]}"
	for _, tt := range []struct {
		name    string
		yaml    string
		env     map[string]string
		want    []string
		wantErr string
	}{
		{name: "default", yaml: "replica: {url: 'http://replica'}"},
		{name: "empty list", yaml: "replica: {url: 'http://replica', dnsConfigExcludedFields: []}"},
		{name: "single replica", yaml: single, want: []string{"upstream_mode"}},
		{
			name: "single environment",
			env: map[string]string{
				"REPLICA_URL":                        "http://replica",
				"REPLICA_DNS_CONFIG_EXCLUDED_FIELDS": "upstream_mode, upstream_timeout",
			},
			want: []string{"upstream_mode", "upstream_timeout"},
		},
		{
			name: "numbered override",
			yaml: "replicas: [{url: 'http://replica', dnsConfigExcludedFields: [upstream_mode]}]",
			env:  map[string]string{"REPLICA1_DNS_CONFIG_EXCLUDED_FIELDS": "cache_enabled,cache_size"},
			want: []string{"cache_enabled", "cache_size"},
		},
		{
			name: "empty environment preserves YAML",
			yaml: single,
			env:  map[string]string{"REPLICA_DNS_CONFIG_EXCLUDED_FIELDS": ""},
			want: []string{"upstream_mode"},
		},
		{
			name: "sparse file",
			env: map[string]string{
				"REPLICA7_URL": "http://replica",
				"REPLICA7_DNS_CONFIG_EXCLUDED_FIELDS_FILE": writeSecret(t, "cache_ttl_min,cache_ttl_max,cache_optimistic\n"),
			},
			want: []string{"cache_ttl_min", "cache_ttl_max", "cache_optimistic"},
		},
		{
			name:    "unknown field",
			yaml:    "replica: {url: 'http://replica', dnsConfigExcludedFields: [upstream_dns]}",
			wantErr: `unsupported DNS field "upstream_dns"`,
		},
		{
			name:    "empty entry",
			yaml:    single,
			env:     map[string]string{"REPLICA_DNS_CONFIG_EXCLUDED_FIELDS": "upstream_mode, ,cache_size"},
			wantErr: `unsupported DNS field ""`,
		},
		{
			name:    "unpaired cache size",
			env:     map[string]string{"REPLICA4_URL": "http://replica", "REPLICA4_DNS_CONFIG_EXCLUDED_FIELDS": "cache_size"},
			wantErr: "replica 4 dnsConfigExcludedFields: cache_enabled and cache_size must be excluded together",
		},
		{
			name:    "unpaired cache flag",
			yaml:    "replica: {url: 'http://replica', dnsConfigExcludedFields: [cache_enabled]}",
			wantErr: "cache_enabled and cache_size must be excluded together",
		},
		{
			name:    "unpaired minimum TTL",
			yaml:    "replicas: [{url: 'http://replica', dnsConfigExcludedFields: [cache_ttl_min]}]",
			wantErr: "cache_ttl_min and cache_ttl_max must be excluded together",
		},
		{
			name:    "unpaired maximum TTL",
			yaml:    "replica: {url: 'http://replica', dnsConfigExcludedFields: [cache_ttl_max]}",
			wantErr: "cache_ttl_min and cache_ttl_max must be excluded together",
		},
		{
			name:    "wrong type",
			yaml:    "replica: {url: 'http://replica', dnsConfigExcludedFields: upstream_mode}",
			wantErr: "dnsConfigExcludedFields",
		},
		{
			name:    "origin",
			yaml:    "origin: {url: 'http://origin', dnsConfigExcludedFields: [upstream_mode]}",
			wantErr: "dnsConfigExcludedFields",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "sync.yaml")
			if err := os.WriteFile(path, []byte(tt.yaml), 0o600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("FEATURES_DNS_REWRITES", "false")
			for name, value := range tt.env {
				t.Setenv(name, value)
				if target, ok := strings.CutSuffix(name, fileSuffix); ok {
					unsetOnCleanup(t, target)
				}
			}
			app, err := Get(path, nil)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("got error %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			cfg := app.Get()
			if len(cfg.Replicas) != 1 {
				t.Fatalf("got %d replicas, want 1", len(cfg.Replicas))
			}
			replica := cfg.Replicas[0]
			if got := replica.DNSConfigExcludedFields; !slices.Equal(got, tt.want) {
				t.Errorf("excluded fields = %q, want %q", got, tt.want)
			}
			if replica.Features != nil || replica.EffectiveFeatures(cfg.Features).DNS.Rewrites {
				t.Error("expected replica to inherit global features")
			}
		})
	}
}
