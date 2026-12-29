package model

import (
	"fmt"
	"net/netip"
	"slices"
	"strings"

	"github.com/jinzhu/copier"
	"go.uber.org/zap"

	"github.com/bakito/adguardhome-sync/internal/utils"
)

// Clone the config.
func (c *DhcpStatus) Clone() *DhcpStatus {
	clone := &DhcpStatus{}
	_ = copier.Copy(clone, c)
	return clone
}

func (c *DhcpStatus) cleanV4V6() {
	if !c.V4.isValid() {
		c.V4 = DhcpConfigV4{}
	}
	if !c.V6.isValid() {
		c.V6 = DhcpConfigV6{}
	}
}

// CleanAndEquals dhcp server config equal check where V4 and V6 are cleaned in advance.
func (c *DhcpStatus) CleanAndEquals(o *DhcpStatus) bool {
	if c == nil && o == nil {
		return true
	}
	if c == nil || o == nil {
		return false
	}
	c.cleanV4V6()
	o.cleanV4V6()
	return c.Equals(o)
}

// ServerConfig returns the settings accepted by /dhcp/set_config.
// Dynamic leases are runtime state and static leases are synced separately.
func (c *DhcpStatus) ServerConfig() *DhcpConfig {
	if c == nil {
		return nil
	}
	return &DhcpConfig{
		Enabled:       &c.Enabled,
		InterfaceName: &c.InterfaceName,
		V4:            &c.V4,
		V6:            &c.V6,
	}
}

// Equals compares the DHCP server settings.
func (c *DhcpStatus) Equals(o *DhcpStatus) bool {
	return utils.JSONEquals(c.ServerConfig(), o.ServerConfig())
}

func (c *DhcpStatus) HasConfig() bool {
	return c.V4.isValid() || c.V6.isValid()
}

func (j DhcpConfigV4) isValid() bool {
	return j.GatewayIp != "" &&
		j.SubnetMask != "" &&
		j.RangeStart != "" &&
		j.RangeEnd != ""
}

func (j DhcpConfigV6) isValid() bool {
	return j.RangeStart != nil && *j.RangeStart != ""
}

type DhcpStaticLeases []DhcpStaticLease

type dhcpLeaseKey struct {
	mac  string
	ipv6 bool
}

func (l DhcpStaticLease) key() dhcpLeaseKey {
	ip, err := netip.ParseAddr(l.Ip)
	return dhcpLeaseKey{mac: l.Mac, ipv6: err == nil && ip.Unmap().Is6()}
}

// MergeDhcpStaticLeases matches leases by MAC within each address family,
// just as AdGuard Home does when updating a static lease.
func MergeDhcpStaticLeases(replica, origin []DhcpStaticLease) (adds, updates, removes DhcpStaticLeases) {
	current := make(map[dhcpLeaseKey]DhcpStaticLease, len(replica))

	for _, le := range replica {
		current[le.key()] = le
	}

	for _, le := range origin {
		key := le.key()
		if cur, ok := current[key]; ok {
			if !cur.Equals(le) {
				updates = append(updates, le)
			}
			delete(current, key)
		} else {
			adds = append(adds, le)
		}
	}

	for _, rr := range current {
		removes = append(removes, rr)
	}

	return adds, updates, removes
}

// Equals DhcpStaticLease equal check.
func (l DhcpStaticLease) Equals(o DhcpStaticLease) bool {
	return l.Mac == o.Mac && l.Ip == o.Ip && l.Hostname == o.Hostname
}

// Equals dns config equal check.
func (c *DNSConfig) Equals(o *DNSConfig) bool {
	cc := c.Clone()
	oo := o.Clone()
	cc.clean()
	oo.clean()
	cc.Sort()
	oo.Sort()

	return utils.JSONEquals(cc, oo)
}

func (c *DNSConfig) clean() {
	// AdGuard Home v1.0.0 removed the deprecated empty value for upstream_mode.
	// Some versions still report "" for load balancing (which a v1.0.0 replica
	// rejects on post), so normalize it on both sides of a comparison and before posting.
	if c.UpstreamMode != nil && *c.UpstreamMode == "" {
		c.UpstreamMode = new(DNSConfigUpstreamModeLoadBalance)
	}
	if c.EdnsCsUseCustom == nil || !*c.EdnsCsUseCustom {
		c.EdnsCsCustomIp = nil
	}
}

