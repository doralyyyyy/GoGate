package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"

	"gogate/internal/config"
)

type Factory struct {
	logger  *slog.Logger
	mu      sync.RWMutex
	proxies map[string]*httputil.ReverseProxy
}

func NewFactory(logger *slog.Logger) *Factory {
	return &Factory{
		logger:  logger,
		proxies: make(map[string]*httputil.ReverseProxy),
	}
}

func (f *Factory) ProxyFor(route config.RouteConfig) (*httputil.ReverseProxy, error) {
	f.mu.RLock()
	existing := f.proxies[route.Name]
	f.mu.RUnlock()
	if existing != nil {
		return existing, nil
	}

	target, err := url.Parse(route.Target)
	if err != nil {
		return nil, err
	}

	proxy := httputil.NewSingleHostReverseProxy(target)
	originalDirector := proxy.Director
	proxy.Director = func(req *http.Request) {
		originalHost := req.Host
		originalDirector(req)
		req.Host = target.Host
		req.Header.Set("X-Gateway", "go-api-gateway")
		req.Header.Set("X-Forwarded-Host", originalHost)
		appendForwardedFor(req)
	}
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		f.logger.Warn("reverse proxy error", "route", route.Name, "target", route.Target, "error", err)
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(r.Context().Err(), context.DeadlineExceeded) {
			writeJSONError(w, http.StatusGatewayTimeout, "gateway timeout")
			return
		}
		writeJSONError(w, http.StatusBadGateway, "bad gateway")
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	if existing = f.proxies[route.Name]; existing != nil {
		return existing, nil
	}
	f.proxies[route.Name] = proxy
	return proxy, nil
}

func appendForwardedFor(req *http.Request) {
	clientIP, _, err := net.SplitHostPort(req.RemoteAddr)
	if err != nil {
		clientIP = req.RemoteAddr
	}
	if clientIP == "" {
		return
	}

	prior := req.Header.Get("X-Forwarded-For")
	if prior == "" {
		req.Header.Set("X-Forwarded-For", clientIP)
		return
	}
	req.Header.Set("X-Forwarded-For", strings.Join([]string{prior, clientIP}, ", "))
}

func writeJSONError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}
