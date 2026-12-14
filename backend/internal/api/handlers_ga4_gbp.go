package api

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/auth"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/google"
)

func (s *Server) handleGA4ListProperties(w http.ResponseWriter, r *http.Request) {
	if s.google == nil {
		s.writeGoogleError(w, r, google.ErrOAuthNotConfigured)
		return
	}
	siteID, err := s.resolveTargetSiteID(r)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "invalid_site", err.Error())
		return
	}
	props, err := s.google.ListGA4Properties(r.Context(), siteID)
	if err != nil {
		s.writeGoogleError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"properties": props})
}

func (s *Server) handleGA4SelectProperty(w http.ResponseWriter, r *http.Request) {
	if s.google == nil {
		s.writeGoogleError(w, r, google.ErrOAuthNotConfigured)
		return
	}
	var req selectPropertyRequest
	if details, err := decodeAndValidate(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", err.Error(), details...)
		return
	}
	if err := s.google.SelectGA4Property(r.Context(), req.SiteID, req.PropertyURI); err != nil {
		s.writeGoogleError(w, r, err)
		return
	}
	user, _ := auth.UserFromContext(r.Context())
	_ = s.store.InsertActivityLog(r.Context(), &user.ID, &req.SiteID, "ga4.property.select", "ga4_property", req.PropertyURI, clientIP(r), "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "property_uri": req.PropertyURI})
}

func (s *Server) handleGA4Sync(w http.ResponseWriter, r *http.Request) {
	if s.google == nil {
		s.writeGoogleError(w, r, google.ErrOAuthNotConfigured)
		return
	}
	var req siteActionRequest
	if details, err := decodeAndValidate(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", err.Error(), details...)
		return
	}
	rowsCount, err := s.google.SyncGA4OrganicLandingPages(r.Context(), req.SiteID, 28)
	if err != nil {
		s.writeGoogleError(w, r, err)
		return
	}
	user, _ := auth.UserFromContext(r.Context())
	_ = s.store.InsertActivityLog(r.Context(), &user.ID, &req.SiteID, "ga4.sync", "site", req.SiteIDString(), clientIP(r), "")
	writeJSON(w, http.StatusOK, map[string]any{"rows_synced": rowsCount})
}

func (s *Server) handleGA4OrganicPages(w http.ResponseWriter, r *http.Request) {
	siteID, err := s.resolveTargetSiteID(r)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"pages": []any{}})
		return
	}
	days := parseBoundedInt(r.URL.Query().Get("days"), 28, 1, 90)
	endDate := time.Now().UTC().Truncate(24 * time.Hour)
	startDate := endDate.AddDate(0, 0, -days)

	pages, err := s.store.QueryGA4OrganicPages(r.Context(), siteID, startDate, endDate, 50)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to load GA4 landing pages")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"site_id":    siteID,
		"days":       days,
		"start_date": startDate.Format("2006-01-02"),
		"end_date":   endDate.Format("2006-01-02"),
		"pages":      pages,
	})
}

func (s *Server) handleGBPLocations(w http.ResponseWriter, r *http.Request) {
	siteID, err := s.resolveTargetSiteID(r)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"locations": []any{}})
		return
	}
	items, err := s.store.ListGBPLocations(r.Context(), siteID)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to load Business Profile locations")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"locations": items})
}

func (s *Server) handleGBPSync(w http.ResponseWriter, r *http.Request) {
	if s.google == nil {
		s.writeGoogleError(w, r, google.ErrOAuthNotConfigured)
		return
	}
	var req siteActionRequest
	if details, err := decodeAndValidate(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", err.Error(), details...)
		return
	}
	res, err := s.google.SyncGBPLocations(r.Context(), req.SiteID)
	if err != nil && !errors.Is(err, google.ErrPendingApproval) {
		s.writeGoogleError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"gbp": res})
}

func (r siteActionRequest) SiteIDString() string {
	return strconv.FormatUint(r.SiteID, 10)
}
