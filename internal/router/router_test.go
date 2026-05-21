package router

import (
	"testing"

	"gogate/internal/config"
)

func TestLongestPrefixMatch(t *testing.T) {
	r := New([]config.RouteConfig{
		{Name: "generic", PathPrefix: "/api", Target: "http://example.com"},
		{Name: "users", PathPrefix: "/api/users", Target: "http://example.com"},
	})

	route, ok := r.Match("/api/users/123")
	if !ok || route.Name != "users" {
		t.Fatalf("expected users route, got %#v", route)
	}
}
