package app

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gogate/internal/config"
	"gogate/internal/health"
)

func TestGatewayRoutesAuthAdminAndUnhealthy(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			w.WriteHeader(http.StatusOK)
			return
		}
		_, _ = w.Write([]byte("proxied:" + r.URL.Path))
	}))
	defer upstream.Close()

	cfg := &config.Config{
		Server: config.ServerConfig{Port: 8080},
		Auth:   config.AuthConfig{Enabled: true, JWTSecret: "secret"},
		RateLimit: config.RateLimitConfig{
			Enabled:           false,
			RequestsPerMinute: 60,
		},
		Health: config.HealthConfig{IntervalSeconds: 10, FailureThreshold: 2, TimeoutMs: 100},
		Routes: []config.RouteConfig{
			{Name: "public", PathPrefix: "/public", Target: upstream.URL, TimeoutMs: 1000, AuthRequired: false},
			{Name: "users", PathPrefix: "/api/users", Target: upstream.URL, TimeoutMs: 1000, AuthRequired: true},
		},
	}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}

	gateway := New(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	server := httptest.NewServer(gateway.Handler())
	defer server.Close()

	resp, err := http.Get(server.URL + "/public/ping")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "proxied:/public/ping") {
		t.Fatalf("expected proxied public response, status=%d body=%s", resp.StatusCode, body)
	}

	resp, err = http.Get(server.URL + "/api/users/me")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", resp.StatusCode)
	}

	req, _ := http.NewRequest(http.MethodGet, server.URL+"/api/users/me", nil)
	req.Header.Set("Authorization", "Bearer "+testToken("secret"))
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected authenticated request to pass, got %d", resp.StatusCode)
	}

	resp, err = http.Get(server.URL + "/admin/routes")
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"name":"users"`) {
		t.Fatalf("expected admin routes, status=%d body=%s", resp.StatusCode, body)
	}

	resp, err = http.Get(server.URL + "/missing")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for missing route, got %d", resp.StatusCode)
	}

	gateway.Monitor().SetStatus("public", health.StatusUnhealthy)
	resp, err = http.Get(server.URL + "/public/ping")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 for unhealthy route, got %d", resp.StatusCode)
	}
}

func testToken(secret string) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	payload := base64.RawURLEncoding.EncodeToString([]byte(`{"sub":"test"}`))
	unsigned := header + "." + payload
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(unsigned))
	return unsigned + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
