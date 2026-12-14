package api

import (
	"net/http"
	"strconv"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/auth"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/google"
)

type selectPropertyRequest struct {
	SiteID      uint64 `json:"site_id" validate:"required,min=1"`
	PropertyURI string `json:"property_uri" validate:"required,min=3,max=512"`
}

type siteActionRequest struct {
	SiteID uint64 `json:"site_id" validate:"required,min=1"`
}

type submitSitemapRequest struct {
	SiteID   uint64 `json:"site_id" validate:"required,min=1"`
	FeedPath string `json:"feed_path" validate:"required,url,max=1024"`
}

type inspectURLRequest struct {
	SiteID uint64 `json:"site_id" validate:"required,min=1"`
	URL    string `json:"url" validate:"required,url,max=2048"`
}

func (s *Server) handleGSCListProperties(w http.ResponseWriter, r *http.Request) {
	if s.google == nil {
		s.writeGoogleError(w, r, google.ErrOAuthNotConfigured)
		return
	}
	siteID, err := s.resolveTargetSiteID(r)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "invalid_site", err.Error())
		return
	}
	props, err := s.google.ListGSCProperties(r.Context(), siteID)
	if err != nil {
		s.writeGoogleError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"properties": props})
}

func (s *Server) handleGSCSelectProperty(w http.ResponseWriter, r *http.Request) {
	if s.google == nil {
		s.writeGoogleError(w, r, google.ErrOAuthNotConfigured)
		return
	}
	var req selectPropertyRequest
	if details, err := decodeAndValidate(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", err.Error(), details...)
		return
	}
	if err := s.google.SelectGSCProperty(r.Context(), req.SiteID, req.PropertyURI); err != nil {
		s.writeGoogleError(w, r, err)
		return
	}
	user, _ := auth.UserFromContext(r.Context())
	_ = s.store.InsertActivityLog(r.Context(), &user.ID, &req.SiteID, "gsc.property.select", "gsc_property", req.PropertyURI, clientIP(r), "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "property_uri": req.PropertyURI})
}

func (s *Server) handleGSCSync(w http.ResponseWriter, r *http.Request) {
	if s.google == nil {
		s.writeGoogleError(w, r, google.ErrOAuthNotConfigured)
		return
	}
	var req siteActionRequest
	if details, err := decodeAndValidate(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", err.Error(), details...)
		return
	}
	res, err := s.google.SyncGSCIncremental(r.Context(), req.SiteID)
	if err != nil {
		s.writeGoogleError(w, r, err)
		return
	}
	user, _ := auth.UserFromContext(r.Context())
	_ = s.store.InsertActivityLog(r.Context(), &user.ID, &req.SiteID, "gsc.sync", "site", strconv.FormatUint(req.SiteID, 10), clientIP(r), "")
	writeJSON(w, http.StatusOK, map[string]any{"sync": res})
}

func (s *Server) handleGSCAnalytics(w http.ResponseWriter, r *http.Request) {
	siteID, err := s.resolveTargetSiteID(r)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"site_id": 0,
			"days":    28,
			"report":  nil,
		})
		return
	}
	days := parseBoundedInt(r.URL.Query().Get("days"), 28, 1, 180)
	limit := parseBoundedInt(r.URL.Query().Get("limit"), 50, 1, 200)

	endDate := time.Now().UTC().Truncate(24 * time.Hour)
	startDate := endDate.AddDate(0, 0, -days)

	report, err := s.store.QueryGSCAnalytics(r.Context(), siteID, startDate, endDate, limit)
	if err != nil {
		s.log.Error("query gsc analytics failed", "error", err)
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to load Search Console analytics")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"site_id":    siteID,
		"days":       days,
		"start_date": startDate.Format("2006-01-02"),
		"end_date":   endDate.Format("2006-01-02"),
		"report":     report,
	})
}

func (s *Server) handleGSCSitemaps(w http.ResponseWriter, r *http.Request) {
	siteID, err := s.resolveTargetSiteID(r)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"sitemaps": []any{}})
		return
	}
	items, err := s.store.ListGSCSitemaps(r.Context(), siteID)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to load sitemaps")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sitemaps": items})
}

func (s *Server) handleGSCSubmitSitemap(w http.ResponseWriter, r *http.Request) {
	if s.google == nil {
		s.writeGoogleError(w, r, google.ErrOAuthNotConfigured)
		return
	}
	var req submitSitemapRequest
	if details, err := decodeAndValidate(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", err.Error(), details...)
		return
	}
	if err := s.google.SubmitSitemap(r.Context(), req.SiteID, req.FeedPath); err != nil {
		s.writeGoogleError(w, r, err)
		return
	}
	user, _ := auth.UserFromContext(r.Context())
	_ = s.store.InsertActivityLog(r.Context(), &user.ID, &req.SiteID, "gsc.sitemap.submit", "sitemap", req.FeedPath, clientIP(r), "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleGSCInspections(w http.ResponseWriter, r *http.Request) {
	siteID, err := s.resolveTargetSiteID(r)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"inspections": []any{}})
		return
	}
	items, err := s.store.ListGSCURLInspections(r.Context(), siteID, 50)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to load URL inspections")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"inspections": items})
}

func (s *Server) handleGSCInspectURL(w http.ResponseWriter, r *http.Request) {
	if s.google == nil {
		s.writeGoogleError(w, r, google.ErrOAuthNotConfigured)
		return
	}
	var req inspectURLRequest
	if details, err := decodeAndValidate(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", err.Error(), details...)
		return
	}
	rec, err := s.google.InspectURL(r.Context(), req.SiteID, req.URL)
	if err != nil {
		s.writeGoogleError(w, r, err)
		return
	}
	user, _ := auth.UserFromContext(r.Context())
	_ = s.store.InsertActivityLog(r.Context(), &user.ID, &req.SiteID, "gsc.url.inspect", "url", req.URL, clientIP(r), "")
	writeJSON(w, http.StatusOK, map[string]any{"inspection": rec})
}

func parseBoundedInt(raw string, def, minVal, maxVal int) int {
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < minVal || n > maxVal {
		return def
	}
	return n
}
