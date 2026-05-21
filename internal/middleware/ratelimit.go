package middleware

import (
	"net"
	"net/http"
	"sync"
	"time"
)

type RateLimiter struct {
	enabled bool
	limit   int
	window  time.Duration
	now     func() time.Time

	mu       sync.Mutex
	counters map[string]counter
	stop     chan struct{}
}

type counter struct {
	count      int
	windowEnds time.Time
}

func NewRateLimiter(enabled bool, requestsPerMinute int) *RateLimiter {
	if requestsPerMinute <= 0 {
		requestsPerMinute = 60
	}
	return &RateLimiter{
		enabled:  enabled,
		limit:    requestsPerMinute,
		window:   time.Minute,
		now:      time.Now,
		counters: make(map[string]counter),
		stop:     make(chan struct{}),
	}
}

func (r *RateLimiter) Middleware() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if !r.enabled {
				next.ServeHTTP(w, req)
				return
			}

			if !r.Allow(clientIPForLimit(req)) {
				writeJSONError(w, http.StatusTooManyRequests, "rate limit exceeded")
				return
			}
			next.ServeHTTP(w, req)
		})
	}
}

func (r *RateLimiter) Allow(ip string) bool {
	now := r.now()

	r.mu.Lock()
	defer r.mu.Unlock()

	item := r.counters[ip]
	if item.windowEnds.IsZero() || !now.Before(item.windowEnds) {
		item = counter{windowEnds: now.Add(r.window)}
	}
	item.count++
	r.counters[ip] = item
	return item.count <= r.limit
}

func (r *RateLimiter) StartCleanup(interval time.Duration) {
	if interval <= 0 {
		interval = time.Minute
	}
	ticker := time.NewTicker(interval)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				r.cleanup()
			case <-r.stop:
				return
			}
		}
	}()
}

func (r *RateLimiter) Stop() {
	select {
	case <-r.stop:
	default:
		close(r.stop)
	}
}

func (r *RateLimiter) cleanup() {
	now := r.now()
	r.mu.Lock()
	defer r.mu.Unlock()
	for ip, item := range r.counters {
		if now.After(item.windowEnds) {
			delete(r.counters, ip)
		}
	}
}

func clientIPForLimit(req *http.Request) string {
	host, _, err := net.SplitHostPort(req.RemoteAddr)
	if err != nil {
		return req.RemoteAddr
	}
	return host
}
