package metrics

import (
	"strconv"
	"sync"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/bakito/adguardhome-sync/internal/client/model"
)

func TestUpdateInstances_dnsQueries(t *testing.T) {
	dnsQueries.Reset()
	queryTypes.Reset()
	UpdateInstances(InstanceMetricsList{Metrics: []InstanceMetrics{
		{
			HostName: "foo",
			Status:   &model.ServerStatus{Running: true, ProtectionEnabled: true},
			Stats:    &model.Stats{NumDnsQueries: new(100)},
			QueryLog: &model.QueryLog{Data: &[]model.QueryLogItem{
				{Answer: &[]model.DnsAnswer{{Type: new("A")}, {Type: new("A")}}},
			}},
		},
		{HostName: "bar", Status: &model.ServerStatus{}, Stats: &model.Stats{NumDnsQueries: new(200)}},
	}})

	for host, want := range map[string]float64{"foo": 100, "bar": 200} {
		if got := testutil.ToFloat64(dnsQueries.WithLabelValues(host)); got != want {
			t.Errorf("dns_queries for %s = %v, want %v", host, got, want)
		}
	}
	if got := testutil.ToFloat64(queryTypes.WithLabelValues("foo", "A")); got != 2 {
		t.Errorf("A records for foo = %v, want 2", got)
	}
}

func TestUpdateInstances_topUpstreams(t *testing.T) {
	topUpstreams.Reset()
	avgUpstreamResponseTime.Reset()

	UpdateInstances(InstanceMetricsList{Metrics: []InstanceMetrics{
		{HostName: "foo", Status: &model.ServerStatus{}, Stats: &model.Stats{
			TopUpstreamsResponses: &[]model.TopArrayEntry{
				{AdditionalProperties: map[string]float32{"https://dns.example.com/dns-query": 1234}},
				{AdditionalProperties: map[string]float32{"1.1.1.1:53": 56}},
			},
			TopUpstreamsAvgTime: &[]model.TopArrayEntry{
				{AdditionalProperties: map[string]float32{"https://dns.example.com/dns-query": 0.25}},
				{AdditionalProperties: map[string]float32{"1.1.1.1:53": 0.5}},
			},
		}},
		{HostName: "bar", Status: &model.ServerStatus{}, Stats: &model.Stats{}},
	}})

	tests := []struct {
		name     string
		got      float64
		expected float64
	}{
		{
			"top_upstreams doh",
			testutil.ToFloat64(topUpstreams.WithLabelValues("foo", "https://dns.example.com/dns-query")),
			1234,
		},
		{"top_upstreams dns", testutil.ToFloat64(topUpstreams.WithLabelValues("foo", "1.1.1.1:53")), 56},
		{
			"average_upstream_response_time doh",
			testutil.ToFloat64(avgUpstreamResponseTime.WithLabelValues("foo", "https://dns.example.com/dns-query")),
			0.25,
		},
		{
			"average_upstream_response_time dns",
			testutil.ToFloat64(avgUpstreamResponseTime.WithLabelValues("foo", "1.1.1.1:53")),
			0.5,
		},
	}
	for _, tt := range tests {
		if tt.got != tt.expected {
			t.Errorf("%s = %v, want %v", tt.name, tt.got, tt.expected)
		}
	}

	if c := testutil.CollectAndCount(topUpstreams); c != 2 {
		t.Errorf("top_upstreams count = %d, want 2", c)
	}
	if c := testutil.CollectAndCount(avgUpstreamResponseTime); c != 2 {
		t.Errorf("average_upstream_response_time count = %d, want 2", c)
	}
}

func TestUpdateInstances_replaceTopLists(t *testing.T) {
	gauges := map[string]*topGauge{
		"queries":       topQueries,
		"blocked":       topBlocked,
		"clients":       topClients,
		"upstreams":     topUpstreams,
		"response time": avgUpstreamResponseTime,
	}
	for _, g := range gauges {
		g.Reset()
	}

	sample := func(host string, entries *[]model.TopArrayEntry) InstanceMetrics {
		return InstanceMetrics{HostName: host, Status: &model.ServerStatus{}, Stats: &model.Stats{
			TopQueriedDomains:     entries,
			TopBlockedDomains:     entries,
			TopClients:            entries,
			TopUpstreamsResponses: entries,
			TopUpstreamsAvgTime:   entries,
		}}
	}
	first := &[]model.TopArrayEntry{{AdditionalProperties: map[string]float32{"old": 1}}}
	second := &[]model.TopArrayEntry{{AdditionalProperties: map[string]float32{"new": 2}}}
	UpdateInstances(InstanceMetricsList{Metrics: []InstanceMetrics{sample("foo", first), sample("bar", first)}})
	UpdateInstances(InstanceMetricsList{Metrics: []InstanceMetrics{sample("foo", second)}})

	for name, g := range gauges {
		if got := testutil.CollectAndCount(g); got != 2 {
			t.Errorf("%s count after replacement = %d, want 2", name, got)
		}
		if got := testutil.ToFloat64(g.WithLabelValues("foo", "new")); got != 2 {
			t.Errorf("%s for foo = %v, want 2", name, got)
		}
		if got := testutil.ToFloat64(g.WithLabelValues("bar", "old")); got != 1 {
			t.Errorf("%s for bar = %v, want 1", name, got)
		}
	}

	UpdateInstances(InstanceMetricsList{Metrics: []InstanceMetrics{
		sample("foo", nil),
		sample("bar", &[]model.TopArrayEntry{}),
	}})
	for name, g := range gauges {
		if got := testutil.CollectAndCount(g); got != 0 {
			t.Errorf("%s count after clearing both hosts = %d, want 0", name, got)
		}
	}
}

func TestTopGaugeLimit(t *testing.T) {
	g := newTopGauge(prometheus.GaugeOpts{Name: "top_test", Help: "Test metric"}, "domain")
	values := make(map[string]float32)
	for i := range maxTopLabels + 1 {
		values[strconv.Itoa(i)] = float32(i)
	}
	g.replace("foo", &[]model.TopArrayEntry{{AdditionalProperties: values}})
	if got := testutil.CollectAndCount(g); got != maxTopLabels {
		t.Errorf("top labels = %d, want %d", got, maxTopLabels)
	}
}

func TestTopGaugeConcurrentCollection(t *testing.T) {
	g := newTopGauge(prometheus.GaugeOpts{Name: "top_test", Help: "Test metric"}, "domain")
	entries := &[]model.TopArrayEntry{{AdditionalProperties: map[string]float32{"one": 1, "two": 2}}}
	g.replace("foo", entries)

	var wg sync.WaitGroup
	wg.Go(func() {
		for range 100 {
			g.replace("foo", entries)
		}
	})
	for range 100 {
		if got := testutil.CollectAndCount(g); got != 2 {
			t.Errorf("collected %d series during replacement, want 2", got)
		}
	}
	wg.Wait()
}
