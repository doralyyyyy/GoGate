package app

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"gogate/internal/admin"
	"gogate/internal/config"
	"gogate/internal/health"
	"gogate/internal/middleware"
	"gogate/internal/proxy"
	"gogate/internal/router"
)

type Gateway struct {
	config       *config.Config
	router       *router.Router
	monitor      *health.Monitor
	proxyFactory *proxy.Factory
	logger       *slog.Logger
	handler      http.Handler
}

func New(cfg *config.Config, logger *slog.Logger) *Gateway {
	routeMatcher := router.New(cfg.Routes)
	monitor := health.NewMonitor(cfg.Routes, cfg.Health, logger)
	proxyFactory := proxy.NewFactory(logger)

	gateway := &Gateway{
		config:       cfg,
		router:       routeMatcher,
		monitor:      monitor,
		proxyFactory: proxyFactory,
		logger:       logger,
	}
	gateway.handler = gateway.buildHandler()
	return gateway
}

func (g *Gateway) Handler() http.Handler {
	return g.handler
}

func (g *Gateway) Monitor() *health.Monitor {
	return g.monitor
}

func (g *Gateway) buildHandler() http.Handler {
	mux := http.NewServeMux()
	admin.New(g.router, g.monitor).Register(mux)

	proxyHandler := http.HandlerFunc(g.serveProxy)
	mux.Handle("/", middleware.Chain(
		proxyHandler,
		g.routeMiddleware(),
		middleware.JWTAuth(g.config.Auth.Enabled, g.config.Auth.JWTSecret),
		middleware.RouteTimeout(),
	))

	limiter := middleware.NewRateLimiter(g.config.RateLimit.Enabled, g.config.RateLimit.RequestsPerMinute)
	limiter.StartCleanup(30 * time.Second)

	return middleware.Chain(
		mux,
		middleware.Logging(g.logger, g.routeNameForPath),
		limiter.Middleware(),
	)
}

func (g *Gateway) serveProxy(w http.ResponseWriter, r *http.Request) {
	route, ok := middleware.RouteFromContext(r.Context())
	if !ok {
		writeJSONError(w, http.StatusInternalServerError, "route not resolved")
		return
	}

	reverseProxy, err := g.proxyFactory.ProxyFor(route)
	if err != nil {
		g.logger.Error("create reverse proxy", "route", route.Name, "target", route.Target, "error", err)
		writeJSONError(w, http.StatusBadGateway, "invalid upstream")
		return
	}

	reverseProxy.ServeHTTP(w, r)
}

func (g *Gateway) routeMiddleware() middleware.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			route, ok := g.router.Match(r.URL.Path)
			if !ok {
				writeJSONError(w, http.StatusNotFound, "route not found")
				return
			}

			if !g.monitor.IsHealthy(route.Name) {
				writeJSONError(w, http.StatusServiceUnavailable, "service unhealthy")
				return
			}

			next.ServeHTTP(w, r.WithContext(middleware.WithRoute(r.Context(), route)))
		})
	}
}

func (g *Gateway) routeNameForPath(path string) string {
	route, ok := g.router.Match(path)
	if !ok {
		return ""
	}
	return route.Name
}

func writeJSONError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}
