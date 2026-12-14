package api

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/auth"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
)

type runAuditRequest struct {
	SiteID     uint64  `json:"site_id" validate:"required,min=1"`
	CrawlRunID *uint64 `json:"crawl_run_id" validate:"omitempty,min=1"`
}

type updateFindingStatusRequest struct {
	Status string `json:"status" validate:"required,oneof=open resolved ignored"`
}

func (s *Server) handleRunSEOAudit(w http.ResponseWriter, r *http.Request) {
	var req runAuditRequest
	if details, err := decodeAndValidate(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", err.Error(), details...)
		return
	}

	var audit db.SEOAuditRunRecord
	var err error
	if req.CrawlRunID != nil {
		audit, err = s.auditor.AuditCrawlRun(r.Context(), req.SiteID, *req.CrawlRunID)
	} else {
		audit, err = s.auditor.AuditLatestCrawl(r.Context(), req.SiteID)
	}
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, r, http.StatusPreconditionFailed, "no_completed_crawl", "Run a completed crawl before launching a technical SEO audit")
			return
		}
		writeError(w, r, http.StatusBadRequest, "audit_failed", err.Error())
		return
	}

	if _, err := s.intel.RefreshSiteOpportunities(r.Context(), req.SiteID); err != nil {
		s.log.Warn("intelligence refresh after manual seo audit failed", "site_id", req.SiteID, "error", err)
	}
	user, _ := auth.UserFromContext(r.Context())
	_ = s.store.InsertActivityLog(r.Context(), &user.ID, &req.SiteID, "seo.audit.run", "seo_audit_run", strconv.FormatUint(audit.ID, 10), clientIP(r), "")
	writeJSON(w, http.StatusOK, map[string]any{"audit": audit})
}

func (s *Server) handleGetLatestAudit(w http.ResponseWriter, r *http.Request) {
	siteID, err := s.resolveTargetSiteID(r)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"audit": nil, "rules": []any{}})
		return
	}
	audit, err := s.store.GetLatestSEOAuditRun(r.Context(), siteID)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeJSON(w, http.StatusOK, map[string]any{"site_id": siteID, "audit": nil, "rules": []any{}})
			return
		}
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to load latest audit")
		return
	}
	rules, _ := s.store.ListSEORuleResults(r.Context(), audit.ID)
	writeJSON(w, http.StatusOK, map[string]any{"site_id": siteID, "audit": audit, "rules": rules})
}

func (s *Server) handleCompareAudits(w http.ResponseWriter, r *http.Request) {
	siteID, err := s.resolveTargetSiteID(r)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"comparison": nil})
		return
	}
	comp, err := s.auditor.CompareLatestAudits(r.Context(), siteID)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to compare audit history")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"site_id": siteID, "comparison": comp})
}

func (s *Server) handleListSEOFindings(w http.ResponseWriter, r *http.Request) {
	siteID, err := s.resolveTargetSiteID(r)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"findings": []any{}, "total": 0})
		return
	}
	q := r.URL.Query()
	limit := parseBoundedInt(q.Get("limit"), 50, 1, 200)
	offset := parseBoundedInt(q.Get("offset"), 0, 0, 20000)

	findings, total, err := s.store.ListSEOFindings(r.Context(), db.SEOFindingFilter{
		SiteID:    siteID,
		Severity:  q.Get("severity"),
		Category:  q.Get("category"),
		Status:    q.Get("status"),
		Lifecycle: q.Get("lifecycle"),
		URLSearch: q.Get("url"),
		Limit:     limit,
		Offset:    offset,
	})
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to load technical SEO findings")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"site_id":  siteID,
		"findings": findings,
		"total":    total,
		"limit":    limit,
		"offset":   offset,
	})
}

func (s *Server) handleGetSEOFinding(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUint64Param(r, "id")
	if !ok {
		writeError(w, r, http.StatusBadRequest, "invalid_id", "Finding ID must be a positive integer")
		return
	}
	finding, err := s.store.GetSEOFindingByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, r, http.StatusNotFound, "not_found", "Finding not found")
			return
		}
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to load finding")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"finding": finding})
}

func (s *Server) handleUpdateSEOFinding(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUint64Param(r, "id")
	if !ok {
		writeError(w, r, http.StatusBadRequest, "invalid_id", "Finding ID must be a positive integer")
		return
	}
	var req updateFindingStatusRequest
	if details, err := decodeAndValidate(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", err.Error(), details...)
		return
	}
	finding, err := s.store.GetSEOFindingByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, r, http.StatusNotFound, "not_found", "Finding not found")
			return
		}
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to load finding")
		return
	}
	if err := s.store.UpdateSEOFindingStatus(r.Context(), id, req.Status); err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to update finding")
		return
	}
	user, _ := auth.UserFromContext(r.Context())
	_ = s.store.InsertActivityLog(r.Context(), &user.ID, &finding.SiteID, "seo.finding.update", "seo_issue", strconv.FormatUint(id, 10), clientIP(r), "")
	finding.Status = req.Status
	writeJSON(w, http.StatusOK, map[string]any{"finding": finding})
}

func (s *Server) handleHealthSummary(w http.ResponseWriter, r *http.Request) {
	siteID, err := s.resolveTargetSiteID(r)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"health": nil})
		return
	}
	summary, err := s.intel.GetWebsiteHealth(r.Context(), siteID)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to load website health summary")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"site_id": siteID, "health": summary, "psi_api_configured": s.pagespeed.IsConfigured()})
}
