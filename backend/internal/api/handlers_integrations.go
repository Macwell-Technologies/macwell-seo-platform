package api

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/agent/llm"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/auth"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/google"
)

type googleConnectRequest struct {
	SiteID   uint64 `json:"site_id" validate:"required,min=1"`
	Provider string `json:"provider" validate:"required,oneof=google_search_console google_analytics_4 google_business_profile"`
	ReadOnly bool   `json:"read_only"`
}

type googleDisconnectRequest struct {
	SiteID   uint64 `json:"site_id" validate:"required,min=1"`
	Provider string `json:"provider" validate:"required,oneof=google_search_console google_analytics_4 google_business_profile"`
}

func (s *Server) resolveTargetSiteID(r *http.Request) (uint64, error) {
	if raw := strings.TrimSpace(r.URL.Query().Get("site_id")); raw != "" {
		id, err := strconv.ParseUint(raw, 10, 64)
		if err != nil || id == 0 {
			return 0, errors.New("site_id must be a positive integer")
		}
		return id, nil
	}
	sites, err := s.store.ListSites(r.Context())
	if err != nil {
		return 0, err
	}
	if len(sites) == 0 {
		return 0, db.ErrNotFound
	}
	return sites[0].ID, nil
}

func (s *Server) handleIntegrationsStatus(w http.ResponseWriter, r *http.Request) {
	sites, err := s.store.ListSites(r.Context())
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to load sites")
		return
	}

	siteID, siteErr := s.resolveTargetSiteID(r)
	connsByProvider := map[string]db.OAuthConnectionRecord{}
	cursors := map[string]db.SyncCursorRecord{}
	quotas := map[string]db.APIQuotaRecord{}

	if siteErr == nil {
		conns, err := s.store.ListOAuthConnections(r.Context(), siteID)
		if err == nil {
			for _, c := range conns {
				connsByProvider[c.Provider] = c
			}
		}
		for _, spec := range []struct{ p, k string }{
			{db.ProviderGSC, "search_analytics"},
			{db.ProviderGA4, "organic_landing_pages"},
		} {
			if cur, err := s.store.GetSyncCursor(r.Context(), siteID, spec.p, spec.k); err == nil {
				cursors[spec.p] = cur
			}
		}
		now := time.Now().UTC()
		for _, qProv := range []string{db.ProviderGSC, "gsc_url_inspection", db.ProviderGA4, db.ProviderGBP} {
			if q, err := s.store.GetAPIQuotaUsage(r.Context(), qProv, siteID, now); err == nil {
				quotas[qProv] = q
			}
		}
	}

	var aiProviders []llm.ProviderSummary
	if s.agent != nil && s.agent.LLM != nil {
		aiProviders = s.agent.LLM.ProvidersSummary()
	} else {
		aiProviders = llm.NewClient(s.cfg, nil, nil).ProvidersSummary()
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"google_oauth_configured": s.cfg.GoogleOAuthConfigured(),
		"psi_api_configured":      s.cfg.GooglePSIAPIKey != "",
		"github_configured":       s.cfg.GitHubConfigured(),
		"github_repo":             s.cfg.GitHubOwner + "/" + s.cfg.GitHubRepo,
		"github_pr_only":          s.cfg.GitHubPROnly,
		"website_repo_configured": s.cfg.WebsiteRepoConfigured(),
		"website_repo":            s.cfg.WebsiteRepoSlug(),
		"website_repo_framework":  s.cfg.WebsiteRepoFramework,
		"website_pr_only":         s.cfg.WebsitePROnly,
		"litellm_configured":      s.cfg.LiteLLMConfigured(),
		"litellm_model":           s.cfg.LiteLLMModel,
		"ai_reviewer_configured":  s.cfg.AIReviewerConfigured(),
		"ai_providers":            aiProviders,
		"active_site_id":          siteID,
		"sites":                   sites,
		"connections":             connsByProvider,
		"sync_cursors":            cursors,
		"quota_usage":             quotas,
	})
}