func (c *DNSConfig) Clone() *DNSConfig {
	return utils.Clone(c, &DNSConfig{})
}

// Sort dns config.
func (c *DNSConfig) Sort() {
	if c.UpstreamDns != nil {
		slices.Sort(*c.UpstreamDns)
	}

	if c.BootstrapDns != nil {
		slices.Sort(*c.BootstrapDns)
	}

	if c.LocalPtrUpstreams != nil {
		slices.Sort(*c.LocalPtrUpstreams)
	}
}

// Equals access list equal check.
func (al *AccessList) Equals(o *AccessList) bool {
	return EqualsStringSlice(al.AllowedClients, o.AllowedClients, true) &&
		EqualsStringSlice(al.DisallowedClients, o.DisallowedClients, true) &&
		EqualsStringSlice(al.BlockedHosts, o.BlockedHosts, true)
}

func EqualsStringSlice(a, b *[]string, sortIt bool) bool {
	if a == nil && b == nil {
		return true
	}

	if a == nil || b == nil {
		return false
	}

	aa := *a
	bb := *b
	if sortIt {
		slices.Sort(aa)
		slices.Sort(bb)
	}
	if len(aa) != len(bb) {
		return false
	}
	for i, v := range aa {
		if v != bb[i] {
			return false
		}
	}
	return true
}

// Sort clients.
func (cl *Client) Sort() {
	if cl.Ids != nil {
		slices.Sort(*cl.Ids)
	}
	if cl.Tags != nil {
		slices.Sort(*cl.Tags)
	}
	if cl.BlockedServices != nil {
		slices.Sort(*cl.BlockedServices)
	}
	if cl.Upstreams != nil {
		slices.Sort(*cl.Upstreams)
	}
}

// PrepareDiff so we skip it in diff.
func (cl *Client) PrepareDiff() *string {
	var tz *string
	bss := cl.BlockedServicesSchedule
	if bss != nil && bss.Mon == nil && bss.Tue == nil && bss.Wed == nil &&
		bss.Thu == nil && bss.Fri == nil && bss.Sat == nil && bss.Sun == nil {
		tz = cl.BlockedServicesSchedule.TimeZone
		cl.BlockedServicesSchedule.TimeZone = nil
	}
	return tz
}

// AfterDiff reset after diff.
// PrepareDiff returns a time zone only when it cleared one from an empty schedule.
// A nil tz means the schedule was left unchanged and must not be overwritten.
func (cl *Client) AfterDiff(tz *string) {
	if cl.BlockedServicesSchedule != nil && tz != nil {
		cl.BlockedServicesSchedule.TimeZone = tz
	}
}

// Equals Clients equal check.
func (cl *Client) Equals(o *Client) bool {
	cl.Sort()
	o.Sort()

	bssCl := cl.PrepareDiff()
	bssO := o.PrepareDiff()

	defer func() {
		cl.AfterDiff(bssCl)
		o.AfterDiff(bssO)
	}()

	return utils.JSONEquals(cl, o)
}

// Add ac client.
func (clients *Clients) Add(cl Client) {
	if clients.Clients == nil {
		clients.Clients = &ClientsArray{cl}
	} else {
		clients.Clients = new(append(*clients.Clients, cl))
	}
}

// Merge merge Clients.
func (clients *Clients) Merge(other *Clients) (adds, removes, updates []*Client) {
	current := make(map[string]*Client)
	if clients.Clients != nil {
		cc := *clients.Clients
		for _, client := range cc {
			current[*client.Name] = &client
		}
	}

	expected := make(map[string]*Client)
	if other.Clients != nil {
		oc := *other.Clients
		for _, client := range oc {
			expected[*client.Name] = &client
		}
	}

	for _, cl := range expected {
		if oc, ok := current[*cl.Name]; ok {
			if !cl.Equals(oc) {
				updates = append(updates, cl)
			}
			delete(current, *cl.Name)
		} else {
			adds = append(adds, cl)
		}
	}

	for _, rr := range current {
		removes = append(removes, rr)
	}

	return adds, updates, removes
}

func (s *RewriteSettings) Equals(settings *RewriteSettings) bool {
	return s.Enabled == settings.Enabled
}

// Key RewriteEntry key.
func (re *RewriteEntry) Key() string {
	var d string
	var a string
	if re.Domain != nil {
		d = *re.Domain
	}
	if re.Answer != nil {
		a = *re.Answer
	}
	return fmt.Sprintf("%s#%s", d, a)
}

