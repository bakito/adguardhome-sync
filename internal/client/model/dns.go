package model

import (
	"fmt"
	"slices"
)

// Only allow settings that AdGuard Home preserves when omitted from /dns_config.
var localDNSFields = map[string]func(*DNSConfig){
	"upstream_mode":    func(c *DNSConfig) { c.UpstreamMode = nil },
	"upstream_timeout": func(c *DNSConfig) { c.UpstreamTimeout = nil },
	"cache_enabled":    func(c *DNSConfig) { c.CacheEnabled = nil },
	"cache_size":       func(c *DNSConfig) { c.CacheSize = nil },
	"cache_optimistic": func(c *DNSConfig) { c.CacheOptimistic = nil },
	"cache_ttl_min":    func(c *DNSConfig) { c.CacheTtlMin = nil },
	"cache_ttl_max":    func(c *DNSConfig) { c.CacheTtlMax = nil },
}

// ValidateDNSConfigExclusions checks the field names before the first sync.
func ValidateDNSConfigExclusions(fields []string) error {
	for _, field := range fields {
		if _, ok := localDNSFields[field]; !ok {
			return fmt.Errorf("unsupported DNS field %q", field)
		}
	}
	// AdGuard Home infers cache_enabled from cache_size when the flag is absent.
	// The TTL bounds must also remain a valid pair.
	for _, pair := range [][2]string{{"cache_enabled", "cache_size"}, {"cache_ttl_min", "cache_ttl_max"}} {
		if slices.Contains(fields, pair[0]) != slices.Contains(fields, pair[1]) {
			return fmt.Errorf("%s and %s must be excluded together", pair[0], pair[1])
		}
	}
	return nil
}

// ExcludeFields omits replica-local settings from comparisons and requests.
func (c *DNSConfig) ExcludeFields(fields []string) {
	for _, field := range fields {
		if omit := localDNSFields[field]; omit != nil {
			omit(c)
		}
	}
}
