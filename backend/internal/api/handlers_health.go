package api

import (
	"context"
	"net/http"
	"time"
)

func (s *Server) handleLiveness(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"time":   time.Now().UTC().Format(time.RFC3339),
	})
}

func (s *Server) handleReadiness(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.store.Ping(ctx); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"status":    "unavailable",
			"db_status": "error",
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":    "ready",
		"db_status": "ok",
	})
}

func (s *Server) handleAPIHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	dbStatus := "ok"
	if err := s.store.Ping(ctx); err != nil {
		dbStatus = "degraded"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"service":       "macwell-seo-platform",
		"phase":         "5-autonomous-agent",
		"environment":   s.cfg.AppEnv,
		"db_status":     dbStatus,
		"agent_enabled": s.cfg.AgentEnabled,
		"timestamp":     time.Now().UTC().Format(time.RFC3339),
	})
}
