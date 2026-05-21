package middleware

import (
	"log/slog"
	"net"
	"net/http"
	"time"
)

func Logging(logger *slog.Logger, routeNameForPath ...func(string) string) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			recorder := NewResponseRecorder(w)
			next.ServeHTTP(recorder, r)

			logger.Info("request completed",
				"method", r.Method,
				"path", r.URL.Path,
				"client_ip", clientIP(r),
				"status", recorder.Status(),
				"bytes", recorder.Bytes(),
				"duration_ms", time.Since(start).Milliseconds(),
				"route", routeName(r, routeNameForPath...),
			)
		})
	}
}

func clientIP(r *http.Request) string {
	if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
		return forwarded
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func routeName(r *http.Request, matchers ...func(string) string) string {
	if route, ok := RouteFromContext(r.Context()); ok {
		return route.Name
	}
	for _, matcher := range matchers {
		if matcher == nil {
			continue
		}
		if name := matcher(r.URL.Path); name != "" {
			return name
		}
	}
	return ""
}
