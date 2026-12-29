package metrics

import (
	"regexp"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/bakito/adguardhome-sync/internal/client/model"
	"github.com/bakito/adguardhome-sync/internal/log"
)

var (
	l = log.GetLogger("metrics")

	// avgProcessingTime - Average processing time for a DNS query.
	avgProcessingTime = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name:      "avg_processing_time",
			Namespace: "adguard",
			Help:      "This represent the average processing time for a DNS query in s",
		},
		[]string{"hostname"},
	)

	// dnsQueries - Number of DNS queries.
	dnsQueries = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name:      "num_dns_queries",
			Namespace: "adguard",
			Help:      "Number of DNS queries",
		},
		[]string{"hostname"},
	)

	// blockedFiltering - Number of DNS queries blocked.
	blockedFiltering = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name:      "num_blocked_filtering",
			Namespace: "adguard",
			Help:      "This represent the number of domains blocked",
		},
		[]string{"hostname"},
	)

	// parentalFiltering - Number of DNS queries replaced by parental control.
	parentalFiltering = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name:      "num_replaced_parental",
			Namespace: "adguard",
			Help:      "This represent the number of domains blocked (parental)",
		},
		[]string{"hostname"},
	)

	// safeBrowsingFiltering - Number of DNS queries replaced by safe browsing.
	safeBrowsingFiltering = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name:      "num_replaced_safebrowsing",
			Namespace: "adguard",
			Help:      "This represent the number of domains blocked (safe browsing)",
		},
		[]string{"hostname"},
	)

	// safeSearchFiltering - Number of DNS queries replaced by safe search.
	safeSearchFiltering = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name:      "num_replaced_safesearch",
			Namespace: "adguard",
			Help:      "This represent the number of domains blocked (safe search)",
		},
		[]string{"hostname"},
	)

	// topQueries - The number of top queries.
	topQueries = newSnapshotGauge(
		prometheus.GaugeOpts{
			Name:      "top_queried_domains",
			Namespace: "adguard",
			Help:      "This represent the top queried domains",
		},
		"domain",
	)

	// topBlocked - The number of top domains blocked.
	topBlocked = newSnapshotGauge(
		prometheus.GaugeOpts{
			Name:      "top_blocked_domains",
			Namespace: "adguard",
			Help:      "This represent the top bloacked domains",
		},
		"domain",
	)

	// topClients - The number of top clients.
	topClients = newSnapshotGauge(
		prometheus.GaugeOpts{
			Name:      "top_clients",
			Namespace: "adguard",
			Help:      "This represent the top clients",
		},
		"client",
	)

	// topUpstreams - The number of responses per top upstream.
	topUpstreams = newSnapshotGauge(
		prometheus.GaugeOpts{
			Name:      "top_upstreams",
			Namespace: "adguard",
			Help:      "This represent the top upstreams",
		},
		"upstream",
	)

	// avgUpstreamResponseTime - The average response time per upstream.
	avgUpstreamResponseTime = newSnapshotGauge(
		prometheus.GaugeOpts{
			Name:      "average_upstream_response_time",
			Namespace: "adguard",
			Help:      "This represent the average response time of each upstream in s",
		},
		"upstream",
	)

	// queryTypes counts questions in the sampled query log.
	queryTypes = newSnapshotGauge(
		prometheus.GaugeOpts{
			Name:      "query_types",
			Namespace: "adguard",
			Help:      "Number of DNS queries by question type in the latest query log sample",
		},
		"type",
	)

	// running - If Adguard is running.
	running = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name:      "running",
			Namespace: "adguard",
			Help:      "This represent if Adguard is running",
		},
		[]string{"hostname"},
	)

	// protectionEnabled - If Adguard protection is enabled.
	protectionEnabled = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name:      "protection_enabled",
			Namespace: "adguard",
			Help:      "This represent if Adguard Protection is enabled",
		},
		[]string{"hostname"},
	)
	// aghsSyncDuration - the sync curation in seconds.
	aghsSyncDuration = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name:      "sync_duration_seconds",
			Namespace: "adguard_home_sync",
			Help:      "This represents the duration of the last sync in seconds",
		},
		[]string{"hostname"},
	)
	// aghsSyncSuccessful - the sync result.
	aghsSyncSuccessful = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name:      "sync_successful",
			Namespace: "adguard_home_sync",
			Help:      "This represents the whether the last sync was successful",
		},
		[]string{"hostname"},
	)
	// aghsSyncCount - total number of started sync runs.
	aghsSyncCount = prometheus.NewCounter(
		prometheus.CounterOpts{
			Name:      "sync_count_total",
			Namespace: "adguard_home_sync",
			Help:      "Total number of started sync runs",
		},
	)
)

var allMetrics = []prometheus.Collector{
	avgProcessingTime,
	dnsQueries,
	blockedFiltering,
	parentalFiltering,
	safeBrowsingFiltering,
	safeSearchFiltering,
	topQueries,
	topBlocked,
	topClients,
	topUpstreams,
	avgUpstreamResponseTime,
	queryTypes,
	running,
	protectionEnabled,
	aghsSyncDuration,
	aghsSyncSuccessful,
	aghsSyncCount,
}

