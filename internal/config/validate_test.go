package config

import (
	"testing"

	"github.com/go-faker/faker/v4"
	"gopkg.in/yaml.v3"

	"github.com/bakito/adguardhome-sync/internal/types"
)

func TestValidateSchema(t *testing.T) {
	tests := []struct {
		name       string
		configFile string
		expectFail bool
	}{
		{"Should be valid - simple filter", "../../testdata/config/config-valid-simple-filter.yaml", false},
		{"Should be valid - detailed filter", "../../testdata/config/config-valid-detailed-filter.yaml", false},
		{"Should be valid if file doesn't exist", "../../testdata/config/foo.bar", false},
		{"Should fail if file is not yaml", "../../go.mod", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateSchema(tt.configFile)
			if (err != nil) != tt.expectFail {
				t.Errorf("validateSchema(%s) error = %v, expectFail %v", tt.configFile, err, tt.expectFail)
			}
		})
	}
}

func TestValidateHTTPClientTimeout(t *testing.T) {
	for _, tt := range []struct {
		timeout string
		valid   bool
	}{
		{"1ns", true},
		{"1us", true},
		{"1µs", true},
		{"500ms", true},
		{"1.5s", true},
		{"2m", true},
		{"1h", true},
		{"1h30m", true},
		{"2m0.5s250ms", true},
		{"500", false},
		{"1d", false},
		{"1m30", false},
		{"1.2.3s", false},
		{"1x5s", false},
		{"1msjunk", false},
		{"-1s", false},
	} {
		t.Run(tt.timeout, func(t *testing.T) {
			err := validateYAML([]byte("httpClientTimeout: '" + tt.timeout + "'"))
			if (err == nil) != tt.valid {
				t.Errorf("validateYAML() error = %v, want valid = %t", err, tt.valid)
			}
		})
	}
}

func TestValidateConfigWithAllFieldsRandomlyPopulated(t *testing.T) {
	cfg := &types.Config{}

	err := faker.FakeData(cfg)
	if err != nil {
		t.Fatalf("failed to faker.FakeData(cfg): %v", err)
	}

	data, err := yaml.Marshal(&cfg)
	if err != nil {
		t.Fatalf("failed to yaml.Marshal(&cfg): %v", err)
	}

	err = validateYAML(data)
	if err != nil {
		t.Errorf("validateYAML(data) error = %v, want nil", err)
	}
}

func TestValidateConfigWithEmptyFile(t *testing.T) {
	var data []byte
	err := validateYAML(data)
	if err != nil {
		t.Errorf("validateYAML(data) error = %v, want nil", err)
	}
}
