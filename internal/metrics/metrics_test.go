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
	UpdateInstances(InstanceMetricsList{Metrics: []InstanceMetrics{
		{
			HostName: "foo",
			Status:   &model.ServerStatus{Running: true, ProtectionEnabled: true},
			Stats:    &model.Stats{NumDnsQueries: new(100)},
		},
		{HostName: "bar", Status: &model.ServerStatus{}, Stats: &model.Stats{NumDnsQueries: new(200)}},
	}})

	for host, want := range map[string]float64{"foo": 100, "bar": 200} {
		if got := testutil.ToFloat64(dnsQueries.WithLabelValues(host)); got != want {
			t.Errorf("dns_queries for %s = %v, want %v", host, got, want)
		}
	}
}

func TestUpdateInstances_queryTypes(t *testing.T) {
	queryTypes.Reset()
	t.Cleanup(queryTypes.Reset)

	sample := func(host string, items ...model.QueryLogItem) InstanceMetrics {
		return InstanceMetrics{
			HostName: host, Status: &model.ServerStatus{}, Stats: &model.Stats{},
			QueryLog: &model.QueryLog{Data: &items},
		}
	}
	check := func(want map[[2]string]float64) {
		t.Helper()
		if got := testutil.CollectAndCount(queryTypes); got != len(want) {
			t.Errorf("got %d query type series, want %d", got, len(want))
		}
		for labels, count := range want {
			if got := testutil.ToFloat64(queryTypes.WithLabelValues(labels[0], labels[1])); got != count {
				t.Errorf("query types %v = %v, want %v", labels, got, count)
			}
		}
	}

	a := model.QueryLogItem{
		Question: &model.DnsQuestion{Type: new("A")},
		Answer:   &[]model.DnsAnswer{{Type: new("CNAME")}, {Type: new("A")}, {Type: new("A")}},
	}
	aaaa := model.QueryLogItem{Question: &model.DnsQuestion{Type: new("AAAA")}}
	UpdateInstances(InstanceMetricsList{Metrics: []InstanceMetrics{
		sample("foo", model.QueryLogItem{}, a, aaaa, aaaa),
		sample("bar", a),
	}})
	check(map[[2]string]float64{{"foo", "A"}: 1, {"foo", "AAAA"}: 2, {"bar", "A"}: 1})

	// A smaller sample replaces just that host's previous counts.
	UpdateInstances(InstanceMetricsList{Metrics: []InstanceMetrics{sample("foo", aaaa)}})
	check(map[[2]string]float64{{"foo", "AAAA"}: 1, {"bar", "A"}: 1})

	// An unavailable sample preserves the last counts. A successful empty one clears them.
	missing := sample("bar")
	missing.QueryLog = nil
	UpdateInstances(InstanceMetricsList{Metrics: []InstanceMetrics{sample("foo"), missing}})
	check(map[[2]string]float64{{"bar", "A"}: 1})
	missing.QueryLog = &model.QueryLog{}
	UpdateInstances(InstanceMetricsList{Metrics: []InstanceMetrics{missing}})
	check(map[[2]string]float64{{"bar", "A"}: 1})

	UpdateInstances(InstanceMetricsList{Metrics: []InstanceMetrics{sample("bar",
		model.QueryLogItem{Answer: &[]model.DnsAnswer{{Type: new("A")}}},
		model.QueryLogItem{Question: &model.DnsQuestion{}},
		model.QueryLogItem{Question: &model.DnsQuestion{Type: new("")}},
	)}})
	check(nil)
}

func TestUpdateInstances_queryTypesNotLimitedByTopLists(t *testing.T) {
	queryTypes.Reset()
	t.Cleanup(queryTypes.Reset)

	items := make([]model.QueryLogItem, maxTopLabels+1)
	for i := range items {
		items[i].Question = &model.DnsQuestion{Type: new("TYPE" + strconv.Itoa(65280+i))}
	}
	UpdateInstances(InstanceMetricsList{Metrics: []InstanceMetrics{{
		HostName: "foo", Status: &model.ServerStatus{}, Stats: &model.Stats{},
		QueryLog: &model.QueryLog{Data: &items},
	}}})
	if got := testutil.CollectAndCount(queryTypes); got != len(items) {
		t.Errorf("query types = %d, want %d", got, len(items))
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
	gauges := map[string]*snapshotGauge{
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
	g := newSnapshotGauge(prometheus.GaugeOpts{Name: "top_test", Help: "Test metric"}, "domain")
	values := make(map[string]float32)
	for i := range maxTopLabels + 1 {
		values[strconv.Itoa(i)] = float32(i)
	}
	g.replaceTop("foo", &[]model.TopArrayEntry{{AdditionalProperties: values}})
	if got := testutil.CollectAndCount(g); got != maxTopLabels {
		t.Errorf("top labels = %d, want %d", got, maxTopLabels)
	}
}

func TestTopGaugeConcurrentCollection(t *testing.T) {
	g := newSnapshotGauge(prometheus.GaugeOpts{Name: "top_test", Help: "Test metric"}, "domain")
	entries := &[]model.TopArrayEntry{{AdditionalProperties: map[string]float32{"one": 1, "two": 2}}}
	g.replaceTop("foo", entries)

	var wg sync.WaitGroup
	wg.Go(func() {
		for range 100 {
			g.replaceTop("foo", entries)
		}
	})
	for range 100 {
		if got := testutil.CollectAndCount(g); got != 2 {
			t.Errorf("collected %d series during replacement, want 2", got)
		}
	}
	wg.Wait()
}
