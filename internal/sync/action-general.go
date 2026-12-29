package sync

import "github.com/bakito/adguardhome-sync/internal/client/model"

var (
	actionProfileInfo = func(ac *actionContext) error {
		if pro, err := ac.client.ProfileInfo(); err != nil {
			return err
		} else if merged := pro.ShouldSyncFor(ac.origin.profileInfo, ac.features().Theme); merged != nil {
			return ac.client.SetProfileInfo(merged)
		}
		return nil
	}
	actionProtection = func(ac *actionContext) error {
		if ac.origin.status.ProtectionEnabled != ac.replicaStatus.ProtectionEnabled {
			return ac.client.ToggleProtection(ac.origin.status.ProtectionEnabled)
		}
		return nil
	}
	actionParental = func(ac *actionContext) error {
		if rp, err := ac.client.Parental(); err != nil {
			return err
		} else if ac.origin.parental != rp {
			return ac.client.ToggleParental(ac.origin.parental)
		}
		return nil
	}
	actionSafeSearchConfig = func(ac *actionContext) error {
		if ssc, err := ac.client.SafeSearchConfig(); err != nil {
			return err
		} else if !ac.origin.safeSearch.Equals(ssc) {
			return ac.client.SetSafeSearchConfig(ac.origin.safeSearch)
		}
		return nil
	}
	actionSafeBrowsing = func(ac *actionContext) error {
		if rs, err := ac.client.SafeBrowsing(); err != nil {
			return err
		} else if ac.origin.safeBrowsing != rs {
			if err = ac.client.ToggleSafeBrowsing(ac.origin.safeBrowsing); err != nil {
				return err
			}
		}
		return nil
	}
	actionQueryLogConfig = func(ac *actionContext) error {
		qlc, err := ac.client.QueryLogConfig()
		if err != nil {
			return err
		}
		if !ac.origin.queryLogConfig.Equals(qlc) {
			return ac.client.SetQueryLogConfig(ac.origin.queryLogConfig)
		}
		return nil
	}
	actionStatsConfig = func(ac *actionContext) error {
		sc, err := ac.client.StatsConfig()
		if err != nil {
			return err
		}
		if !sc.Equals(ac.origin.statsConfig) {
			return ac.client.SetStatsConfig(ac.origin.statsConfig)
		}
		return nil
	}
	actionRewriteSettings = func(ac *actionContext) error {
		rs, err := ac.client.RewriteSettings()
		if err != nil {
			return err
		}
		if !rs.Equals(ac.origin.rewriteSettings) {
			return ac.client.SetRewriteSettings(ac.origin.rewriteSettings)
		}
		return nil
	}
	actionRewriteEntries = func(ac *actionContext) error {
		replicaRewrites, err := ac.client.RewriteEntries()
		if err != nil {
			return err
		}

		a, r, d, u := replicaRewrites.Merge(ac.origin.rewriteEntries)

		if err = ac.client.DeleteRewriteEntries(r...); err != nil {
			return err
		}
		if err = ac.client.AddRewriteEntries(a...); err != nil {
			return err
		}
		if err = ac.client.UpdateRewriteEntries(u...); err != nil {
			return err
		}

		for _, dupl := range d {
			ac.rl.With("domain", dupl.Domain, "answer", dupl.Answer).Warn("Skipping duplicated rewrite from source")
		}
		return nil
	}
	actionFilters = func(ac *actionContext) error {
		rf, err := ac.client.Filtering()
		if err != nil {
			return err
		}

		filters := ac.features().Filters
		var whitelist model.FilterChanges
		if filters.Whitelist {
			whitelist = model.MergeFilters(rf.WhitelistFilters, ac.origin.filters.WhitelistFilters)
		}
		if filters.Blacklist {
			blacklist := model.MergeFilters(rf.Filters, ac.origin.filters.Filters)
			if err = syncFilterType(ac, false, blacklist, whitelist.Remove); err != nil {
				return err
			}
		}
		if filters.Whitelist {
			if err = syncFilterType(ac, true, whitelist, nil); err != nil {
				return err
			}
		}

		if filters.UserRules && !model.EqualsStringSlice(ac.origin.filters.UserRules, rf.UserRules, false) {
			if err = ac.client.SetCustomRules(ac.origin.filters.UserRules); err != nil {
				return err
			}
		}

		if ac.origin.filters.Enabled != nil && ac.origin.filters.Interval != nil &&
			(!ptrEquals(ac.origin.filters.Enabled, rf.Enabled) ||
				!ptrEquals(ac.origin.filters.Interval, rf.Interval)) {
			return ac.client.ToggleFiltering(*ac.origin.filters.Enabled, *ac.origin.filters.Interval)
		}
		return nil
	}

	actionBlockedServicesSchedule = func(ac *actionContext) error {
		rbss, err := ac.client.BlockedServicesSchedule()
		if err != nil {
			return err
		}

		if !ac.origin.blockedServicesSchedule.Equals(rbss) {
			return ac.client.SetBlockedServicesSchedule(ac.origin.blockedServicesSchedule)
		}
		return nil
	}
	actionClientSettings = func(ac *actionContext) error {
		rc, err := ac.client.Clients()
		if err != nil {
			return err
		}

		a, u, r := rc.Merge(ac.origin.clients)

		for _, client := range r {
			if err := ac.client.DeleteClient(client); err != nil {
				ac.rl.With("client-name", client.Name, "error", err).Error("error deleting client setting")
				if !ac.cfg.ContinueOnError {
					return err
				}
			}
		}

		// AdGuard Home rejects duplicate IDs. Update existing clients first
		// so a new client can use an ID they release.
		for _, client := range u {
			if err := ac.client.UpdateClient(client); err != nil {
				ac.rl.With("client-name", client.Name, "error", err).Error("error updating client setting")
				if !ac.cfg.ContinueOnError {
					return err
				}
			}
		}

		for _, client := range a {
			if err := ac.client.AddClient(client); err != nil {
				ac.rl.With("client-name", client.Name, "error", err).Error("error adding client setting")
				if !ac.cfg.ContinueOnError {
					return err
				}
			}
		}

		return nil
	}

	actionDNSAccessLists = func(ac *actionContext) error {
		al, err := ac.client.AccessList()
		if err != nil {
			return err
		}
		if !al.Equals(ac.origin.accessList) {
			return ac.client.SetAccessList(ac.origin.accessList)
		}
		return nil
	}
	actionDNSServerConfig = func(ac *actionContext) error {
		dc, err := ac.client.DNSConfig()
		if err != nil {
			return err
		}

		desired := ac.origin.dnsConfig.Clone()
		desired.Sanitize(ac.rl)

		// Omit local settings from comparisons and updates so concurrent edits survive.
		current := *dc
		current.ExcludeFields(ac.replica.DNSConfigExcludedFields)
		desired.ExcludeFields(ac.replica.DNSConfigExcludedFields)
		if !current.Equals(desired) {
			if err = ac.client.SetDNSConfig(desired); err != nil {
				return err
			}
		}
		return nil
	}
	actionDHCPServerConfig = func(ac *actionContext) error {
		if ac.origin.dhcpServerConfig.HasConfig() {
			sc, err := ac.client.DhcpConfig()
			if err != nil {
				return err
			}
			origClone := ac.origin.dhcpServerConfig.Clone()
			if ac.replica.InterfaceName != "" {
				// overwrite interface name
				origClone.InterfaceName = ac.replica.InterfaceName
			}
			if ac.replica.DHCPServerEnabled != nil {
				// overwrite dhcp enabled
				origClone.Enabled = *ac.replica.DHCPServerEnabled
			}

			if !sc.CleanAndEquals(origClone) {
				return ac.client.SetDhcpConfig(origClone)
			}
		}
		return nil
	}
	actionDHCPStaticLeases = func(ac *actionContext) error {
		sc, err := ac.client.DhcpConfig()
		if err != nil {
			return err
		}

		a, u, r := model.MergeDhcpStaticLeases(sc.StaticLeases, ac.origin.dhcpServerConfig.StaticLeases)

		for _, lease := range r {
			if err := ac.client.DeleteDHCPStaticLease(lease); err != nil {
				ac.rl.With("hostname", lease.Hostname, "error", err).Error("error deleting dhcp static lease")
				if !ac.cfg.ContinueOnError {
					return err
				}
			}
		}

		// Updates are applied before adds: an update may free an IP that a new lease
		// needs (e.g. an IP moves from one MAC to another while the old MAC gets a new IP).
		// AdGuard Home rejects a static lease whose IP is still held by another one.
		for _, lease := range u {
			if err := ac.client.UpdateDHCPStaticLease(lease); err != nil {
				ac.rl.With("hostname", lease.Hostname, "error", err).Error("error updating dhcp static lease")
				if !ac.cfg.ContinueOnError {
					return err
				}
			}
		}

		for _, lease := range a {
			if err := ac.client.AddDHCPStaticLease(lease); err != nil {
				ac.rl.With("hostname", lease.Hostname, "error", err).Error("error adding dhcp static lease")
				if !ac.cfg.ContinueOnError {
					return err
				}
			}
		}
		return nil
	}
	tlsConfig = func(ac *actionContext) error {
		tlsc, err := ac.client.TLSConfig()
		if err != nil {
			return err
		}

		if !tlsc.Equals(ac.origin.tlsConfig) {
			if err := ac.client.SetTLSConfig(ac.origin.tlsConfig); err != nil {
				ac.rl.With("enabled", ac.origin.tlsConfig.Enabled, "error", err).Error("error setting tls config")
				if !ac.cfg.ContinueOnError {
					return err
				}
			}
		}
		return nil
	}
)

