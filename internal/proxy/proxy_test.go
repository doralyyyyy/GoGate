package proxy

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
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
	req.RemoteAddr = "127.0.0.1:12345"
	rec := httptest.NewRecorder()

	proxy.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	body, _ := io.ReadAll(rec.Body)
	if !strings.Contains(string(body), "\"path\":\"/api/users\"") {
		t.Fatalf("expected upstream path, got %s", body)
	}
	if !strings.Contains(string(body), "\"x-gw\":\"go-api-gateway\"") {
		t.Fatalf("expected gateway header, got %s", body)
	}
}
