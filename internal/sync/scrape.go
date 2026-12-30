package sync

import (
	"time"

	"github.com/bakito/adguardhome-sync/internal/metrics"
	"github.com/bakito/adguardhome-sync/internal/types"
)

func (w *worker) startScraping() {
	metrics.Init()
	if w.cfg.API.Metrics.ScrapeInterval == 0 {
		w.cfg.API.Metrics.ScrapeInterval = 30 * time.Second
	}
	if w.cfg.API.Metrics.QueryLogLimit == 0 {
		w.cfg.API.Metrics.QueryLogLimit = 10_000
	}
	l.With(
		"scrape-interval", w.cfg.API.Metrics.ScrapeInterval,
		"query-log-limit", w.cfg.API.Metrics.QueryLogLimit,
	).Info("setup metrics")
	w.scrape()
	for range time.Tick(w.cfg.API.Metrics.ScrapeInterval) {
		w.scrape()
	}
}

func (w *worker) scrape() {
	var iml metrics.InstanceMetricsList

	iml.Metrics = append(iml.Metrics, w.getMetrics(*w.cfg.Origin))
	for _, replica := range w.cfg.Replicas {
		iml.Metrics = append(iml.Metrics, w.getMetrics(replica.Instance()))
	}
	metrics.UpdateInstances(iml)
}

func (w *worker) getMetrics(inst types.AdGuardInstance) metrics.InstanceMetrics {
	var im metrics.InstanceMetrics
	client, err := w.createClient(inst, w.cfg.ClientTimeout)
	if err != nil {
		l.With("error", err, "host", inst.Host).Error("Error creating metrics client")
		return im
	}

	im.HostName = inst.Host
	im.Status, _ = client.Status()
	im.Stats, _ = client.Stats()
	if queryLog, err := client.QueryLog(w.cfg.API.Metrics.QueryLogLimit); err == nil {
		im.QueryLog = queryLog
	}
	return im
}