func (s *Server) handleGoogleConnect(w http.ResponseWriter, r *http.Request) {
	if s.google == nil {
		s.writeGoogleError(w, r, google.ErrOAuthNotConfigured)
		return
	}
	var req googleConnectRequest
	if details, err := decodeAndValidate(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", err.Error(), details...)
		return
	}

	user, _ := auth.UserFromContext(r.Context())
	authURL, err := s.google.BeginAuth(r.Context(), user.ID, req.SiteID, req.Provider, req.ReadOnly)
	if err != nil {
		s.writeGoogleError(w, r, err)
		return
	}

	_ = s.store.InsertActivityLog(r.Context(), &user.ID, &req.SiteID, "google.oauth.begin", "integration", req.Provider, clientIP(r), "")
	writeJSON(w, http.StatusOK, map[string]any{"auth_url": authURL})
}

func (s *Server) handleGoogleCallback(w http.ResponseWriter, r *http.Request) {
	baseRedirect := strings.TrimRight(s.cfg.AppBaseURL, "/") + "/integrations"
	if s.google == nil {
		http.Redirect(w, r, baseRedirect+"?oauth_error="+url.QueryEscape("Google OAuth unavailable"), http.StatusFound)
		return
	}
	if oauthErr := strings.TrimSpace(r.URL.Query().Get("error")); oauthErr != "" {
		http.Redirect(w, r, baseRedirect+"?oauth_error="+url.QueryEscape(oauthErr), http.StatusFound)
		return
	}

	state := r.URL.Query().Get("state")
	code := r.URL.Query().Get("code")
	conn, err := s.google.HandleCallback(r.Context(), state, code)
	if err != nil {
		s.log.Warn("google oauth callback failed", "error", err)
		http.Redirect(w, r, baseRedirect+"?oauth_error="+url.QueryEscape("OAuth verification failed"), http.StatusFound)
		return
	}

	user, _ := auth.UserFromContext(r.Context())
	_ = s.store.InsertActivityLog(r.Context(), &user.ID, &conn.SiteID, "google.oauth.connected", "integration", conn.Provider, clientIP(r), "")
	http.Redirect(w, r, baseRedirect+"?connected="+url.QueryEscape(conn.Provider), http.StatusFound)
}

func (s *Server) handleGoogleDisconnect(w http.ResponseWriter, r *http.Request) {
	if s.google == nil {
		s.writeGoogleError(w, r, google.ErrOAuthNotConfigured)
		return
	}
	var req googleDisconnectRequest
	if details, err := decodeAndValidate(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", err.Error(), details...)
		return
	}

	if err := s.google.Disconnect(r.Context(), req.SiteID, req.Provider); err != nil {
		s.writeGoogleError(w, r, err)
		return
	}

	user, _ := auth.UserFromContext(r.Context())
	_ = s.store.InsertActivityLog(r.Context(), &user.ID, &req.SiteID, "google.oauth.disconnected", "integration", req.Provider, clientIP(r), "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) writeGoogleError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, google.ErrOAuthNotConfigured):
		writeError(w, r, http.StatusServiceUnavailable, "oauth_not_configured", err.Error())
	case errors.Is(err, google.ErrNotConnected):
		writeError(w, r, http.StatusPreconditionFailed, "integration_not_connected", err.Error())
	case errors.Is(err, google.ErrPropertyNotSet):
		writeError(w, r, http.StatusPreconditionFailed, "property_not_selected", err.Error())
	case errors.Is(err, google.ErrQuotaExceeded):
		writeError(w, r, http.StatusTooManyRequests, "google_quota_exceeded", err.Error())
	case errors.Is(err, google.ErrPendingApproval):
		writeError(w, r, http.StatusForbidden, "gbp_pending_approval", err.Error())
	case errors.Is(err, db.ErrNotFound):
		writeError(w, r, http.StatusNotFound, "not_found", "Requested site or connection not found")
	default:
		s.log.Error("google integration operation failed", "error", err)
		writeError(w, r, http.StatusBadGateway, "google_api_error", err.Error())
	}
}
