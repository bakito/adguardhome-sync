package config

import (
	"fmt"
	"os"
	"sort"
	"strconv"

	"github.com/caarlos0/env/v11"

	"github.com/bakito/adguardhome-sync/internal/types"
)

// Numbered URLs select the replicas. Use each URL's own prefix even when
// the numbers have gaps or the environment lists them out of order.
func enrichReplicasFromEnv(initialReplicas []types.Replica) ([]types.Replica, error) {
	type numberedReplica struct {
		id      int
		replica types.Replica
	}
	var numbered []numberedReplica
	for _, v := range os.Environ() {
		match := envReplicasURLPattern.FindStringSubmatch(v)
		if match == nil {
			continue
		}
		id, err := strconv.Atoi(match[1])
		if err != nil || id < 1 {
			return nil, fmt.Errorf("numbered replica env variables must have a number id >= 1, got %q", v)
		}

		var replica types.Replica
		if id <= len(initialReplicas) {
			initialReplicas[id-1].DeepCopyInto(&replica)
		}
		replica.URL = match[2]
		if err := parseReplicaEnv(&replica, "REPLICA"+match[1]+"_"); err != nil {
			return nil, err
		}
		numbered = append(numbered, numberedReplica{id: id, replica: replica})
	}
	if len(numbered) > 0 {
		// The process environment order is not meaningful; order replicas
		// by their number so REPLICA1 always precedes REPLICA2.
		sort.Slice(numbered, func(i, j int) bool { return numbered[i].id < numbered[j].id })
		replicas := make([]types.Replica, len(numbered))
		for i, n := range numbered {
			replicas[i] = n.replica
		}
		return replicas, nil
	}

	// Without numbered URLs, apply overrides to the configured replicas in place.
	for i := range initialReplicas {
		if err := parseReplicaEnv(&initialReplicas[i], fmt.Sprintf("REPLICA%d_", i+1)); err != nil {
			return nil, err
		}
	}
	return initialReplicas, nil
}

func parseReplicaEnv(replica *types.Replica, prefix string) error {
	// Preserve the configured value unless the environment overrides it.
	dhcpServer := replica.DHCPServerEnabled
	replica.DHCPServerEnabled = nil
	if err := env.ParseWithOptions(replica, env.Options{Prefix: prefix}); err != nil {
		return err
	}
	if hasReplicaFeaturesEnv(prefix) {
		if replica.Features == nil {
			f := types.NewFeatures(true)
			replica.Features = &f
		}
		if err := env.ParseWithOptions(replica.Features, env.Options{Prefix: prefix}); err != nil {
			return err
		}
	}
	if replica.DHCPServerEnabled == nil {
		replica.DHCPServerEnabled = dhcpServer
	}
	if replica.APIPath == "" {
		replica.APIPath = types.DefaultAPIPath
	}
	return nil
}

func hasReplicaFeaturesEnv(prefix string) bool {
	featPrefix := prefix + "FEATURES_"
	for _, v := range os.Environ() {
		if len(v) >= len(featPrefix) && v[:len(featPrefix)] == featPrefix {
			return true
		}
	}
	return false
}
