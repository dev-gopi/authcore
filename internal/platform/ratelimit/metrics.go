package ratelimit

import (
	"context"
	"sync"
)

type Observation struct {
	Policy   string
	Decision string
}

type Observer interface {
	ObserveRateLimit(context.Context, Observation)
}

type Metrics struct {
	mu       sync.RWMutex
	counters map[string]uint64
}

func NewMetrics() *Metrics {
	return &Metrics{counters: make(map[string]uint64)}
}

func (m *Metrics) ObserveRateLimit(_ context.Context, observation Observation) {
	if m == nil || observation.Policy == "" || observation.Decision == "" {
		return
	}
	key := observation.Policy + ":" + observation.Decision
	m.mu.Lock()
	m.counters[key]++
	m.mu.Unlock()
}

// Snapshot returns a copy so monitoring endpoints cannot mutate counters.
func (m *Metrics) Snapshot() map[string]uint64 {
	if m == nil {
		return map[string]uint64{}
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	copyOf := make(map[string]uint64, len(m.counters))
	for key, value := range m.counters {
		copyOf[key] = value
	}
	return copyOf
}
