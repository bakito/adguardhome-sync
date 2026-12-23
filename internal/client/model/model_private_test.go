package model

import (
	"reflect"
	"testing"

	"github.com/bakito/adguardhome-sync/internal/log"
)

func TestDhcpConfigV4_isValid(t *testing.T) {
	tests := []struct {
		name string
		v4   DhcpConfigV4
		want bool
	}{
		{
			name: "When GatewayIp is \"\"",
			v4: DhcpConfigV4{
				GatewayIp:  "",
				SubnetMask: "2.2.2.2",
				RangeStart: "3.3.3.3",
				RangeEnd:   "4.4.4.4",
			},
			want: false,
		},
		{
			name: "When SubnetMask is \"\"",
			v4: DhcpConfigV4{
				GatewayIp:  "1.1.1.1",
				SubnetMask: "",
				RangeStart: "3.3.3.3",
				RangeEnd:   "4.4.4.4",
			},
			want: false,
		},
		{
			name: "When RangeStart is \"\"",
			v4: DhcpConfigV4{
				GatewayIp:  "1.1.1.1",
				SubnetMask: "2.2.2.2",
				RangeStart: "",
				RangeEnd:   "4.4.4.4",
			},
			want: false,
		},
		{
			name: "When RangeEnd is \"\"",
			v4: DhcpConfigV4{
				GatewayIp:  "1.1.1.1",
				SubnetMask: "2.2.2.2",
				RangeStart: "3.3.3.3",
				RangeEnd:   "",
			},
			want: false,
		},
		{
			name: "When all fields are valid",
			v4: DhcpConfigV4{
				GatewayIp:  "1.1.1.1",
				SubnetMask: "2.2.2.2",
				RangeStart: "3.3.3.3",
				RangeEnd:   "4.4.4.4",
			},
			want: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.v4.isValid(); got != tt.want {
				t.Errorf("isValid() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestDhcpConfigV6_isValid(t *testing.T) {
	tests := []struct {
		name string
		v6   DhcpConfigV6
		want bool
	}{
		{
			name: "When RangeStart is nil",
			v6:   DhcpConfigV6{RangeStart: nil},
			want: false,
		},
		{
			name: "When RangeStart is \"\"",
			v6:   DhcpConfigV6{RangeStart: new("")},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.v6.isValid(); got != tt.want {
				t.Errorf("isValid() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestDNSConfig_Sanitize(t *testing.T) {
	l := log.GetLogger("test")

	t.Run("should disable UsePrivatePtrResolvers if resolvers is nil", func(t *testing.T) {
		cfg := &DNSConfig{
			UsePrivatePtrResolvers: new(true),
			LocalPtrUpstreams:      nil,
		}
		cfg.Sanitize(l)
		if cfg.UsePrivatePtrResolvers == nil || *cfg.UsePrivatePtrResolvers {
			t.Errorf("expected UsePrivatePtrResolvers to be false, got %v", cfg.UsePrivatePtrResolvers)
		}
	})

	t.Run("should disable UsePrivatePtrResolvers if resolvers is empty", func(t *testing.T) {
		cfg := &DNSConfig{
			UsePrivatePtrResolvers: new(true),
			LocalPtrUpstreams:      new([]string{}),
		}
		cfg.Sanitize(l)
		if cfg.UsePrivatePtrResolvers == nil || *cfg.UsePrivatePtrResolvers {
			t.Errorf("expected UsePrivatePtrResolvers to be false, got %v", cfg.UsePrivatePtrResolvers)
		}
	})

	t.Run("should clear EdnsCsCustomIp if EdnsCsUseCustom is false", func(t *testing.T) {
		cfg := &DNSConfig{
			EdnsCsUseCustom: new(false),
			EdnsCsCustomIp:  new("1.1.1.1"),
		}
		cfg.Sanitize(l)
		if cfg.EdnsCsCustomIp != nil {
			t.Errorf("expected EdnsCsCustomIp to be nil, got %v", *cfg.EdnsCsCustomIp)
		}
	})

	t.Run("should clear EdnsCsCustomIp if EdnsCsUseCustom is nil", func(t *testing.T) {
		cfg := &DNSConfig{
			EdnsCsCustomIp: new("1.1.1.1"),
		}
		cfg.Sanitize(l)
		if cfg.EdnsCsCustomIp != nil {
			t.Errorf("expected EdnsCsCustomIp to be nil, got %v", *cfg.EdnsCsCustomIp)
		}
	})

	t.Run("should keep EdnsCsCustomIp if EdnsCsUseCustom is true", func(t *testing.T) {
		cfg := &DNSConfig{
			EdnsCsUseCustom: new(true),
			EdnsCsCustomIp:  new("1.1.1.1"),
		}
		cfg.Sanitize(l)
		if cfg.EdnsCsCustomIp == nil || *cfg.EdnsCsCustomIp != "1.1.1.1" {
			t.Errorf("expected EdnsCsCustomIp to be 1.1.1.1, got %v", cfg.EdnsCsCustomIp)
		}
	})

	t.Run("should normalize an empty upstream mode to load_balance", func(t *testing.T) {
		cfg := &DNSConfig{UpstreamMode: new(DNSConfigUpstreamMode(""))}
		cfg.Sanitize(l)
		if cfg.UpstreamMode == nil || *cfg.UpstreamMode != DNSConfigUpstreamModeLoadBalance {
			t.Errorf("expected UpstreamMode to be load_balance, got %v", cfg.UpstreamMode)
		}
	})

	t.Run("should keep an explicit upstream mode", func(t *testing.T) {
		cfg := &DNSConfig{UpstreamMode: new(DNSConfigUpstreamModeParallel)}
		cfg.Sanitize(l)
		if cfg.UpstreamMode == nil || *cfg.UpstreamMode != DNSConfigUpstreamModeParallel {
			t.Errorf("expected UpstreamMode to be parallel, got %v", cfg.UpstreamMode)
		}
	})

	t.Run("should treat an empty upstream mode as load_balance in Equals", func(t *testing.T) {
		a := &DNSConfig{UpstreamMode: new(DNSConfigUpstreamMode(""))}
		b := &DNSConfig{UpstreamMode: new(DNSConfigUpstreamModeLoadBalance)}
		if !a.Equals(b) || !b.Equals(a) {
			t.Error("expected configs to be equal")
		}
		if *a.UpstreamMode != "" {
			t.Error("expected Equals not to modify the receiver")
		}
	})

	t.Run("should keep an unset upstream mode", func(t *testing.T) {
		cfg := &DNSConfig{}
		cfg.Sanitize(l)
		if cfg.UpstreamMode != nil {
			t.Errorf("expected UpstreamMode to stay nil, got %v", *cfg.UpstreamMode)
		}
	})
}

func TestDhcpStatus_cleanV4V6(t *testing.T) {
	tests := []struct {
		name    string
		ds      *DhcpStatus
		checkV4 bool
		checkV6 bool
	}{
		{
			name: "should set V4 and V6 to empty if they are invalid",
			ds: &DhcpStatus{
				V4: DhcpConfigV4{},
				V6: DhcpConfigV6{},
			},
			checkV4: false,
			checkV6: false,
		},
		{
			name: "should keep V4 and V6 if they are valid",
			ds: &DhcpStatus{
				V4: DhcpConfigV4{
					GatewayIp:  "1.1.1.1",
					SubnetMask: "255.255.255.0",
					RangeStart: "1.1.1.2",
					RangeEnd:   "1.1.1.10",
				},
				V6: DhcpConfigV6{
					RangeStart: new("2001:db8::1"),
				},
			},
			checkV4: true,
			checkV6: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.ds.cleanV4V6()
			if tt.ds.V4.isValid() != tt.checkV4 {
				t.Errorf("V4 valid check failed, got %v, want %v", tt.ds.V4.isValid(), tt.checkV4)
			}
			if tt.ds.V6.isValid() != tt.checkV6 {
				t.Errorf("V6 valid check failed, got %v, want %v", tt.ds.V6.isValid(), tt.checkV6)
			}
		})
	}
}

func TestStats_sumUp(t *testing.T) {
	tests := []struct {
		name string
		s1   *[]int
		s2   *[]int
		want *[]int
	}{
		{
			name: "should sum up slices",
			s1:   new([]int{1, 2, 3}),
			s2:   new([]int{4, 5, 6}),
			want: new([]int{5, 7, 9}),
		},
		{
			name: "should handle different lengths",
			s1:   new([]int{1, 2}),
			s2:   new([]int{4, 5, 6}),
			want: new([]int{5, 7}),
		},
		{
			name: "should keep target values if other is shorter",
			s1:   new([]int{1, 2, 3}),
			s2:   new([]int{4}),
			want: new([]int{5, 2, 3}),
		},
		{
			name: "should return target values if other is empty",
			s1:   new([]int{1, 2}),
			s2:   new([]int{}),
			want: new([]int{1, 2}),
		},
		{
			name: "should return target if other is nil",
			s1:   new([]int{1, 2}),
			s2:   nil,
			want: new([]int{1, 2}),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := sumUp(tt.s1, tt.s2)
			if !reflect.DeepEqual(res, tt.want) {
				t.Errorf("sumUp() = %v, want %v", res, tt.want)
			}
		})
	}
}

func TestStats_addInt(t *testing.T) {
	tests := []struct {
		name string
		t    *int
		add  *int
		want *int
	}{
		{
			name: "should add int",
			t:    new(1),
			add:  new(2),
			want: new(3),
		},
		{
			name: "should return t if add is nil",
			t:    new(1),
			add:  nil,
			want: new(1),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := addInt(tt.t, tt.add)
			if !reflect.DeepEqual(res, tt.want) {
				t.Errorf("addInt() = %v, want %v", res, tt.want)
			}
		})
	}
}

func TestPtrEquals(t *testing.T) {
	tests := []struct {
		name string
		a    *int
		b    *int
		want bool
	}{
		{
			name: "both nil",
			a:    nil,
			b:    nil,
			want: true,
		},
		{
			name: "a nil",
			a:    nil,
			b:    new(1),
			want: false,
		},
		{
			name: "b nil",
			a:    new(1),
			b:    nil,
			want: false,
		},
		{
			name: "equal",
			a:    new(1),
			b:    new(1),
			want: true,
		},
		{
			name: "not equal",
			a:    new(1),
			b:    new(2),
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ptrEquals(tt.a, tt.b); got != tt.want {
				t.Errorf("ptrEquals() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestDNSConfig_Sort_Private(t *testing.T) {
	t.Run("should sort all slices when present", func(t *testing.T) {
		cfg := &DNSConfig{
			UpstreamDns:       new([]string{"b", "a"}),
			BootstrapDns:      new([]string{"d", "c"}),
			LocalPtrUpstreams: new([]string{"f", "e"}),
		}
		cfg.Sort()
		if !reflect.DeepEqual(*cfg.UpstreamDns, []string{"a", "b"}) {
			t.Errorf("UpstreamDns sort failed, got %v", *cfg.UpstreamDns)
		}
		if !reflect.DeepEqual(*cfg.BootstrapDns, []string{"c", "d"}) {
			t.Errorf("BootstrapDns sort failed, got %v", *cfg.BootstrapDns)
		}
		if !reflect.DeepEqual(*cfg.LocalPtrUpstreams, []string{"e", "f"}) {
			t.Errorf("LocalPtrUpstreams sort failed, got %v", *cfg.LocalPtrUpstreams)
		}
	})

	t.Run("should sort BootstrapDns and LocalPtrUpstreams when UpstreamDns is nil", func(t *testing.T) {
		cfg := &DNSConfig{
			UpstreamDns:       nil,
			BootstrapDns:      new([]string{"d", "c"}),
			LocalPtrUpstreams: new([]string{"f", "e"}),
		}
		cfg.Sort()
		if !reflect.DeepEqual(*cfg.BootstrapDns, []string{"c", "d"}) {
			t.Errorf("BootstrapDns sort failed, got %v", *cfg.BootstrapDns)
		}
		if !reflect.DeepEqual(*cfg.LocalPtrUpstreams, []string{"e", "f"}) {
			t.Errorf("LocalPtrUpstreams sort failed, got %v", *cfg.LocalPtrUpstreams)
		}
	})
}

func TestClient_Sort_Private(t *testing.T) {
	cl := &Client{
		Ids:             new([]string{"b", "a"}),
		Tags:            new([]string{"d", "c"}),
		BlockedServices: new([]string{"f", "e"}),
		Upstreams:       new([]string{"h", "g"}),
	}
	cl.Sort()
	if !reflect.DeepEqual(*cl.Ids, []string{"a", "b"}) {
		t.Errorf("Ids sort failed, got %v", *cl.Ids)
	}
	if !reflect.DeepEqual(*cl.Tags, []string{"c", "d"}) {
		t.Errorf("Tags sort failed, got %v", *cl.Tags)
	}
	if !reflect.DeepEqual(*cl.BlockedServices, []string{"e", "f"}) {
		t.Errorf("BlockedServices sort failed, got %v", *cl.BlockedServices)
	}
	if !reflect.DeepEqual(*cl.Upstreams, []string{"g", "h"}) {
		t.Errorf("Upstreams sort failed, got %v", *cl.Upstreams)
	}
}
