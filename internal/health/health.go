package health

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"gogate/internal/config"
)

type Status string

const (
	StatusHealthy   Status = "healthy"
	StatusUnhealthy Status = "unhealthy"
)

type Snapshot struct {
	Name   string `json:"name"`
	Target string `json:"target"`
	Status Status `json:"status"`
}

type Monitor struct {
	routes           []config.RouteConfig
	client           *http.Client
	logger           *slog.Logger
	interval         time.Duration
	failureThreshold int

	mu       sync.RWMutex
	statuses map[string]Status
	failures map[string]int
	stop     chan struct{}
}

func NewMonitor(routes []config.RouteConfig, cfg config.HealthConfig, logger *slog.Logger) *Monitor {
	copied := make([]config.RouteConfig, len(routes))
	copy(copied, routes)
	timeout := time.Duration(cfg.TimeoutMs) * time.Millisecond
	if timeout <= 0 {
		timeout = time.Second
	}
	threshold := cfg.FailureThreshold
	if threshold <= 0 {
		threshold = 2
	}

	monitor := &Monitor{
		routes:           copied,
		client:           &http.Client{Timeout: timeout},
		logger:           logger,
		interval:         time.Duration(cfg.IntervalSeconds) * time.Second,
		failureThreshold: threshold,
		statuses:         make(map[string]Status, len(routes)),
		failures:         make(map[string]int, len(routes)),
		stop:             make(chan struct{}),
	}
	if monitor.interval <= 0 {
		monitor.interval = 10 * time.Second
	}
	for _, route := range copied {
		monitor.statuses[route.Name] = StatusHealthy
	}
	return monitor
}

func (m *Monitor) Start(ctx context.Context) {
	go func() {
		m.CheckOnce(ctx)

		ticker := time.NewTicker(m.interval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				m.CheckOnce(ctx)
			case <-ctx.Done():
				return
			case <-m.stop:
				return
			}
		}
	}()
}

func (m *Monitor) Stop() {
	select {
	case <-m.stop:
	default:
		close(m.stop)
	}
}

func (m *Monitor) CheckOnce(ctx context.Context) {
	for _, route := range m.routes {
		m.check(ctx, route)
	}
}

func (m *Monitor) IsHealthy(routeName string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.statuses[routeName] != StatusUnhealthy
}

func (m *Monitor) Snapshot() []Snapshot {
	m.mu.RLock()
	defer m.mu.RUnlock()

	snapshot := make([]Snapshot, 0, len(m.routes))
	for _, route := range m.routes {
		snapshot = append(snapshot, Snapshot{
			Name:   route.Name,
			Target: route.Target,
			Status: m.statuses[route.Name],
		})
	}
	return snapshot
}

func (m *Monitor) SetStatus(routeName string, status Status) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.statuses[routeName] = status
	if status == StatusHealthy {
		m.failures[routeName] = 0
	}
}

func (m *Monitor) check(ctx context.Context, route config.RouteConfig) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, healthURL(route.Target), nil)
	if err != nil {
		m.recordFailure(route, err)
		return
	}

	resp, err := m.client.Do(req)
	if err != nil {
		m.recordFailure(route, err)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		m.recordFailure(route, nil)
		return
	}

	m.mu.Lock()
	m.failures[route.Name] = 0
	m.statuses[route.Name] = StatusHealthy
	m.mu.Unlock()
}

func (m *Monitor) recordFailure(route config.RouteConfig, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.failures[route.Name]++
	if m.failures[route.Name] >= m.failureThreshold {
		m.statuses[route.Name] = StatusUnhealthy
	}
	if err != nil {
		m.logger.Warn("health check failed", "route", route.Name, "target", route.Target, "error", err)
		return
	}
	m.logger.Warn("health check failed", "route", route.Name, "target", route.Target)
}

func healthURL(target string) string {
	return strings.TrimRight(target, "/") + "/health"
}