// RewriteEntries list of RewriteEntry.
type (
	RewriteEntries []RewriteEntry
	RewriteUpdates []RewriteUpdate
)

// Merge RewriteEntries.
func (rwe *RewriteEntries) Merge(other *RewriteEntries) (adds, removes, duplicates RewriteEntries, updates RewriteUpdates) {
	type replicaEntry struct {
		entry     RewriteEntry
		duplicate bool
	}
	current := make(map[string]replicaEntry, len(*rwe))
	for _, rr := range *rwe {
		key := rr.Key()
		_, exists := current[key]
		current[key] = replicaEntry{entry: rr, duplicate: exists}
	}

	seen := make(map[string]bool, len(*other))
	for _, rr := range *other {
		key := rr.Key()
		if seen[key] {
			duplicates = append(duplicates, rr)
			continue
		}
		seen[key] = true

		cr, ok := current[key]
		if !ok || cr.duplicate {
			// AdGuard Home deletes all matching domain/answer pairs at once.
			// Leave duplicate keys in current for removal and restore the desired entry once.
			adds = append(adds, rr)
			continue
		}

		delete(current, key)
		if cr.entry.Enabled != nil && (rr.Enabled == nil || *rr.Enabled != *cr.entry.Enabled) {
			updates = append(updates, RewriteUpdate{
				Target: &cr.entry,
				Update: &rr,
			})
		}
	}

	for _, rr := range current {
		removes = append(removes, rr.entry)
	}

	return adds, removes, duplicates, updates
}

// FilterChanges keeps removals keyed by URL so a move can release its old entry before adding the new one.
type FilterChanges struct {
	Add, Update []Filter
	Remove      map[string]Filter
}

func MergeFilters(replica, origin *[]Filter) FilterChanges {
	var changes FilterChanges
	if replica != nil {
		changes.Remove = make(map[string]Filter, len(*replica))
		for _, f := range *replica {
			changes.Remove[f.Url] = f
		}
	}

	if origin != nil {
		for _, f := range *origin {
			if current, ok := changes.Remove[f.Url]; ok {
				if !current.Equals(&f) {
					changes.Update = append(changes.Update, f)
				}
				delete(changes.Remove, f.Url)
			} else {
				changes.Add = append(changes.Add, f)
			}
		}
	}
	return changes
}

// Equals Filter equal check.
func (f *Filter) Equals(o *Filter) bool {
	return f.Enabled == o.Enabled && f.Url == o.Url && f.Name == o.Name
}

// Equals GetQueryLogConfigResponse equal check.
func (qlc *GetQueryLogConfigResponse) Equals(o *GetQueryLogConfigResponse) bool {
	return utils.JSONEquals(qlc, o)
}

func ptrEquals[T comparable](a, b *T) bool {
	if a == nil && b == nil {
		return true
	}
	var aa T
	if a != nil {
		aa = *a
	}
	var bb T
	if b != nil {
		bb = *b
	}

	return aa == bb
}

// EnableConfig API struct.
type EnableConfig struct {
	Enabled bool `json:"enabled"`
}

func (ssc *SafeSearchConfig) Equals(o *SafeSearchConfig) bool {
	return ptrEquals(ssc.Enabled, o.Enabled) &&
		ptrEquals(ssc.Bing, o.Bing) &&
		ptrEquals(ssc.Duckduckgo, o.Duckduckgo) &&
		ptrEquals(ssc.Ecosia, o.Ecosia) &&
		ptrEquals(ssc.Google, o.Google) &&
		ptrEquals(ssc.Pixabay, o.Pixabay) &&
		ptrEquals(ssc.Yandex, o.Yandex) &&
		ptrEquals(ssc.Youtube, o.Youtube)
}

func (pi *ProfileInfo) Equals(o *ProfileInfo, withTheme bool) bool {
	return pi.Language == o.Language && (!withTheme || pi.Theme == o.Theme)
}

func (pi *ProfileInfo) ShouldSyncFor(o *ProfileInfo, withTheme bool) *ProfileInfo {
	if pi.Equals(o, withTheme) {
		return nil
	}
	merged := &ProfileInfo{Name: pi.Name, Language: pi.Language, Theme: pi.Theme}
	if o.Language != "" {
		merged.Language = o.Language
	}
	if withTheme && o.Theme != "" {
		merged.Theme = o.Theme
	}
	if merged.Name == "" || merged.Language == "" ||
		(merged.Language == pi.Language && (!withTheme || merged.Theme == pi.Theme)) {
		return nil
	}
	return merged
}

