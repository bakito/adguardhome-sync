package model_test

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/bakito/adguardhome-sync/internal/client/model"
	"github.com/bakito/adguardhome-sync/internal/types"
)

func TestMergeDhcpStaticLeases(t *testing.T) {
	tests := []struct {
		name        string
		l           []model.DhcpStaticLease
		other       []model.DhcpStaticLease
		wantAdds    int
		wantUpdates int
		wantRemoves int
	}{
		{
			name:        "both nil",
			l:           nil,
			other:       nil,
			wantAdds:    0,
			wantUpdates: 0,
			wantRemoves: 0,
		},
		{
			name: "add lease",
			l:    []model.DhcpStaticLease{},
			other: []model.DhcpStaticLease{
				{Mac: "mac1", Ip: "1.1.1.1", Hostname: "host1"},
			},
			wantAdds:    1,
			wantUpdates: 0,
			wantRemoves: 0,
		},
		{
			name: "remove lease",
			l: []model.DhcpStaticLease{
				{Mac: "mac1", Ip: "1.1.1.1", Hostname: "host1"},
			},
			other:       []model.DhcpStaticLease{},
			wantAdds:    0,
			wantUpdates: 0,
			wantRemoves: 1,
		},
		{
			name: "no change",
			l: []model.DhcpStaticLease{
				{Mac: "mac1", Ip: "1.1.1.1", Hostname: "host1"},
			},
			other: []model.DhcpStaticLease{
				{Mac: "mac1", Ip: "1.1.1.1", Hostname: "host1"},
			},
			wantAdds:    0,
			wantUpdates: 0,
			wantRemoves: 0,
		},
		{
			name: "update IP",
			l: []model.DhcpStaticLease{
				{Mac: "mac1", Ip: "1.1.1.1", Hostname: "host1"},
			},
			other: []model.DhcpStaticLease{
				{Mac: "mac1", Ip: "1.1.1.2", Hostname: "host1"},
			},
			wantAdds:    0,
			wantUpdates: 1,
			wantRemoves: 0,
		},
		{
			name: "update Hostname",
			l: []model.DhcpStaticLease{
				{Mac: "mac1", Ip: "1.1.1.1", Hostname: "host1"},
			},
			other: []model.DhcpStaticLease{
				{Mac: "mac1", Ip: "1.1.1.1", Hostname: "host2"},
			},
			wantAdds:    0,
			wantUpdates: 1,
			wantRemoves: 0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			adds, updates, removes := model.MergeDhcpStaticLeases(tt.l, tt.other)
			if len(adds) != tt.wantAdds {
				t.Errorf("adds length = %d, want %d", len(adds), tt.wantAdds)
			}
			if len(updates) != tt.wantUpdates {
				t.Errorf("updates length = %d, want %d", len(updates), tt.wantUpdates)
			}
			if len(removes) != tt.wantRemoves {
				t.Errorf("removes length = %d, want %d", len(removes), tt.wantRemoves)
			}
		})
	}
}

func TestMergeDhcpStaticLeasesDualStack(t *testing.T) {
	const mac = "02:00:00:00:00:01"
	v4 := model.DhcpStaticLease{Mac: mac, Ip: "192.0.2.10", Hostname: "printer"}
	v6 := model.DhcpStaticLease{Mac: mac, Ip: "2001:db8::10", Hostname: "printer"}
	other := model.DhcpStaticLease{Mac: "02:00:00:00:00:02", Ip: "192.0.2.20", Hostname: "laptop"}
	changed := model.DhcpStaticLease{Mac: mac, Ip: "2001:db8::11", Hostname: "printer"}
	mapped := model.DhcpStaticLease{Mac: mac, Ip: "::ffff:192.0.2.11", Hostname: "printer"}
	type leases = model.DhcpStaticLeases
	both := leases{v4, v6}

	for _, tt := range []struct {
		name                   string
		replica, origin        leases
		adds, updates, removes leases
	}{
		{name: "unchanged", replica: both, origin: both},
		{name: "reordered", replica: both, origin: leases{v6, v4}},
		{name: "add IPv4", replica: leases{v6}, origin: both, adds: leases{v4}},
		{name: "remove IPv4", replica: leases{v4, v6, other}, origin: leases{v6, other}, removes: leases{v4}},
		{name: "update IPv6", replica: both, origin: leases{v4, changed}, updates: leases{changed}},
		{name: "replace IPv4 with IPv6", replica: leases{v4}, origin: leases{v6}, adds: leases{v6}, removes: leases{v4}},
		{name: "update mapped IPv4", replica: both, origin: leases{mapped, v6}, updates: leases{mapped}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			adds, updates, removes := model.MergeDhcpStaticLeases(tt.replica, tt.origin)
			if !slices.Equal(adds, tt.adds) || !slices.Equal(updates, tt.updates) || !slices.Equal(removes, tt.removes) {
				t.Errorf("got adds %v, updates %v, removes %v, want %v, %v, %v",
					adds, updates, removes, tt.adds, tt.updates, tt.removes)
			}
		})
	}
}

