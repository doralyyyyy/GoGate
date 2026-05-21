package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadAndValidate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "gateway.yaml")
	if err := os.WriteFile(path, []byte(`
server:
  port: 8081
auth:
  enabled: true
  jwt_secret: secret
rate_limit:
  enabled: true
  requests_per_minute: 5
health:
  interval_seconds: 10
  failure_threshold: 2
  timeout_ms: 500
routes:
  - name: a
    path_prefix: /api/a
    target: http://example.com
    timeout_ms: 1000
    auth_required: true
  - name: b
    path_prefix: /api
    target: http://example.org
    timeout_ms: 2000
    auth_required: false
`), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.Port != 8081 {
		t.Fatalf("unexpected port %d", cfg.Server.Port)
	}
	if cfg.Routes[0].PathPrefix != "/api/a" {
		t.Fatalf("routes not sorted longest first: %#v", cfg.Routes)
	}
}

func TestLoadRejectsInvalidRoute(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "gateway.yaml")
	if err := os.WriteFile(path, []byte(`
server:
  port: 8080
routes:
  - name: bad
    path_prefix: api
    target: http://example.com
`), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := Load(path); err == nil {
		t.Fatal("expected error")
	}
}
