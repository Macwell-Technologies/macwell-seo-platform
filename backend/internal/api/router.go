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
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/google"
)

// Server encapsulates the HTTP router, dependencies, and runtime config.
type Server struct {
	cfg    config.Config
	log    *slog.Logger
	store  db.Store
	google *google.Service
}

// NewRouter builds the configured chi HTTP handler with security, logging, and API routes.
func NewRouter(cfg config.Config, log *slog.Logger, store db.Store) http.Handler {
	googleSvc, err := google.NewService(cfg, store, log)
	if err != nil {
		log.Warn("google integration service unavailable at startup", "error", err)
	}
	return NewRouterWithGoogle(cfg, log, store, googleSvc)
}

// NewRouterWithGoogle allows tests to inject a Google Service with mocked endpoints.
func NewRouterWithGoogle(cfg config.Config, log *slog.Logger, store db.Store, googleSvc *google.Service) http.Handler {
	s := &Server{
		cfg:    cfg,
		log:    log,
		store:  store,
		google: googleSvc,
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

			// Phase 3: Google Integrations
			protected.Get("/integrations/status", s.handleIntegrationsStatus)
			protected.Get("/integrations/google/callback", s.handleGoogleCallback)
			protected.With(requireRoleMiddleware(auth.RoleAdmin)).Post("/integrations/google/connect", s.handleGoogleConnect)
			protected.With(requireRoleMiddleware(auth.RoleAdmin)).Post("/integrations/google/disconnect", s.handleGoogleDisconnect)

			protected.Get("/gsc/properties", s.handleGSCListProperties)
			protected.Get("/gsc/analytics", s.handleGSCAnalytics)
			protected.Get("/gsc/sitemaps", s.handleGSCSitemaps)
			protected.Get("/gsc/inspections", s.handleGSCInspections)
			protected.With(requireRoleMiddleware(auth.RoleAdmin, auth.RoleEditor)).Post("/gsc/properties/select", s.handleGSCSelectProperty)
			protected.With(requireRoleMiddleware(auth.RoleAdmin, auth.RoleEditor)).Post("/gsc/sync", s.handleGSCSync)
			protected.With(requireRoleMiddleware(auth.RoleAdmin, auth.RoleEditor)).Post("/gsc/sitemaps/submit", s.handleGSCSubmitSitemap)
			protected.With(requireRoleMiddleware(auth.RoleAdmin, auth.RoleEditor)).Post("/gsc/inspect", s.handleGSCInspectURL)

			protected.Get("/ga4/properties", s.handleGA4ListProperties)
			protected.Get("/ga4/organic-pages", s.handleGA4OrganicPages)
			protected.With(requireRoleMiddleware(auth.RoleAdmin, auth.RoleEditor)).Post("/ga4/properties/select", s.handleGA4SelectProperty)
			protected.With(requireRoleMiddleware(auth.RoleAdmin, auth.RoleEditor)).Post("/ga4/sync", s.handleGA4Sync)

			protected.Get("/gbp/locations", s.handleGBPLocations)
			protected.With(requireRoleMiddleware(auth.RoleAdmin, auth.RoleEditor)).Post("/gbp/sync", s.handleGBPSync)
		})
	})

	return r
}
