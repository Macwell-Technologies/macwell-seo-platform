package api

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/agent/llm"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/auth"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/crawler"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/pagespeed"
)

type runPSIRequest struct {
	SiteID   uint64 `json:"site_id" validate:"required,min=1"`
	URL      string `json:"url" validate:"required,url,max=2048"`
	Strategy string `json:"strategy" validate:"required,oneof=mobile desktop both"`
	Force    bool   `json:"force"`
}

type updateSEOOpportunityRequest struct {
	Status string `json:"status" validate:"required,oneof=open planned in_progress completed dismissed"`
}

type analyzeCompetitorRequest struct {
	SiteID uint64 `json:"site_id" validate:"required,min=1"`
	URL    string `json:"url" validate:"required,url,max=2048"`
}

func (s *Server) handlePageSpeedStatus(w http.ResponseWriter, r *http.Request) {
	siteID, _ := s.resolveTargetSiteID(r)
	var quota db.APIQuotaRecord
	if siteID > 0 {
		quota, _ = s.store.GetAPIQuotaUsage(r.Context(), pagespeed.ProviderName, siteID, time.Now().UTC())
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"psi_api_configured": s.pagespeed.IsConfigured(),
		"daily_soft_cap":     pagespeed.DailySoftCap,
		"cache_ttl_hours":    int(pagespeed.DefaultCacheTTL.Hours()),
		"quota":              quota,
	})
}

func (s *Server) handleRunPageSpeedAudit(w http.ResponseWriter, r *http.Request) {
	var req runPSIRequest
	if details, err := decodeAndValidate(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", err.Error(), details...)
		return
	}
	site, err := s.store.GetSiteByID(r.Context(), req.SiteID)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, r, http.StatusNotFound, "site_not_found", "Site not found")
			return
		}
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to look up site")
		return
	}

	strategies := []string{req.Strategy}
	if req.Strategy == "both" {
		strategies = []string{"mobile", "desktop"}
	}

	results := make([]pagespeed.AuditResult, 0, len(strategies))
	for _, strat := range strategies {
		res, runErr := s.pagespeed.RunAudit(r.Context(), site, req.URL, strat, req.Force)
		if runErr != nil {
			switch {
			case errors.Is(runErr, pagespeed.ErrNotConfigured):
				writeError(w, r, http.StatusServiceUnavailable, "psi_not_configured", runErr.Error())
			case errors.Is(runErr, pagespeed.ErrUnauthorizedURL):
				writeError(w, r, http.StatusBadRequest, "unauthorized_url", runErr.Error())
			case errors.Is(runErr, pagespeed.ErrQuotaExceeded):
				writeError(w, r, http.StatusTooManyRequests, "psi_quota_exceeded", runErr.Error())
			default:
				writeError(w, r, http.StatusBadGateway, "psi_api_error", runErr.Error())
			}
			return
		}
		results = append(results, res)
	}

	if _, err := s.intel.RefreshSiteOpportunities(r.Context(), req.SiteID); err != nil {
		s.log.Warn("intelligence refresh after pagespeed audit failed", "site_id", req.SiteID, "error", err)
	}
	user, _ := auth.UserFromContext(r.Context())
	_ = s.store.InsertActivityLog(r.Context(), &user.ID, &req.SiteID, "pagespeed.audit", "url", req.URL, clientIP(r), "")
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}

func (s *Server) handleListPageSpeedAudits(w http.ResponseWriter, r *http.Request) {
	siteID, err := s.resolveTargetSiteID(r)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"audits": []any{}, "total": 0})
		return
	}
	q := r.URL.Query()
	limit := parseBoundedInt(q.Get("limit"), 30, 1, 100)
	offset := parseBoundedInt(q.Get("offset"), 0, 0, 10000)

	audits, total, err := s.store.ListPageSpeedAudits(r.Context(), siteID, q.Get("url"), q.Get("strategy"), limit, offset)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to load PageSpeed audits")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"site_id":            siteID,
		"psi_api_configured": s.pagespeed.IsConfigured(),
		"audits":             audits,
		"total":              total,
		"limit":              limit,
		"offset":             offset,
	})
}

func (s *Server) handleRefreshIntelligence(w http.ResponseWriter, r *http.Request) {
	var req siteActionRequest
	if details, err := decodeAndValidate(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", err.Error(), details...)
		return
	}
	summary, err := s.intel.RefreshSiteOpportunities(r.Context(), req.SiteID)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "intelligence_refresh_failed", "Failed to compute prioritized SEO opportunities")
		return
	}
	user, _ := auth.UserFromContext(r.Context())
	_ = s.store.InsertActivityLog(r.Context(), &user.ID, &req.SiteID, "intelligence.refresh", "site", strconv.FormatUint(req.SiteID, 10), clientIP(r), "")
	writeJSON(w, http.StatusOK, map[string]any{"summary": summary})
}

