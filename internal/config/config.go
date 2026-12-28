package config

import (
	"errors"
	"regexp"
	"time"

	"github.com/caarlos0/env/v11"

	"github.com/bakito/adguardhome-sync/internal/log"
	"github.com/bakito/adguardhome-sync/internal/types"
)

var (
	envReplicasURLPattern = regexp.MustCompile(`^REPLICA(\d+)_URL=(.*)`)
	logger                = log.GetLogger("config")
)

type AppConfig struct {
	cfg      *types.Config
	filePath string
	content  string
}

func (ac *AppConfig) PrintConfigOnly() bool {
	return ac.cfg.PrintConfigOnly
}

func (ac *AppConfig) Get() *types.Config {
	return ac.cfg
}

func (ac *AppConfig) Init() error {
	return ac.cfg.Init()
}

func Get(configFile string, flags Flags) (*AppConfig, error) {
	path, err := configFilePath(configFile)
	if err != nil {
		return nil, err
	}

	if err := validateSchema(path); err != nil {
		return nil, err
	}

	cfg := initialConfig()

	// read yaml config
	var content string
	if content, err = readFile(cfg, path); err != nil {
		return nil, err
	}

	// overwrite from command flags
	if err := readFlags(cfg, flags); err != nil {
		return nil, err
	}

	// *bool field creates issues when already not nil
	cfg.Origin.DHCPServerEnabled = nil // origin filed makes no sense to be set.

	// keep previously set value
	replicaDhcpServer := cfg.Replica.DHCPServerEnabled
	cfg.Replica.DHCPServerEnabled = nil

	// ignore origin and replicas form env parsing as they are handled separately
	replicas := cfg.Replicas
	cfg.Replicas = nil
	replica := cfg.Replica
	cfg.Replica = nil
	origin := cfg.Origin
	cfg.Origin = nil

	// resolve *_FILE env vars (docker secrets)
	if err := resolveEnvFiles(); err != nil {
		return nil, err
	}

	// overwrite from env vars
	if err := env.Parse(cfg); err != nil {
		return nil, err
	}
	if err := env.ParseWithOptions(origin, env.Options{Prefix: "ORIGIN_"}); err != nil {
		return nil, err
	}
	if err := env.ParseWithOptions(replica, env.Options{Prefix: "REPLICA_"}); err != nil {
		return nil, err
	}
	if hasReplicaFeaturesEnv("REPLICA_") {
		if replica.Features == nil {
			f := types.NewFeatures(true)
			replica.Features = &f
		}
		if err := env.ParseWithOptions(replica.Features, env.Options{Prefix: "REPLICA_"}); err != nil {
			return nil, err
		}
	}
	// restore origin and replica
	cfg.Origin = origin
	cfg.Replica = replica
	cfg.Replicas = replicas

	// if not set from env, use previous value
	if cfg.Replica.DHCPServerEnabled == nil {
		cfg.Replica.DHCPServerEnabled = replicaDhcpServer
	}

	if cfg.Replica != nil &&
		cfg.Replica.URL == "" &&
		cfg.Replica.Username == "" {
		cfg.Replica = nil
	}

	if len(cfg.Replicas) > 0 && cfg.Replica != nil {
		return nil, errors.New("mixed replica config in use. " +
			"Do not use single replica and numbered (list) replica config combined")
	}

	if cfg.Replica != nil {
		cfg.Replicas = []types.Replica{*cfg.Replica}
		cfg.Replica = nil
	}

	cfg.Replicas, err = enrichReplicasFromEnv(cfg.Replicas)
	if err != nil {
		return nil, err
	}

	if cfg.ClientTimeoutString != "" {
		cfg.ClientTimeout, err = time.ParseDuration(cfg.ClientTimeoutString)
		if err != nil {
			return nil, err
		}
	}

	return &AppConfig{cfg: cfg, filePath: path, content: content}, nil
}

func initialConfig() *types.Config {
	return &types.Config{
		RunOnStart: true,
		Origin: &types.AdGuardInstance{
			APIPath: "/control",
		},
		Replica: &types.Replica{
			APIPath: "/control",
		},
		API: types.API{
			Port:     8080,
			DarkMode: true,
		},
		Features: types.NewFeatures(true),
	}
}
