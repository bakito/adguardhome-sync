package metrics

import (
	"sync"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/bakito/adguardhome-sync/internal/client/model"
)

const maxTopLabels = 100

// Each top list describes one snapshot. A scrape must see the previous
// or the new list, never the gap between deleting and repopulating it.
type topGauge struct {
	*prometheus.GaugeVec

	mu sync.RWMutex
}

func newTopGauge(opts prometheus.GaugeOpts, label string) *topGauge {
	return &topGauge{GaugeVec: prometheus.NewGaugeVec(opts, []string{"hostname", label})}
}

func (g *topGauge) Collect(ch chan<- prometheus.Metric) {
	g.mu.RLock()
	defer g.mu.RUnlock()
	g.GaugeVec.Collect(ch)
}

func (g *topGauge) replace(host string, entries *[]model.TopArrayEntry) {
	g.mu.Lock()
	defer g.mu.Unlock()

	g.DeletePartialMatch(prometheus.Labels{"hostname": host})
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
}
