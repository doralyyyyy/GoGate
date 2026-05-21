package main

import (
	"encoding/json"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"time"
)

func main() {
	addr := flag.String("addr", ":9001", "listen address")
	name := flag.String("name", "example-service", "service name")
	flag.Parse()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]string{"status": "ok", "service": *name})
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{
			"service": *name,
			"method":  r.Method,
			"path":    r.URL.Path,
			"host":    r.Host,
			"headers": map[string]string{
				"x_gateway":        r.Header.Get("X-Gateway"),
				"x_forwarded_for":  r.Header.Get("X-Forwarded-For"),
				"x_forwarded_host": r.Header.Get("X-Forwarded-Host"),
			},
		})
	})

	server := &http.Server{
		Addr:              *addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	logger.Info("example backend listening", "name", *name, "addr", *addr)
	if err := server.ListenAndServe(); err != nil {
		logger.Error("backend failed", "error", err)
		os.Exit(1)
	}
}

func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}
