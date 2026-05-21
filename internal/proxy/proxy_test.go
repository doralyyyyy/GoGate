package proxy

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"gogate/internal/config"
	"log/slog"
)

func TestProxyForwardsHeadersAndPath(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{
			"path":   r.URL.Path,
			"x-gw":   r.Header.Get("X-Gateway"),
			"x-host": r.Header.Get("X-Forwarded-Host"),
			"x-for":  r.Header.Get("X-Forwarded-For"),
		})
	}))
	defer upstream.Close()

	factory := NewFactory(slog.New(slog.NewTextHandler(io.Discard, nil)))
	proxy, err := factory.ProxyFor(config.RouteConfig{Name: "svc", Target: upstream.URL})
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "http://gateway/api/users", nil)
	req.Host = "gateway.example:8080"
	req.Header.Set("X-Forwarded-For", "10.0.0.1")
	req.RemoteAddr = "127.0.0.1:12345"
	rec := httptest.NewRecorder()

	proxy.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var body map[string]string
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if got := body["path"]; got != "/api/users" {
		t.Fatalf("expected upstream path /api/users, got %q", got)
	}
	if got := body["x-gw"]; got != "go-api-gateway" {
		t.Fatalf("expected gateway header, got %q", got)
	}
	if got := body["x-host"]; got != "gateway.example:8080" {
		t.Fatalf("expected forwarded host gateway.example:8080, got %q", got)
	}
	if got := body["x-for"]; got != "10.0.0.1, 127.0.0.1" {
		t.Fatalf("expected forwarded for chain %q, got %q", "10.0.0.1, 127.0.0.1", got)
	}
}
