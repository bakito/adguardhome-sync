package sync

import (
	"context"
	"sync"
	"time"

	"github.com/bakito/adguardhome-sync/internal/types"
)

const (
	readinessTTL     = time.Second
	readinessTimeout = 4 * time.Second
)

type readinessCache struct {
	mu      sync.Mutex
	current *readinessCheck
}

type readinessCheck struct {
	done       chan struct{}
	expires    time.Time
	originOK   bool
	replicasOK bool
}

func (w *worker) ready(ctx context.Context) bool {
	if ctx.Err() != nil {
		return false
	}

	cache := &w.readiness
	cache.mu.Lock()
	check := cache.current
	if check == nil || (!check.expires.IsZero() && !time.Now().Before(check.expires)) {
		check = &readinessCheck{done: make(chan struct{})}
		cache.current = check
		go w.checkReadiness(check)
	}
	cache.mu.Unlock()

	select {
	case <-ctx.Done():
		return false
	case <-check.done:
		// The sync may have started or finished since the last probe.
		return check.originOK && (w.running.Load() || check.replicasOK)
	}
}

func (w *worker) checkReadiness(check *readinessCheck) {
	// One caller disconnecting must not cancel the shared check for other callers.
	ctx, cancel := context.WithTimeout(context.Background(), readinessTimeout)
	defer cancel()

	check.originOK = w.reachable(ctx, *w.cfg.Origin)
	if check.originOK {
		check.replicasOK = true
		for _, replica := range w.cfg.Replicas {
			if !w.reachable(ctx, replica.Instance()) {
				check.replicasOK = false
				break
			}
		}
	}

	w.readiness.mu.Lock()
	check.expires = time.Now().Add(readinessTTL)
	close(check.done)
	w.readiness.mu.Unlock()
}

func (w *worker) reachable(ctx context.Context, instance types.AdGuardInstance) bool {
	if ctx.Err() != nil {
		return false
	}
	cl, err := w.createClient(instance, w.cfg.ClientTimeout)
	if err != nil {
		return false
	}
	_, err = cl.StatusContext(ctx)
	return err == nil
}