// Equals compares two schedules, taking the blocked service IDs as a set: their
// order carries no meaning, and an instance may hold them in a different order.
func (bss *BlockedServicesSchedule) Equals(o *BlockedServicesSchedule) bool {
	return utils.JSONEquals(bss.WithSortedIDs(), o.WithSortedIDs())
}

// WithSortedIDs returns a copy of the schedule with its IDs sorted, leaving the
// schedule itself unchanged.
func (bss *BlockedServicesSchedule) WithSortedIDs() *BlockedServicesSchedule {
	if bss == nil || bss.Ids == nil {
		return bss
	}
	sorted := *bss
	ids := slices.Sorted(slices.Values(*bss.Ids))
	sorted.Ids = &ids
	return &sorted
}

func (bss *BlockedServicesSchedule) ServicesString() string {
	return ArrayString(bss.Ids)
}

func ArrayString(a *[]string) string {
	if a == nil {
		return "[]"
	}
	// Sort a copy: sorting *a in place reordered the caller's slice, such as the
	// origin's schedule logged before it is sent to a replica (#1014).
	sorted := slices.Sorted(slices.Values(*a))
	return fmt.Sprintf("[%s]", strings.Join(sorted, ","))
}

func (c *DNSConfig) Sanitize(l *zap.SugaredLogger) {
	// disable UsePrivatePtrResolvers if not configured
	// https://github.com/AdguardTeam/AdGuardHome/issues/6820
	if c.UsePrivatePtrResolvers != nil && *c.UsePrivatePtrResolvers &&
		(c.LocalPtrUpstreams == nil || len(*c.LocalPtrUpstreams) == 0) {
		l.Warn(
			"disabling replica 'Use private reverse DNS resolvers' as no 'Private reverse DNS servers' are configured on origin",
		)
		c.UsePrivatePtrResolvers = new(false)
	}

	c.clean()
}

// Equals GetStatsConfigResponse equal check.
func (sc *GetStatsConfigResponse) Equals(o *GetStatsConfigResponse) bool {
	return utils.JSONEquals(sc, o)
}

func NewStats() *Stats {
	return &Stats{
		NumBlockedFiltering:     new(0),
		NumReplacedParental:     new(0),
		NumReplacedSafesearch:   new(0),
		NumReplacedSafebrowsing: new(0),
		NumDnsQueries:           new(0),

		BlockedFiltering:     new(make([]int, 24)),
		DnsQueries:           new(make([]int, 24)),
		ReplacedParental:     new(make([]int, 24)),
		ReplacedSafebrowsing: new(make([]int, 24)),
	}
}

func (s *Stats) Add(other *Stats) {
	s.NumBlockedFiltering = addInt(s.NumBlockedFiltering, other.NumBlockedFiltering)
	s.NumReplacedSafebrowsing = addInt(s.NumReplacedSafebrowsing, other.NumReplacedSafebrowsing)
	s.NumDnsQueries = addInt(s.NumDnsQueries, other.NumDnsQueries)
	s.NumReplacedSafesearch = addInt(s.NumReplacedSafesearch, other.NumReplacedSafesearch)
	s.NumReplacedParental = addInt(s.NumReplacedParental, other.NumReplacedParental)

	s.BlockedFiltering = sumUp(s.BlockedFiltering, other.BlockedFiltering)
	s.DnsQueries = sumUp(s.DnsQueries, other.DnsQueries)
	s.ReplacedParental = sumUp(s.ReplacedParental, other.ReplacedParental)
	s.ReplacedSafebrowsing = sumUp(s.ReplacedSafebrowsing, other.ReplacedSafebrowsing)
}

func addInt(t, add *int) *int {
	if add != nil {
		return new(*t + *add)
	}
	return t
}

func sumUp(t, o *[]int) *[]int {
	if o != nil {
		tt := *t
		oo := *o
		var sum []int
		for i := range tt {
			v := tt[i]
			// other may be shorter: it is empty when the statistics are disabled
			if i < len(oo) {
				v += oo[i]
			}
			sum = append(sum, v)
		}
		return &sum
	}
	return t
}

func (c *TlsConfig) Equals(config *TlsConfig) bool {
	return utils.JSONEquals(c, config)
}
