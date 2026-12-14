package api

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/auth"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/config"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
)

// Server encapsulates the HTTP router, dependencies, and runtime config.
type Server struct {
	cfg   config.Config
	log   *slog.Logger
	store db.Store
}

// NewRouter builds the configured chi HTTP handler with security, logging, and API routes.
func NewRouter(cfg config.Config, log *slog.Logger, store db.Store) http.Handler {
	s := &Server{
		cfg:   cfg,
		log:   log,
		store: store,
	}

	r := chi.NewRouter()
	rl := newIPRateLimiter(cfg.RateLimitRPS, cfg.RateLimitBurst)

	r.Use(middleware.RequestID)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(30 * time.Second))
	r.Use(structuredLoggerMiddleware(log))
	r.Use(securityHeadersMiddleware)
	r.Use(corsMiddleware(cfg.CORSAllowedOrigins))
	r.Use(maxBodyBytesMiddleware(1 << 20))
	r.Use(rateLimitMiddleware(rl))
	r.Use(requireSameOriginMiddleware(cfg.CORSAllowedOrigins))

	r.Get("/healthz", s.handleLiveness)
	r.Get("/readyz", s.handleReadiness)

	r.Route("/api/v1", func(v1 chi.Router) {
		v1.Get("/health", s.handleAPIHealth)
		v1.Get("/openapi.yaml", s.handleOpenAPIYAML)
		v1.Get("/openapi.json", s.handleOpenAPIJSON)

		v1.Post("/auth/login", s.handleLogin)
		v1.Post("/auth/logout", s.handleLogout)

		v1.Group(func(protected chi.Router) {
			protected.Use(requireAuthMiddleware(store))

			protected.Get("/auth/me", s.handleMe)
			protected.Get("/overview", s.handleOverview)
			protected.Get("/sites", s.handleListSites)
			protected.Get("/activity-logs", s.handleListActivityLogs)

			protected.With(requireRoleMiddleware(auth.RoleAdmin, auth.RoleEditor)).Post("/sites", s.handleCreateSite)
		})
	})

	return r
}