func (s *Server) handleListSEOOpportunities(w http.ResponseWriter, r *http.Request) {
	siteID, err := s.resolveTargetSiteID(r)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"opportunities": []any{}, "total": 0})
		return
	}
	q := r.URL.Query()
	limit := parseBoundedInt(q.Get("limit"), 50, 1, 200)
	offset := parseBoundedInt(q.Get("offset"), 0, 0, 20000)

	opps, total, err := s.store.ListSEOOpportunities(r.Context(), db.SEOOpportunityFilter{
		SiteID:        siteID,
		Category:      q.Get("category"),
		PriorityLevel: q.Get("priority"),
		Status:        q.Get("status"),
		Limit:         limit,
		Offset:        offset,
	})
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to load SEO opportunities")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"site_id":       siteID,
		"opportunities": opps,
		"total":         total,
		"limit":         limit,
		"offset":        offset,
	})
}

func (s *Server) handleGetSEOOpportunity(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUint64Param(r, "id")
	if !ok {
		writeError(w, r, http.StatusBadRequest, "invalid_id", "Opportunity ID must be a positive integer")
		return
	}
	opp, err := s.store.GetSEOOpportunityByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, r, http.StatusNotFound, "not_found", "Opportunity not found")
			return
		}
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to load opportunity")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"opportunity": opp})
}

func (s *Server) handleUpdateSEOOpportunity(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUint64Param(r, "id")
	if !ok {
		writeError(w, r, http.StatusBadRequest, "invalid_id", "Opportunity ID must be a positive integer")
		return
	}
	var req updateSEOOpportunityRequest
	if details, err := decodeAndValidate(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", err.Error(), details...)
		return
	}
	opp, err := s.store.GetSEOOpportunityByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, r, http.StatusNotFound, "not_found", "Opportunity not found")
			return
		}
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to load opportunity")
		return
	}
	if err := s.store.UpdateSEOOpportunityStatus(r.Context(), id, req.Status); err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to update opportunity status")
		return
	}
	user, _ := auth.UserFromContext(r.Context())
	_ = s.store.InsertActivityLog(r.Context(), &user.ID, &opp.SiteID, "intelligence.opportunity.update", "seo_opportunity", strconv.FormatUint(id, 10), clientIP(r), "")
	opp.Status = req.Status
	writeJSON(w, http.StatusOK, map[string]any{"opportunity": opp})
}

func (s *Server) handleListCompetitors(w http.ResponseWriter, r *http.Request) {
	siteID, err := s.resolveTargetSiteID(r)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"competitors": []any{}})
		return
	}
	items, err := s.store.ListCompetitorSnapshots(r.Context(), siteID, 25)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to load competitor snapshots")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"site_id": siteID, "competitors": items})
}

func (s *Server) handleAnalyzeCompetitor(w http.ResponseWriter, r *http.Request) {
	var req analyzeCompetitorRequest
	if details, err := decodeAndValidate(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", err.Error(), details...)
		return
	}
	snap, err := s.intel.AnalyzePublicCompetitor(r.Context(), req.SiteID, req.URL)
	if err != nil {
		if errors.Is(err, crawler.ErrBlockedURL) {
			writeError(w, r, http.StatusBadRequest, "blocked_url", err.Error())
			return
		}
		writeError(w, r, http.StatusBadGateway, "competitor_fetch_failed", err.Error())
		return
	}
	user, _ := auth.UserFromContext(r.Context())
	_ = s.store.InsertActivityLog(r.Context(), &user.ID, &req.SiteID, "competitor.analyze", "competitor_snapshot", snap.CompetitorDomain, clientIP(r), "")
	writeJSON(w, http.StatusOK, map[string]any{"competitor": snap})
}

func (s *Server) handleDiscoverCompetitors(w http.ResponseWriter, r *http.Request) {
	var req siteActionRequest
	if details, err := decodeAndValidate(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", err.Error(), details...)
		return
	}
	site, err := s.store.GetSiteByID(r.Context(), req.SiteID)
	if err != nil {
		writeError(w, r, http.StatusNotFound, "site_not_found", "Target site not found")
		return
	}
	var llmClient *llm.Client
	if s.agent != nil {
		llmClient = s.agent.LLM
	}
	discovery, err := s.intel.DiscoverAndAnalyzeCompetitors(r.Context(), site, llmClient, 4)
	if err != nil {
		writeError(w, r, http.StatusBadGateway, "competitor_discovery_failed", err.Error())
		return
	}
	user, _ := auth.UserFromContext(r.Context())
	var planSummary any
	if s.agent != nil && s.agent.Planner != nil {
		if acfg, aErr := s.agent.Scheduler.EnsureSiteDefaults(r.Context(), site, s.cfg.GitHubOwner, s.cfg.GitHubRepo, s.cfg.GitHubBaseBranch); aErr == nil {
			if summary, pErr := s.agent.Planner.BuildAndEnqueuePlan(r.Context(), site, acfg, "manual_competitor", &user.ID); pErr == nil {
				planSummary = summary
			}
		}
	}
	_ = s.store.InsertActivityLog(r.Context(), &user.ID, &site.ID, "competitor.discover", "site", strconv.FormatUint(site.ID, 10), clientIP(r), "")
	writeJSON(w, http.StatusOK, map[string]any{
		"discovery":    discovery,
		"plan_summary": planSummary,
	})
}
