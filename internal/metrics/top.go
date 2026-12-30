package metrics

import (
	"sync"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/bakito/adguardhome-sync/internal/client/model"
)

const maxTopLabels = 100

// Each scrape sees a complete snapshot while a host's series are replaced.
type snapshotGauge struct {
	*prometheus.GaugeVec

	mu sync.RWMutex
}

func newSnapshotGauge(opts prometheus.GaugeOpts, label string) *snapshotGauge {
	return &snapshotGauge{GaugeVec: prometheus.NewGaugeVec(opts, []string{"hostname", label})}
}

func (g *snapshotGauge) Collect(ch chan<- prometheus.Metric) {
	g.mu.RLock()
	defer g.mu.RUnlock()
	g.GaugeVec.Collect(ch)
}

func (g *snapshotGauge) replace(host string, populate func()) {
	g.mu.Lock()
	defer g.mu.Unlock()

	g.DeletePartialMatch(prometheus.Labels{"hostname": host})
	populate()
}

func (g *snapshotGauge) replaceTop(host string, entries *[]model.TopArrayEntry) {
	g.replace(host, func() {
		if entries == nil {
			return
		}

		// A single entry can contain multiple labels.
		n := 0
		for _, entry := range *entries {
			for label, value := range entry.AdditionalProperties {
				g.WithLabelValues(host, label).Set(float64(value))
				n++
				if n == maxTopLabels {
					return
				}
			}
		}
	})
}
