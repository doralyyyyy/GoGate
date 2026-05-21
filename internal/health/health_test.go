package health

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"gogate/internal/config"
	"log/slog"
)

func TestMonitorMarksUnhealthyAfterFailures(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	monitor := NewMonitor([]config.RouteConfig{{
		Name:   "svc",
		Target: server.URL,
	}}, config.HealthConfig{
		FailureThreshold: 2,
		TimeoutMs:        100,
		IntervalSeconds:  10,
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))

	ctx := context.Background()
	monitor.CheckOnce(ctx)
	if monitor.IsHealthy("svc") == false {
		t.Fatal("should not be unhealthy after one failure")
	}
	monitor.CheckOnce(ctx)
	if monitor.IsHealthy("svc") {
		t.Fatal("expected unhealthy after repeated failures")
	}
}
