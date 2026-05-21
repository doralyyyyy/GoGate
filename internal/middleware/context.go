package middleware

import (
	"context"

	"gogate/internal/config"
)

type contextKey string

const routeContextKey contextKey = "route"

func WithRoute(ctx context.Context, route config.RouteConfig) context.Context {
	return context.WithValue(ctx, routeContextKey, route)
}

func RouteFromContext(ctx context.Context) (config.RouteConfig, bool) {
	route, ok := ctx.Value(routeContextKey).(config.RouteConfig)
	return route, ok
}
