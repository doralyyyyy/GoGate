package middleware

import (
	"context"
	"net/http"
)

func RouteTimeout() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			route, ok := RouteFromContext(r.Context())
			if !ok {
				next.ServeHTTP(w, r)
				return
			}

			ctx, cancel := context.WithTimeout(r.Context(), route.Timeout())
			defer cancel()
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
