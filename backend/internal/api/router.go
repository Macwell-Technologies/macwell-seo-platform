package api

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/agent"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/auth"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/config"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/crawler"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/google"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/intelligence"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/keywords"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/pagespeed"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/seo"
)

// Server encapsulates the HTTP router, dependencies, and runtime config.
type Server struct {
	cfg       config.Config
	log       *slog.Logger
	store     db.Store
	google    *google.Service
	crawler   *crawler.Service
	auditor   *seo.Auditor
	keywords  *keywords.Engine
	pagespeed *pagespeed.Service
	intel     *intelligence.Engine
	agent     *agent.Supervisor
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
	crawlSvc := crawler.NewService(store, log)
	psiSvc := pagespeed.NewService(cfg, store, log)
	intelSvc := intelligence.NewEngine(store)
	return NewRouterWithServices(cfg, log, store, googleSvc, crawlSvc, psiSvc, intelSvc)
}

// NewRouterWithServices constructs the HTTP router with explicit injectable backend services.
func NewRouterWithServices(
	cfg config.Config,
	log *slog.Logger,
	store db.Store,
	googleSvc *google.Service,
	crawlSvc *crawler.Service,
	psiSvc *pagespeed.Service,
	intelSvc *intelligence.Engine,
) http.Handler {
	return NewRouterWithSupervisor(cfg, log, store, googleSvc, crawlSvc, psiSvc, intelSvc, nil)
}

