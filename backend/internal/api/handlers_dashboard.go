package api

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/auth"
)

type createSiteRequest struct {
	Domain      string `json:"domain" validate:"required,hostname,max=255"`
	BaseURL     string `json:"base_url" validate:"required,url,max=512"`
	DisplayName string `json:"display_name" validate:"required,min=2,max=255"`
	IsPrimary   bool   `json:"is_primary"`
}

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	metrics, err := s.store.GetOverviewMetrics(r.Context())
	if err != nil {
		s.log.Error("overview query failed", "error", err)
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to load overview metrics")
		return
	}
	metrics.AutoPublishEnabled = s.cfg.AutoPublishEnabled

	writeJSON(w, http.StatusOK, map[string]any{
		"overview":           metrics,
		"target_site_domain": s.cfg.TargetSiteDomain,
		"target_site_url":    s.cfg.TargetSiteURL,
		"integrations_status": map[string]string{
			"google_search_console": "not_connected",
			"google_analytics_4":    "optional_not_connected",
			"google_business":       "pending_capability_check",
			"pagespeed_insights":    "not_configured",
			"litellm":               "optional_not_configured",
		},
	})
}

func (s *Server) handleListSites(w http.ResponseWriter, r *http.Request) {
	sites, err := s.store.ListSites(r.Context())
	if err != nil {
		s.log.Error("list sites failed", "error", err)
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to list sites")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sites": sites})
}

func (s *Server) handleCreateSite(w http.ResponseWriter, r *http.Request) {
	var req createSiteRequest
	if details, err := decodeAndValidate(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", err.Error(), details...)
		return
	}

	parsed, err := url.Parse(req.BaseURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		writeError(w, r, http.StatusBadRequest, "validation_error", "base_url must use http or https")
		return
	}

	user, _ := auth.UserFromContext(r.Context())
	domain := strings.ToLower(strings.TrimSpace(req.Domain))
	baseURL := strings.TrimRight(strings.TrimSpace(req.BaseURL), "/")
	displayName := strings.TrimSpace(req.DisplayName)

	site, err := s.store.CreateSite(r.Context(), domain, baseURL, displayName, req.IsPrimary, user.ID)
	if err != nil {
		s.log.Error("create site failed", "error", err)
		writeError(w, r, http.StatusConflict, "site_create_failed", "Could not create site (domain may already exist)")
		return
	}
	_ = s.store.InsertActivityLog(r.Context(), &user.ID, &site.ID, "site.create", "site", domain, clientIP(r), "")
	writeJSON(w, http.StatusCreated, map[string]any{"site": site})
}

func (s *Server) handleListActivityLogs(w http.ResponseWriter, r *http.Request) {
	limit := 25
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 1 && n <= 100 {
			limit = n
		}
	}
	logs, err := s.store.ListActivityLogs(r.Context(), limit)
	if err != nil {
		s.log.Error("list activity logs failed", "error", err)
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to load activity logs")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"logs": logs})
}