func TestAccessList_Equals(t *testing.T) {
	tests := []struct {
		name string
		al   *model.AccessList
		o    *model.AccessList
		want bool
	}{
		{
			name: "equal",
			al: &model.AccessList{
				AllowedClients: &[]string{"a", "b"},
			},
			o: &model.AccessList{
				AllowedClients: &[]string{"b", "a"},
			},
			want: true,
		},
		{
			name: "not equal",
			al: &model.AccessList{
				AllowedClients: &[]string{"a", "b"},
			},
			o: &model.AccessList{
				AllowedClients: &[]string{"c", "a"},
			},
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.al.Equals(tt.o); got != tt.want {
				t.Errorf("Equals() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSafeSearchConfig_Equals(t *testing.T) {
	tests := []struct {
		name string
		ssc  *model.SafeSearchConfig
		o    *model.SafeSearchConfig
		want bool
	}{
		{
			name: "equal",
			ssc:  &model.SafeSearchConfig{Enabled: new(true)},
			o:    &model.SafeSearchConfig{Enabled: new(true)},
			want: true,
		},
		{
			name: "not equal",
			ssc:  &model.SafeSearchConfig{Enabled: new(true)},
			o:    &model.SafeSearchConfig{Enabled: new(false)},
			want: false,
		},
		{
			name: "not equal bing",
			ssc:  &model.SafeSearchConfig{Enabled: new(true), Bing: new(true)},
			o:    &model.SafeSearchConfig{Enabled: new(true), Bing: new(false)},
			want: false,
		},
		{
			name: "not equal duckduckgo",
			ssc:  &model.SafeSearchConfig{Enabled: new(true), Duckduckgo: new(true)},
			o:    &model.SafeSearchConfig{Enabled: new(true), Duckduckgo: new(false)},
			want: false,
		},
		{
			name: "not equal ecosia",
			ssc:  &model.SafeSearchConfig{Enabled: new(true), Ecosia: new(true)},
			o:    &model.SafeSearchConfig{Enabled: new(true), Ecosia: new(false)},
			want: false,
		},
		{
			name: "not equal google",
			ssc:  &model.SafeSearchConfig{Enabled: new(true), Google: new(true)},
			o:    &model.SafeSearchConfig{Enabled: new(true), Google: new(false)},
			want: false,
		},
		{
			name: "not equal pixabay",
			ssc:  &model.SafeSearchConfig{Enabled: new(true), Pixabay: new(true)},
			o:    &model.SafeSearchConfig{Enabled: new(true), Pixabay: new(false)},
			want: false,
		},
		{
			name: "not equal yandex",
			ssc:  &model.SafeSearchConfig{Enabled: new(true), Yandex: new(true)},
			o:    &model.SafeSearchConfig{Enabled: new(true), Yandex: new(false)},
			want: false,
		},
		{
			name: "not equal youtube",
			ssc:  &model.SafeSearchConfig{Enabled: new(true), Youtube: new(true)},
			o:    &model.SafeSearchConfig{Enabled: new(true), Youtube: new(false)},
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.ssc.Equals(tt.o); got != tt.want {
				t.Errorf("Equals() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestProfileInfo_Equals(t *testing.T) {
	tests := []struct {
		name      string
		pi        *model.ProfileInfo
		o         *model.ProfileInfo
		withTheme bool
		want      bool
	}{
		{
			name:      "equal with theme",
			pi:        &model.ProfileInfo{Language: "en", Theme: "dark"},
			o:         &model.ProfileInfo{Language: "en", Theme: "dark"},
			withTheme: true,
			want:      true,
		},
		{
			name:      "not equal with theme",
			pi:        &model.ProfileInfo{Language: "en", Theme: "dark"},
			o:         &model.ProfileInfo{Language: "en", Theme: "light"},
			withTheme: true,
			want:      false,
		},
		{
			name:      "equal without theme",
			pi:        &model.ProfileInfo{Language: "en", Theme: "dark"},
			o:         &model.ProfileInfo{Language: "en", Theme: "light"},
			withTheme: false,
			want:      true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.pi.Equals(tt.o, tt.withTheme); got != tt.want {
				t.Errorf("Equals() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestProfileInfo_ShouldSyncFor(t *testing.T) {
	tests := []struct {
		name      string
		pi        *model.ProfileInfo
		o         *model.ProfileInfo
		withTheme bool
		want      *model.ProfileInfo
	}{
		{
			name:      "equal",
			pi:        &model.ProfileInfo{Name: "a", Language: "en", Theme: "light"},
			o:         &model.ProfileInfo{Name: "a", Language: "en", Theme: "light"},
			withTheme: false,
			want:      nil,
		},
		{
			name:      "should sync language",
			pi:        &model.ProfileInfo{Name: "a", Language: "en"},
			o:         &model.ProfileInfo{Name: "a", Language: "de"},
			withTheme: false,
			want:      &model.ProfileInfo{Name: "a", Language: "de"},
		},
		{
			name:      "should sync theme",
			pi:        &model.ProfileInfo{Name: "a", Language: "en", Theme: "light"},
			o:         &model.ProfileInfo{Name: "a", Language: "en", Theme: "dark"},
			withTheme: true,
			want:      &model.ProfileInfo{Name: "a", Language: "en", Theme: "dark"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.pi.ShouldSyncFor(tt.o, tt.withTheme)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ShouldSyncFor() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestBlockedServicesSchedule_Equals(t *testing.T) {
	tests := []struct {
		name string
		bss  *model.BlockedServicesSchedule
		o    *model.BlockedServicesSchedule
		want bool
	}{
		{
			name: "equal",
			bss:  &model.BlockedServicesSchedule{Ids: &[]string{"a"}},
			o:    &model.BlockedServicesSchedule{Ids: &[]string{"a"}},
			want: true,
		},
		{
			name: "not equal",
			bss:  &model.BlockedServicesSchedule{Ids: &[]string{"a"}},
			o:    &model.BlockedServicesSchedule{Ids: &[]string{"b"}},
			want: false,
		},
		{
			name: "same ids in another order",
			bss:  &model.BlockedServicesSchedule{Ids: &[]string{"youtube", "tiktok", "discord"}},
			o:    &model.BlockedServicesSchedule{Ids: &[]string{"discord", "tiktok", "youtube"}},
			want: true,
		},
		{
			name: "same ids, other schedule",
			bss: &model.BlockedServicesSchedule{
				Ids:      &[]string{"b", "a"},
				Schedule: &model.Schedule{TimeZone: new("Local")},
			},
			o: &model.BlockedServicesSchedule{
				Ids:      &[]string{"a", "b"},
				Schedule: &model.Schedule{TimeZone: new("UTC")},
			},
			want: false,
		},
		{
			name: "nil ids and no ids",
			bss:  &model.BlockedServicesSchedule{},
			o:    &model.BlockedServicesSchedule{Ids: nil},
			want: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bssIDs := idsOf(tt.bss)
			oIDs := idsOf(tt.o)
			if got := tt.bss.Equals(tt.o); got != tt.want {
				t.Errorf("Equals() = %v, want %v", got, tt.want)
			}
			if !reflect.DeepEqual(idsOf(tt.bss), bssIDs) || !reflect.DeepEqual(idsOf(tt.o), oIDs) {
				t.Errorf("Equals() reordered the ids: %v %v", idsOf(tt.bss), idsOf(tt.o))
			}
		})
	}
}

func idsOf(bss *model.BlockedServicesSchedule) []string {
	if bss == nil || bss.Ids == nil {
		return nil
	}
	return append([]string(nil), *bss.Ids...)
}

// ServicesString is logged before the origin's schedule is sent to a replica.
// Sorting the ids in place reordered the origin's own schedule, so the first
// replica of every sync run saw a difference that the others did not (#1014).
func TestBlockedServicesSchedule_ServicesStringLeavesIdsInOrder(t *testing.T) {
	bss := &model.BlockedServicesSchedule{Ids: &[]string{"youtube", "discord", "tiktok"}}

	if got := bss.ServicesString(); got != "[discord,tiktok,youtube]" {
		t.Errorf("ServicesString() = %v, want [discord,tiktok,youtube]", got)
	}
	if want := []string{"youtube", "discord", "tiktok"}; !reflect.DeepEqual(*bss.Ids, want) {
		t.Errorf("ServicesString() reordered the ids to %v, want %v", *bss.Ids, want)
	}
}

func TestBlockedServicesSchedule_ServicesString(t *testing.T) {
	tests := []struct {
		name string
		bss  *model.BlockedServicesSchedule
		want string
	}{
		{
			name: "nil",
			bss:  &model.BlockedServicesSchedule{Ids: nil},
			want: "[]",
		},
		{
			name: "sorted",
			bss:  &model.BlockedServicesSchedule{Ids: &[]string{"b", "a"}},
			want: "[a,b]",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.bss.ServicesString(); got != tt.want {
				t.Errorf("ServicesString() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestStats_Add(t *testing.T) {
	s1 := model.NewStats()
	s2 := &model.Stats{
		NumDnsQueries: new(10),
		DnsQueries:    new(make([]int, 24)),
	}
	(*s2.DnsQueries)[0] = 5

	s1.Add(s2)
	if *s1.NumDnsQueries != 10 {
		t.Errorf("NumDnsQueries = %d, want 10", *s1.NumDnsQueries)
	}
	if (*s1.DnsQueries)[0] != 5 {
		t.Errorf("DnsQueries[0] = %d, want 5", (*s1.DnsQueries)[0])
	}
}

func TestTlsConfig_Equals(t *testing.T) {
	tests := []struct {
		name string
		c    *model.TlsConfig
		o    *model.TlsConfig
		want bool
	}{
		{
			name: "equal",
			c:    &model.TlsConfig{ServerName: new("a")},
			o:    &model.TlsConfig{ServerName: new("a")},
			want: true,
		},
		{
			name: "not equal",
			c:    &model.TlsConfig{ServerName: new("a")},
			o:    &model.TlsConfig{ServerName: new("b")},
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.c.Equals(tt.o); got != tt.want {
				t.Errorf("Equals() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestGetStatsConfigResponse_Equals(t *testing.T) {
	tests := []struct {
		name string
		sc   *model.GetStatsConfigResponse
		o    *model.GetStatsConfigResponse
		want bool
	}{
		{
			name: "equal",
			sc:   &model.GetStatsConfigResponse{Interval: 1.0},
			o:    &model.GetStatsConfigResponse{Interval: 1.0},
			want: true,
		},
		{
			name: "not equal",
			sc:   &model.GetStatsConfigResponse{Interval: 1.0},
			o:    &model.GetStatsConfigResponse{Interval: 2.0},
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.sc.Equals(tt.o); got != tt.want {
				t.Errorf("Equals() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestFilteringStatus_ParseJSON(t *testing.T) {
	b, err := os.ReadFile("../../../testdata/filtering-status.json")
	if err != nil {
		t.Fatalf("failed to read test data: %v", err)
	}
	fs := &model.FilterStatus{}
	if err := json.Unmarshal(b, fs); err != nil {
		t.Fatalf("failed to unmarshal JSON: %v", err)
	}
}

func TestMergeFilters(t *testing.T) {
	url := "https://" + uuid.NewString()

	tests := []struct {
		name           string
		originFilters  []model.Filter
		replicaFilters []model.Filter
		wantAdded      int
		wantUpdated    int
		wantDeleted    int
		check          func(t *testing.T, changes model.FilterChanges)
	}{
		{
			name:           "should add a missing filter",
			originFilters:  []model.Filter{{Url: url}},
			replicaFilters: []model.Filter{},
			wantAdded:      1,
			check: func(t *testing.T, changes model.FilterChanges) {
				t.Helper()
				if changes.Add[0].Url != url {
					t.Errorf("expected added filter URL %s, got %s", url, changes.Add[0].Url)
				}
			},
		},
		{
			name:           "should remove additional filter",
			originFilters:  []model.Filter{},
			replicaFilters: []model.Filter{{Url: url}},
			wantDeleted:    1,
			check: func(t *testing.T, changes model.FilterChanges) {
				t.Helper()
				if changes.Remove[url].Url != url {
					t.Errorf("expected deleted filter URL %s, got %s", url, changes.Remove[url].Url)
				}
			},
		},
		{
			name: "should update existing filter when enabled differs",
			originFilters: []model.Filter{
				{Url: url, Enabled: true},
			},
			replicaFilters: []model.Filter{
				{Url: url, Enabled: false},
			},
			wantUpdated: 1,
			check: func(t *testing.T, changes model.FilterChanges) {
				t.Helper()
				if !changes.Update[0].Enabled {
					t.Error("expected updated filter to be enabled")
				}
			},
		},
		{
			name: "should update existing filter when name differs",
			originFilters: []model.Filter{
				{Url: url, Name: "name1"},
			},
			replicaFilters: []model.Filter{
				{Url: url, Name: "name2"},
			},
			wantUpdated: 1,
			check: func(t *testing.T, changes model.FilterChanges) {
				t.Helper()
				if changes.Update[0].Name != "name1" {
					t.Errorf("expected updated filter name 'name1', got '%s'", changes.Update[0].Name)
				}
			},
		},
		{
			name: "should have no changes",
			originFilters: []model.Filter{
				{Url: url},
			},
			replicaFilters: []model.Filter{
				{Url: url},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			changes := model.MergeFilters(&tt.replicaFilters, &tt.originFilters)
			if len(changes.Add) != tt.wantAdded {
				t.Errorf("added = %d, want %d", len(changes.Add), tt.wantAdded)
			}
			if len(changes.Update) != tt.wantUpdated {
				t.Errorf("updated = %d, want %d", len(changes.Update), tt.wantUpdated)
			}
			if len(changes.Remove) != tt.wantDeleted {
				t.Errorf("deleted = %d, want %d", len(changes.Remove), tt.wantDeleted)
			}
			if tt.check != nil {
				tt.check(t, changes)
			}
		})
	}
}

func TestAdGuardInstance_Key(t *testing.T) {
	url := "https://" + uuid.NewString()
	apiPath := "/" + uuid.NewString()
	i := &types.AdGuardInstance{URL: url, APIPath: apiPath}
	want := url + "#" + apiPath
	if got := i.Key(); got != want {
		t.Errorf("Key() = %s, want %s", got, want)
	}
}

func TestRewriteEntry_Key(t *testing.T) {
	domain := uuid.NewString()
	answer := uuid.NewString()
	re := &model.RewriteEntry{Domain: &domain, Answer: &answer}
	want := domain + "#" + answer
	if got := re.Key(); got != want {
		t.Errorf("Key() = %s, want %s", got, want)
	}
}

func TestGetQueryLogConfigResponse_Equals(t *testing.T) {
	tests := []struct {
		name string
		a    model.GetQueryLogConfigResponse
		b    model.GetQueryLogConfigResponse
		want bool
	}{
		{
			name: "should be equal",
			a:    model.GetQueryLogConfigResponse{Enabled: true, Interval: 1, AnonymizeClientIp: true},
			b:    model.GetQueryLogConfigResponse{Enabled: true, Interval: 1, AnonymizeClientIp: true},
			want: true,
		},
		{
			name: "should not be equal when enabled differs",
			a:    model.GetQueryLogConfigResponse{Enabled: true},
			b:    model.GetQueryLogConfigResponse{Enabled: false},
			want: false,
		},
		{
			name: "should not be equal when interval differs",
			a:    model.GetQueryLogConfigResponse{Interval: 1},
			b:    model.GetQueryLogConfigResponse{Interval: 2},
			want: false,
		},
		{
			name: "should not be equal when anonymizeClientIP differs",
			a:    model.GetQueryLogConfigResponse{AnonymizeClientIp: true},
			b:    model.GetQueryLogConfigResponse{AnonymizeClientIp: false},
			want: false,
		},
		{
			name: "should not be equal when ignored differs",
			a:    model.GetQueryLogConfigResponse{Ignored: []string{"a"}},
			b:    model.GetQueryLogConfigResponse{Ignored: []string{"b"}},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.a.Equals(&tt.b); got != tt.want {
				t.Errorf("Equals() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestRewriteEntries_Merge(t *testing.T) {
	domain := uuid.NewString()

	tests := []struct {
		name        string
		originRE    model.RewriteEntries
		replicaRE   model.RewriteEntries
		wantAdded   int
		wantRemoved int
		wantSkipped int
		wantUpdated int
	}{
		{
			name:      "should add a missing rewrite entry",
			originRE:  model.RewriteEntries{{Domain: &domain}},
			replicaRE: model.RewriteEntries{},
			wantAdded: 1,
		},
		{
			name:        "should remove additional rewrite entry",
			originRE:    model.RewriteEntries{},
			replicaRE:   model.RewriteEntries{{Domain: &domain}},
			wantRemoved: 1,
		},
		{
			name:      "should have no changes",
			originRE:  model.RewriteEntries{{Domain: &domain}},
			replicaRE: model.RewriteEntries{{Domain: &domain}},
		},
		{
			name:        "should restore the desired rewrite after deleting target duplicates",
			originRE:    model.RewriteEntries{{Domain: &domain}},
			replicaRE:   model.RewriteEntries{{Domain: &domain}, {Domain: &domain}},
			wantAdded:   1,
			wantRemoved: 1,
		},
		{
			name:        "should delete unwanted target duplicates only once",
			replicaRE:   model.RewriteEntries{{Domain: &domain}, {Domain: &domain}, {Domain: &domain}},
			wantRemoved: 1,
		},
		{
			name:        "should skip a source duplicate",
			originRE:    model.RewriteEntries{{Domain: &domain}, {Domain: &domain}},
			replicaRE:   model.RewriteEntries{{Domain: &domain}},
			wantSkipped: 1,
		},
		{
			name:        "should restore only one rewrite when both sides have duplicates",
			originRE:    model.RewriteEntries{{Domain: &domain}, {Domain: &domain}},
			replicaRE:   model.RewriteEntries{{Domain: &domain}, {Domain: &domain}},
			wantAdded:   1,
			wantRemoved: 1,
			wantSkipped: 1,
		},
		{
			name:        "should update a changed",
			originRE:    model.RewriteEntries{{Domain: &domain, Enabled: new(true)}},
			replicaRE:   model.RewriteEntries{{Domain: &domain, Enabled: new(false)}},
			wantUpdated: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, r, d, u := tt.replicaRE.Merge(&tt.originRE)
			if len(a) != tt.wantAdded {
				t.Errorf("added = %d, want %d", len(a), tt.wantAdded)
			}
			if len(r) != tt.wantRemoved {
				t.Errorf("removed = %d, want %d", len(r), tt.wantRemoved)
			}
			if len(d) != tt.wantSkipped {
				t.Errorf("skipped = %d, want %d", len(d), tt.wantSkipped)
			}
			if len(u) != tt.wantUpdated {
				t.Errorf("updated = %d, want %d", len(u), tt.wantUpdated)
			}
		})
	}
}

func TestConfig_UniqueReplicas(t *testing.T) {
	url := "https://" + uuid.NewString()
	apiPath := "/" + uuid.NewString()

	tests := []struct {
		name string
		cfg  types.Config
		want int
	}{
		{
			name: "should be empty if nothing defined",
			cfg:  types.Config{},
			want: 0,
		},
		{
			name: "should be empty if replica url is not set",
			cfg:  types.Config{Replica: &types.Replica{URL: ""}},
			want: 0,
		},
		{
			name: "should be empty if replicas url is not set",
			cfg:  types.Config{Replicas: []types.Replica{{URL: ""}}},
			want: 0,
		},
		{
			name: "should return only one replica if same url and apiPath",
			cfg: types.Config{
				Replica: &types.Replica{URL: url, APIPath: apiPath},
				Replicas: []types.Replica{
					{URL: url, APIPath: apiPath},
					{URL: url, APIPath: apiPath},
				},
			},
			want: 1,
		},
		{
			name: "should return 3 one replicas if urls are different",
			cfg: types.Config{
				Replica: &types.Replica{URL: url, APIPath: apiPath},
				Replicas: []types.Replica{
					{URL: url + "1", APIPath: apiPath},
					{URL: url, APIPath: apiPath + "1"},
				},
			},
			want: 3,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := tt.cfg.UniqueReplicas()
			if len(r) != tt.want {
				t.Errorf("UniqueReplicas() len = %d, want %d", len(r), tt.want)
			}
		})
	}

	t.Run("should set default api apiPath if not set", func(t *testing.T) {
		cfg := types.Config{
			Replica:  &types.Replica{URL: url},
			Replicas: []types.Replica{{URL: url + "1"}},
		}
		r := cfg.UniqueReplicas()
		if len(r) != 2 {
			t.Errorf("len = %d, want 2", len(r))
		}
		if r[0].APIPath != types.DefaultAPIPath {
			t.Errorf("APIPath[0] = %s, want %s", r[0].APIPath, types.DefaultAPIPath)
		}
		if r[1].APIPath != types.DefaultAPIPath {
			t.Errorf("APIPath[1] = %s, want %s", r[1].APIPath, types.DefaultAPIPath)
		}
	})
}

func TestClients_Merge(t *testing.T) {
	name := uuid.NewString()
	disallowed := true

	tests := []struct {
		name           string
		originClients  func() *model.Clients
		replicaClients model.Clients
		wantAdded      int
		wantUpdated    int
		wantDeleted    int
		check          func(t *testing.T, a, u, d []*model.Client)
	}{
		{
			name: "should add a missing client",
			originClients: func() *model.Clients {
				c := &model.Clients{}
				c.Add(model.Client{Name: &name})
				return c
			},
			replicaClients: model.Clients{},
			wantAdded:      1,
			check: func(t *testing.T, a, _, _ []*model.Client) {
				t.Helper()
				if *a[0].Name != name {
					t.Errorf("expected added client name %s, got %s", name, *a[0].Name)
				}
			},
		},
		{
			name: "should remove additional client",
			originClients: func() *model.Clients {
				return &model.Clients{}
			},
			replicaClients: func() model.Clients {
				c := model.Clients{}
				c.Add(model.Client{Name: &name})
				return c
			}(),
			wantDeleted: 1,
			check: func(t *testing.T, _, _, d []*model.Client) {
				t.Helper()
				if *d[0].Name != name {
					t.Errorf("expected deleted client name %s, got %s", name, *d[0].Name)
				}
			},
		},
		{
			name: "should update existing client when name differs",
			originClients: func() *model.Clients {
				c := &model.Clients{}
				c.Add(model.Client{Name: &name, FilteringEnabled: &disallowed})
				return c
			},
			replicaClients: func() model.Clients {
				c := model.Clients{}
				c.Add(model.Client{Name: &name, FilteringEnabled: new(!disallowed)})
				return c
			}(),
			wantUpdated: 1,
			check: func(t *testing.T, _, u, _ []*model.Client) {
				t.Helper()
				if *u[0].FilteringEnabled != disallowed {
					t.Errorf("expected updated client filtering enabled %v, got %v", disallowed, *u[0].FilteringEnabled)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, u, d := tt.replicaClients.Merge(tt.originClients())
			if len(a) != tt.wantAdded {
				t.Errorf("added = %d, want %d", len(a), tt.wantAdded)
			}
			if len(u) != tt.wantUpdated {
				t.Errorf("updated = %d, want %d", len(u), tt.wantUpdated)
			}
			if len(d) != tt.wantDeleted {
				t.Errorf("deleted = %d, want %d", len(d), tt.wantDeleted)
			}
			if tt.check != nil {
				tt.check(t, a, u, d)
			}
		})
	}
}

func TestClient_Equals(t *testing.T) {
	cl1 := &model.Client{
		Name:                    new("foo"),
		BlockedServicesSchedule: &model.Schedule{TimeZone: new("UTC")},
	}
	cl2 := &model.Client{
		Name:                    new("foo"),
		BlockedServicesSchedule: &model.Schedule{TimeZone: new("Local")},
	}

	if !cl1.Equals(cl2) {
		t.Error("should equal if only timezone differs on empty blocked service schedule")
	}

	cl3 := &model.Client{
		Name: new("foo"),
		BlockedServicesSchedule: &model.Schedule{
			TimeZone: new("Europe/Berlin"),
			Mon:      &model.DayRange{Start: new(float32(1)), End: new(float32(99))},
		},
	}
	cl4 := &model.Client{
		Name: new("foo"),
		BlockedServicesSchedule: &model.Schedule{
			TimeZone: new("Europe/Berlin"),
			Mon:      &model.DayRange{Start: new(float32(1)), End: new(float32(99))},
		},
	}
	if !cl3.Equals(cl4) {
		t.Error("expected equal")
	}
	if tz := cl3.BlockedServicesSchedule.TimeZone; tz == nil || *tz != "Europe/Berlin" {
		t.Errorf("time zone = %v, want Europe/Berlin", tz)
	}
}

func TestBlockedServices_Equals(t *testing.T) {
	t.Run("should be equal", func(t *testing.T) {
		s1 := &[]string{"a", "b"}
		s2 := &[]string{"b", "a"}
		if !model.EqualsStringSlice(s1, s2, true) {
			t.Error("expected equal")
		}
	})
	t.Run("should not be equal different values", func(t *testing.T) {
		s1 := &[]string{"a", "b"}
		s2 := &[]string{"B", "a"}
		if model.EqualsStringSlice(s1, s2, true) {
			t.Error("expected not equal")
		}
	})
	t.Run("should not be equal different length", func(t *testing.T) {
		s1 := &[]string{"a", "b"}
		s2 := &[]string{"b", "a", "c"}
		if model.EqualsStringSlice(s1, s2, true) {
			t.Error("expected not equal")
		}
	})
}

func TestDNSConfig_ExcludeFields(t *testing.T) {
	const input = `{
		"upstream_mode":"parallel", "upstream_timeout":10, "cache_optimistic":false,
		"cache_enabled":true, "cache_size":4096, "cache_ttl_min":0, "cache_ttl_max":60, "ratelimit":42
	}`
	for _, excluded := range [][]string{
		{"upstream_mode"},
		{"upstream_timeout"},
		{"cache_optimistic"},
		{"cache_enabled", "cache_size"},
		{"cache_ttl_min", "cache_ttl_max"},
	} {
		t.Run(excluded[0], func(t *testing.T) {
			if err := model.ValidateDNSConfigExclusions(excluded); err != nil {
				t.Fatal(err)
			}
			var config model.DNSConfig
			if err := json.Unmarshal([]byte(input), &config); err != nil {
				t.Fatal(err)
			}
			config.ExcludeFields(excluded)
			data, err := json.Marshal(config)
			if err != nil {
				t.Fatal(err)
			}
			var want, got map[string]json.RawMessage
			if err := json.Unmarshal([]byte(input), &want); err != nil {
				t.Fatal(err)
			}
			for _, name := range excluded {
				delete(want, name)
			}
			if err := json.Unmarshal(data, &got); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("excluding %v from %s produced %s", excluded, input, data)
			}
		})
	}
	for _, field := range []string{"unknown", "cache_size", "cache_enabled", "cache_ttl_min", "cache_ttl_max"} {
		if err := model.ValidateDNSConfigExclusions([]string{field}); err == nil {
			t.Errorf("accepted %q on its own", field)
		}
	}
}

func TestDNSConfig_Equals(t *testing.T) {
	t.Run("should be equal", func(t *testing.T) {
		dc1 := &model.DNSConfig{LocalPtrUpstreams: new([]string{"a"})}
		dc2 := &model.DNSConfig{LocalPtrUpstreams: new([]string{"a"})}
		if !dc1.Equals(dc2) {
			t.Error("expected equal")
		}
	})
	t.Run("should not be equal", func(t *testing.T) {
		dc1 := &model.DNSConfig{LocalPtrUpstreams: new([]string{"a"})}
		dc2 := &model.DNSConfig{LocalPtrUpstreams: new([]string{"b"})}
		if dc1.Equals(dc2) {
			t.Error("expected not equal")
		}
	})
	t.Run("should be equal when EdnsCsUseCustom is false even if EdnsCsCustomIp differs", func(t *testing.T) {
		dc1 := &model.DNSConfig{EdnsCsUseCustom: new(false), EdnsCsCustomIp: new("1.1.1.1")}
		dc2 := &model.DNSConfig{EdnsCsUseCustom: new(false), EdnsCsCustomIp: new("8.8.8.8")}
		if !dc1.Equals(dc2) {
			t.Error("expected equal")
		}
	})
	t.Run("should be equal when EdnsCsUseCustom is nil even if EdnsCsCustomIp differs", func(t *testing.T) {
		dc1 := &model.DNSConfig{EdnsCsCustomIp: new("1.1.1.1")}
		dc2 := &model.DNSConfig{EdnsCsCustomIp: new("8.8.8.8")}
		if !dc1.Equals(dc2) {
			t.Error("expected equal")
		}
	})
	t.Run("should not be equal when EdnsCsUseCustom is true and EdnsCsCustomIp differs", func(t *testing.T) {
		dc1 := &model.DNSConfig{EdnsCsUseCustom: new(true), EdnsCsCustomIp: new("1.1.1.1")}
		dc2 := &model.DNSConfig{EdnsCsUseCustom: new(true), EdnsCsCustomIp: new("8.8.8.8")}
		if dc1.Equals(dc2) {
			t.Error("expected not equal")
		}
	})
	t.Run("should be equal when EdnsCsUseCustom is true and EdnsCsCustomIp is the same", func(t *testing.T) {
		dc1 := &model.DNSConfig{EdnsCsUseCustom: new(true), EdnsCsCustomIp: new("1.1.1.1")}
		dc2 := &model.DNSConfig{EdnsCsUseCustom: new(true), EdnsCsCustomIp: new("1.1.1.1")}
		if !dc1.Equals(dc2) {
			t.Error("expected equal")
		}
	})
}

func TestDHCPServerConfig(t *testing.T) {
	t.Run("Equals", func(t *testing.T) {
		dc1 := &model.DhcpStatus{
			V4: model.DhcpConfigV4{
				GatewayIp:     "1.2.3.4",
				LeaseDuration: 123,
				RangeStart:    "1.2.3.5",
				RangeEnd:      "1.2.3.6",
				SubnetMask:    "255.255.255.0",
			},
		}
		dc2 := &model.DhcpStatus{
			V4: model.DhcpConfigV4{
				GatewayIp:     "1.2.3.4",
				LeaseDuration: 123,
				RangeStart:    "1.2.3.5",
				RangeEnd:      "1.2.3.6",
				SubnetMask:    "255.255.255.0",
			},
		}
		if !dc1.Equals(dc2) {
			t.Error("expected equal")
		}

		dc1.V4.GatewayIp = "1.2.3.3"
		if dc1.Equals(dc2) {
			t.Error("expected not equal")
		}
	})

	t.Run("Clone should be equal", func(t *testing.T) {
		dc1 := &model.DhcpStatus{
			V4: model.DhcpConfigV4{
				GatewayIp:     "1.2.3.4",
				LeaseDuration: 123,
				RangeStart:    "1.2.3.5",
				RangeEnd:      "1.2.3.6",
				SubnetMask:    "255.255.255.0",
			},
		}
		if !dc1.Clone().Equals(dc1) {
			t.Error("cloned config should be equal")
		}
	})

	t.Run("HasConfig", func(t *testing.T) {
		dc1 := &model.DhcpStatus{
			V4: model.DhcpConfigV4{},
			V6: model.DhcpConfigV6{},
		}
		if dc1.HasConfig() {
			t.Error("expected no config")
		}

		dc1.V6.RangeStart = new("1.2.3.5")
		if !dc1.HasConfig() {
			t.Error("expected config")
		}

		dc1.V4.GatewayIp = ""
		if !dc1.HasConfig() {
			t.Error("expected config")
		}

		dc1 = &model.DhcpStatus{
			V4: model.DhcpConfigV4{
				GatewayIp:     "1.2.3.4",
				LeaseDuration: 123,
				RangeStart:    "1.2.3.5",
				RangeEnd:      "1.2.3.6",
				SubnetMask:    "255.255.255.0",
			},
			V6: model.DhcpConfigV6{},
		}
		if !dc1.HasConfig() {
			t.Error("expected config")
		}
	})

	t.Run("CleanAndEquals", func(t *testing.T) {
		ds1 := &model.DhcpStatus{
			V4: model.DhcpConfigV4{},
		}
		ds2 := &model.DhcpStatus{
			V6: model.DhcpConfigV6{},
		}
		// both should be cleaned to empty and then be equal
		if !ds1.CleanAndEquals(ds2) {
			t.Error("expected CleanAndEquals to be true")
		}
	})

	t.Run("EqualsStringSlice_Branches", func(t *testing.T) {
		if model.EqualsStringSlice(nil, &[]string{"a"}, true) {
			t.Error("expected false")
		}
		if model.EqualsStringSlice(&[]string{"a"}, nil, true) {
			t.Error("expected false")
		}
	})

	t.Run("Clients_Add", func(t *testing.T) {
		cs := &model.Clients{}
		cs.Add(model.Client{Name: new("c1")})
		if len(*cs.Clients) != 1 {
			t.Errorf("expected 1 client, got %d", len(*cs.Clients))
		}
		cs.Add(model.Client{Name: new("c2")})
		if len(*cs.Clients) != 2 {
			t.Errorf("expected 2 clients, got %d", len(*cs.Clients))
		}
	})

	t.Run("MergeFilters_Branches", func(t *testing.T) {
		changes := model.MergeFilters(nil, nil)
		if changes.Add != nil || changes.Update != nil || changes.Remove != nil {
			t.Error("expected nil results")
		}
	})

	t.Run("ProfileInfo_ShouldSyncFor_Branches", func(t *testing.T) {
		pi := &model.ProfileInfo{Name: "n1", Language: "en"}
		if pi.ShouldSyncFor(&model.ProfileInfo{Name: "n1", Language: "en"}, false) != nil {
			t.Error("expected nil")
		}
		if pi.ShouldSyncFor(&model.ProfileInfo{Name: "", Language: "en"}, false) != nil {
			t.Error("expected nil for empty name")
		}
		if pi.ShouldSyncFor(&model.ProfileInfo{Name: "n1", Language: ""}, false) != nil {
			t.Error("expected nil for empty language")
		}
	})
}