// Init initializes all Prometheus metrics made available by AdGuard  exporter.
func Init() {
	initMetric("avg_processing_time", avgProcessingTime)
	initMetric("num_dns_queries", dnsQueries)
	initMetric("num_blocked_filtering", blockedFiltering)
	initMetric("num_replaced_parental", parentalFiltering)
	initMetric("num_replaced_safebrowsing", safeBrowsingFiltering)
	initMetric("num_replaced_safesearch", safeSearchFiltering)
	initMetric("top_queried_domains", topQueries)
	initMetric("top_blocked_domains", topBlocked)
	initMetric("top_clients", topClients)
	initMetric("top_upstreams", topUpstreams)
	initMetric("average_upstream_response_time", avgUpstreamResponseTime)
	initMetric("query_types", queryTypes)
	initMetric("running", running)
	initMetric("protection_enabled", protectionEnabled)
	initMetric("sync_duration_seconds", aghsSyncDuration)
	initMetric("sync_successful", aghsSyncSuccessful)
	initMetric("sync_count_total", aghsSyncCount)
}

func initMetric(name string, metric prometheus.Collector) {
	prometheus.MustRegister(metric)
	l.With("name", name).Info("New Prometheus metric registered")
}

func UpdateInstances(iml InstanceMetricsList) {
	for _, im := range iml.Metrics {
		updateMetrics(im)
	}

	l.Debug("updated")
}

func UpdateResult(host string, ok bool, duration float64) {
	if ok {
		aghsSyncSuccessful.WithLabelValues(host).Set(1)
	} else {
		aghsSyncSuccessful.WithLabelValues(host).Set(0)
	}
	aghsSyncDuration.WithLabelValues(host).Set(duration)
}

func IncrementSyncCount() {
	aghsSyncCount.Inc()
}

func updateMetrics(im InstanceMetrics) {
	// Status
	isRunning := 0
	if im.Status.Running {
		isRunning = 1
	}
	running.WithLabelValues(im.HostName).Set(float64(isRunning))

	isProtected := 0
	if im.Status.ProtectionEnabled {
		isProtected = 1
	}
	protectionEnabled.WithLabelValues(im.HostName).Set(float64(isProtected))

	// Stats
	avgProcessingTime.WithLabelValues(im.HostName).Set(safeMetric(im.Stats.AvgProcessingTime))
	dnsQueries.WithLabelValues(im.HostName).Set(safeMetric(im.Stats.NumDnsQueries))
	blockedFiltering.WithLabelValues(im.HostName).Set(safeMetric(im.Stats.NumBlockedFiltering))
	parentalFiltering.WithLabelValues(im.HostName).Set(safeMetric(im.Stats.NumReplacedParental))
	safeBrowsingFiltering.WithLabelValues(im.HostName).Set(safeMetric(im.Stats.NumReplacedSafebrowsing))
	safeSearchFiltering.WithLabelValues(im.HostName).Set(safeMetric(im.Stats.NumReplacedSafesearch))

	topQueries.replaceTop(im.HostName, im.Stats.TopQueriedDomains)
	topBlocked.replaceTop(im.HostName, im.Stats.TopBlockedDomains)
	topClients.replaceTop(im.HostName, im.Stats.TopClients)
	topUpstreams.replaceTop(im.HostName, im.Stats.TopUpstreamsResponses)
	avgUpstreamResponseTime.replaceTop(im.HostName, im.Stats.TopUpstreamsAvgTime)

	// An unavailable log leaves the last successful sample intact.
	if im.QueryLog == nil || im.QueryLog.Data == nil {
		return
	}

	// A question may have zero or many answers, including records of other types.
	counts := make(map[string]int)
	items := *im.QueryLog.Data
	for i := range items {
		q := items[i].Question
		if q != nil && q.Type != nil && *q.Type != "" {
			counts[*q.Type]++
		}
	}
	queryTypes.replace(im.HostName, func() {
		for typ, count := range counts {
			queryTypes.WithLabelValues(im.HostName, typ).Set(float64(count))
		}
	})
}

type InstanceMetricsList struct {
	Metrics []InstanceMetrics `faker:"slice_len=5"`
}

type InstanceMetrics struct {
	HostName string
	Status   *model.ServerStatus
	Stats    *model.Stats
	QueryLog *model.QueryLog
}

func safeMetric[T int | float64 | float32](v *T) float64 {
	if v == nil {
		return 0
	}
	return float64(*v)
}

var descRe = regexp.MustCompile(`Desc\{fqName: "([^"]+)", help: "([^"]*)"`)

// MetricsDoc returns a map of every emitted OTLP metric key to its
// description. This can be used to generate documentation automatically.
func MetricsDoc() map[string]string {
	docs := make(map[string]string, len(allMetrics))
	for _, m := range allMetrics {
		ch := make(chan *prometheus.Desc, 10)
		m.Describe(ch)
		close(ch)
		for desc := range ch {
			matches := descRe.FindStringSubmatch(desc.String())
			if len(matches) == 3 {
				docs[matches[1]] = matches[2]
			}
		}
	}
	return docs
}