func deleteFilter(ac *actionContext, whitelist bool, f model.Filter) error {
	err := ac.client.DeleteFilter(whitelist, f)
	if err != nil {
		ac.rl.With("filter", f.Name, "url", f.Url, "whitelist", whitelist, "error", err).Error("error deleting filter")
	}
	return err
}

func syncFilterType(
	ac *actionContext,
	whitelist bool,
	changes model.FilterChanges,
	otherRemovals map[string]model.Filter,
) error {
	for _, f := range changes.Remove {
		if err := deleteFilter(ac, whitelist, f); err != nil && !ac.cfg.ContinueOnError {
			return err
		}
	}

	refresh := len(changes.Update) > 0
	for _, f := range changes.Add {
		// AdGuard Home requires unique URLs across both lists. Remove only the
		// conflicting entry now and leave unrelated removals in their usual order.
		if old, ok := otherRemovals[f.Url]; ok {
			delete(otherRemovals, f.Url)
			if err := deleteFilter(ac, !whitelist, old); err != nil {
				if !ac.cfg.ContinueOnError {
					return err
				}
				continue
			}
		}
		refresh = true
		if err := ac.client.AddFilter(whitelist, f); err != nil {
			ac.rl.With("filter", f.Name, "url", f.Url, "whitelist", whitelist, "error", err).Error("error adding filter")
			if !ac.cfg.ContinueOnError {
				return err
			}
		}
	}

	for _, f := range changes.Update {
		if err := ac.client.UpdateFilter(whitelist, f); err != nil {
			ac.rl.With("filter", f.Name, "url", f.Url, "whitelist", whitelist, "error", err).Error("error updating filter")
			if !ac.cfg.ContinueOnError {
				return err
			}
		}
	}

	if refresh {
		return ac.client.RefreshFilters(whitelist)
	}
	return nil
}

func ptrEquals[I comparable](a, b *I) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}
