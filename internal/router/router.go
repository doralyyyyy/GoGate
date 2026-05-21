package router

import (
	"gogate/internal/config"
)

type Router struct {
	routes []config.RouteConfig
}

func New(routes []config.RouteConfig) *Router {
	copied := make([]config.RouteConfig, len(routes))
	copy(copied, routes)
	return &Router{routes: copied}
}

func (r *Router) Match(path string) (config.RouteConfig, bool) {
	var (
		best    config.RouteConfig
		bestLen int
		matched bool
	)
	for _, route := range r.routes {
		if matches(path, route.PathPrefix) && len(route.PathPrefix) >= bestLen {
			best = route
			bestLen = len(route.PathPrefix)
			matched = true
		}
	}
	return best, matched
}

func (r *Router) Routes() []config.RouteConfig {
	copied := make([]config.RouteConfig, len(r.routes))
	copy(copied, r.routes)
	return copied
}

func matches(path, prefix string) bool {
	if prefix == "/" {
		return len(path) > 0 && path[0] == '/'
	}
	if path == prefix {
		return true
	}
	return len(path) > len(prefix) && path[:len(prefix)] == prefix && path[len(prefix)] == '/'
}