// NewRouterWithSupervisor constructs the HTTP router wired to an optional background Agent Supervisor.
func NewRouterWithSupervisor(
	cfg config.Config,
	log *slog.Logger,
	store db.Store,
	googleSvc *google.Service,
	crawlSvc *crawler.Service,
	psiSvc *pagespeed.Service,
	intelSvc *intelligence.Engine,
	sup *agent.Supervisor,
) http.Handler {
	auditorSvc := seo.NewAuditor(store)
	kwSvc := keywords.NewEngine(store)
	if intelSvc == nil {
		intelSvc = intelligence.NewEngine(store)
	}
	if crawlSvc == nil {
		crawlSvc = crawler.NewService(store, log)
	}
	if psiSvc == nil {
		psiSvc = pagespeed.NewService(cfg, store, log)
	}
	if sup == nil {
		sup = agent.NewSupervisor(agent.Dependencies{
			Config:    cfg,
			Store:     store,
			Log:       log,
			Google:    googleSvc,
			Crawler:   crawlSvc,
			Auditor:   auditorSvc,
			Keywords:  kwSvc,
			PageSpeed: psiSvc,
			Intel:     intelSvc,
		})
	}

	crawlSvc.SetOnCompleted(func(ctx context.Context, siteID, crawlRunID uint64) {
		if _, err := auditorSvc.AuditCrawlRun(ctx, siteID, crawlRunID); err != nil {
			log.Warn("post-crawl technical audit failed", "site_id", siteID, "crawl_run_id", crawlRunID, "error", err)
			return
		}
		if _, err := intelSvc.RefreshSiteOpportunities(ctx, siteID); err != nil {
			log.Warn("post-audit intelligence refresh failed", "site_id", siteID, "error", err)
		}
	})

	s := &Server{
		cfg:       cfg,
		log:       log,
		store:     store,
		google:    googleSvc,
		crawler:   crawlSvc,
		auditor:   auditorSvc,
		keywords:  kwSvc,
		pagespeed: psiSvc,
		intel:     intelSvc,
		agent:     sup,
	}

	r := chi.NewRouter()
	rl := newIPRateLimiter(cfg.RateLimitRPS, cfg.RateLimitBurst)

	r.Use(middleware.RequestID)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(60 * time.Second))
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

			// Phase 4: Safe Crawler
			protected.Get("/crawls", s.handleListCrawls)
			protected.Get("/crawls/{id}", s.handleGetCrawl)
			protected.Get("/crawls/{id}/pages", s.handleListCrawledPages)
			protected.With(requireRoleMiddleware(auth.RoleAdmin, auth.RoleEditor)).Post("/crawls", s.handleStartCrawl)
			protected.With(requireRoleMiddleware(auth.RoleAdmin, auth.RoleEditor)).Post("/crawls/{id}/cancel", s.handleCancelCrawl)

			// Phase 4: Technical SEO Audits & Website Health
			protected.Get("/health/summary", s.handleHealthSummary)
			protected.Get("/seo/audits/latest", s.handleGetLatestAudit)
			protected.Get("/seo/audits/compare", s.handleCompareAudits)
			protected.Get("/seo/findings", s.handleListSEOFindings)
			protected.Get("/seo/findings/{id}", s.handleGetSEOFinding)
			protected.With(requireRoleMiddleware(auth.RoleAdmin, auth.RoleEditor)).Post("/seo/audit", s.handleRunSEOAudit)
			protected.With(requireRoleMiddleware(auth.RoleAdmin, auth.RoleEditor)).Patch("/seo/findings/{id}", s.handleUpdateSEOFinding)

			// Phase 4: Keyword Intelligence
			protected.Get("/keywords/summary", s.handleKeywordSummary)
			protected.Get("/keywords/opportunities", s.handleListKeywordOpportunities)
			protected.Get("/keywords/associations", s.handleListKeywordAssociations)
			protected.With(requireRoleMiddleware(auth.RoleAdmin, auth.RoleEditor)).Post("/keywords/analyze", s.handleAnalyzeKeywords)
			protected.With(requireRoleMiddleware(auth.RoleAdmin, auth.RoleEditor)).Patch("/keywords/opportunities/{id}", s.handleUpdateKeywordOpportunity)

			// Phase 4: PageSpeed Insights v5
			protected.Get("/pagespeed/status", s.handlePageSpeedStatus)
			protected.Get("/pagespeed/audits", s.handleListPageSpeedAudits)
			protected.With(requireRoleMiddleware(auth.RoleAdmin, auth.RoleEditor)).Post("/pagespeed/audit", s.handleRunPageSpeedAudit)

			// Phase 4: Unified Intelligence & Competitors
			protected.Get("/intelligence/opportunities", s.handleListSEOOpportunities)
			protected.Get("/intelligence/opportunities/{id}", s.handleGetSEOOpportunity)
			protected.With(requireRoleMiddleware(auth.RoleAdmin, auth.RoleEditor)).Post("/intelligence/refresh", s.handleRefreshIntelligence)
			protected.With(requireRoleMiddleware(auth.RoleAdmin, auth.RoleEditor)).Patch("/intelligence/opportunities/{id}", s.handleUpdateSEOOpportunity)

			protected.Get("/competitors", s.handleListCompetitors)
			protected.With(requireRoleMiddleware(auth.RoleAdmin, auth.RoleEditor)).Post("/competitors/analyze", s.handleAnalyzeCompetitor)
			protected.With(requireRoleMiddleware(auth.RoleAdmin, auth.RoleEditor)).Post("/competitors/discover", s.handleDiscoverCompetitors)

			// Phase 5: Persistent Autonomous SEO Agent
			protected.Get("/agent/status", s.handleAgentStatus)
			protected.Get("/agent/health", s.handleAgentHealth)
			protected.Get("/agent/config", s.handleGetAgentConfig)
			protected.With(requireRoleMiddleware(auth.RoleAdmin)).Patch("/agent/config", s.handleUpdateAgentConfig)
			protected.Get("/agent/schedules", s.handleListAgentSchedules)
			protected.Get("/agent/schedules/executions", s.handleListAgentJobExecutions)
			protected.With(requireRoleMiddleware(auth.RoleAdmin)).Patch("/agent/schedules/{id}", s.handleToggleAgentSchedule)
			protected.With(requireRoleMiddleware(auth.RoleAdmin)).Post("/agent/schedules/{id}/run", s.handleRunAgentSchedule)
			protected.Get("/agent/tasks", s.handleListAgentTasks)
			protected.Get("/agent/tasks/{id}", s.handleGetAgentTask)
			protected.With(requireRoleMiddleware(auth.RoleAdmin, auth.RoleEditor)).Post("/agent/tasks", s.handleCreateAgentTask)
			protected.With(requireRoleMiddleware(auth.RoleAdmin, auth.RoleEditor)).Post("/agent/tasks/{id}/cancel", s.handleCancelAgentTask)
			protected.Get("/agent/plans", s.handleListAgentPlans)
			protected.With(requireRoleMiddleware(auth.RoleAdmin, auth.RoleEditor)).Post("/agent/plans/generate", s.handleGenerateAgentPlan)
			protected.Get("/agent/decisions", s.handleListAgentDecisions)
			protected.Get("/agent/approvals", s.handleListAgentApprovals)
			protected.With(requireRoleMiddleware(auth.RoleAdmin)).Post("/agent/approvals/{id}/decide", s.handleDecideAgentApproval)
			protected.Get("/agent/changes", s.handleListAgentChanges)
			protected.With(requireRoleMiddleware(auth.RoleAdmin, auth.RoleEditor)).Post("/agent/changes/verify", s.handleVerifyAgentChanges)
			protected.Get("/agent/github/status", s.handleAgentGitHubStatus)
			protected.Get("/agent/website-repo/status", s.handleAgentWebsiteRepoStatus)
			protected.Get("/agent/llm/status", s.handleAgentLLMStatus)

			// Content Optimizer, Content Calendar, Internal Linking, Backlinks, Reports
			protected.Get("/content/briefs", s.handleListContentBriefs)
			protected.With(requireRoleMiddleware(auth.RoleAdmin, auth.RoleEditor)).Post("/content/briefs/generate", s.handleGenerateContentBrief)
			protected.With(requireRoleMiddleware(auth.RoleAdmin, auth.RoleEditor)).Patch("/content/briefs/{id}", s.handleUpdateContentBrief)

			protected.Get("/content/calendar", s.handleListContentCalendar)
			protected.With(requireRoleMiddleware(auth.RoleAdmin, auth.RoleEditor)).Post("/content/calendar", s.handleCreateContentCalendarItem)
			protected.With(requireRoleMiddleware(auth.RoleAdmin, auth.RoleEditor)).Patch("/content/calendar/{id}", s.handleUpdateContentCalendarItem)

			protected.Get("/internal-links", s.handleListInternalLinks)
			protected.With(requireRoleMiddleware(auth.RoleAdmin, auth.RoleEditor)).Post("/internal-links/analyze", s.handleAnalyzeInternalLinks)
			protected.With(requireRoleMiddleware(auth.RoleAdmin, auth.RoleEditor)).Patch("/internal-links/{id}", s.handleUpdateInternalLink)

			protected.Get("/backlinks", s.handleListBacklinks)
			protected.With(requireRoleMiddleware(auth.RoleAdmin, auth.RoleEditor)).Post("/backlinks/discover", s.handleDiscoverBacklinks)
			protected.With(requireRoleMiddleware(auth.RoleAdmin, auth.RoleEditor)).Post("/backlinks", s.handleCreateBacklink)
			protected.With(requireRoleMiddleware(auth.RoleAdmin, auth.RoleEditor)).Patch("/backlinks/{id}", s.handleUpdateBacklink)

			protected.Get("/reports", s.handleListSEOReports)
			protected.With(requireRoleMiddleware(auth.RoleAdmin, auth.RoleEditor)).Post("/reports/generate", s.handleGenerateSEOReport)

			// Multi-Platform Social & Business Profile Publishing Hub
			protected.Get("/social/channels", s.handleListSocialChannels)
			protected.With(requireRoleMiddleware(auth.RoleAdmin, auth.RoleEditor)).Post("/social/channels", s.handleCreateSocialChannel)
			protected.With(requireRoleMiddleware(auth.RoleAdmin, auth.RoleEditor)).Put("/social/channels/{platform}", s.handleUpsertSocialChannel)
			protected.Get("/social/posts", s.handleListSocialPosts)
			protected.With(requireRoleMiddleware(auth.RoleAdmin, auth.RoleEditor)).Post("/social/posts/adapt", s.handleAdaptSocialPost)
			protected.With(requireRoleMiddleware(auth.RoleAdmin, auth.RoleEditor)).Post("/social/posts", s.handleCreateSocialPost)
			protected.With(requireRoleMiddleware(auth.RoleAdmin, auth.RoleEditor)).Post("/social/posts/{id}/publish", s.handlePublishSocialPost)
			protected.With(requireRoleMiddleware(auth.RoleAdmin, auth.RoleEditor)).Post("/social/posts/{id}/mark-published", s.handleMarkSocialPostPublished)
		})
	})

	return r
}
