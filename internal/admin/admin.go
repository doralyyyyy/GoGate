package admin

import (
	"encoding/json"
	"net/http"

	"gogate/internal/health"
	"gogate/internal/router"
)

type Handler struct {
	router  *router.Router
	monitor *health.Monitor
}

func New(router *router.Router, monitor *health.Monitor) *Handler {
	return &Handler{router: router, monitor: monitor}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /admin/routes", h.routes)
	mux.HandleFunc("GET /admin/health", h.health)
}

func (h *Handler) routes(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.router.Routes())
}

func (h *Handler) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.monitor.Snapshot())
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
