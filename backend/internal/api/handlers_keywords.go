package api

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/auth"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
)

type updateKeywordOppStatusRequest struct {
	Status string `json:"status" validate:"required,oneof=open in_progress completed dismissed"`
}

func (s *Server) handleAnalyzeKeywords(w http.ResponseWriter, r *http.Request) {
	var req siteActionRequest
	if details, err := decodeAndValidate(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", err.Error(), details...)
		return
	}
	if _, err := s.store.GetSiteByID(r.Context(), req.SiteID); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, r, http.StatusNotFound, "site_not_found", "Site not found")
			return
		}
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to look up site")
		return
	}

	summary, err := s.keywords.AnalyzeSite(r.Context(), req.SiteID)
	if err != nil {
		s.log.Error("keyword analysis failed", "site_id", req.SiteID, "error", err)
		writeError(w, r, http.StatusInternalServerError, "keyword_analysis_failed", "Failed to analyze keyword opportunities")
		return
	}
	if _, err := s.intel.RefreshSiteOpportunities(r.Context(), req.SiteID); err != nil {
		s.log.Warn("intelligence refresh after keyword analysis failed", "site_id", req.SiteID, "error", err)
	}

	user, _ := auth.UserFromContext(r.Context())
	_ = s.store.InsertActivityLog(r.Context(), &user.ID, &req.SiteID, "keywords.analyze", "site", strconv.FormatUint(req.SiteID, 10), clientIP(r), "")
	writeJSON(w, http.StatusOK, map[string]any{"summary": summary})
}

func (s *Server) handleKeywordSummary(w http.ResponseWriter, r *http.Request) {
	pillars, _ := s.store.ListServicePillars(r.Context())
	siteID, err := s.resolveTargetSiteID(r)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"site_id":       0,
			"pillars":       pillars,
			"opportunities": []any{},
			"by_type":       map[string]int{},
		})
		return
	}

	opps, total, err := s.store.ListKeywordOpportunities(r.Context(), db.KeywordOppFilter{
		SiteID: siteID,
		Limit:  200,
	})
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to load keyword summary")
		return
	}

	byType := map[string]int{}
	byPillar := map[string]int{}
	for _, o := range opps {
		byType[o.OpportunityType]++
		if o.ServicePillarName != "" {
			byPillar[o.ServicePillarName]++
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"site_id":   siteID,
		"total":     total,
		"pillars":   pillars,
		"by_type":   byType,
		"by_pillar": byPillar,
		"top_opps":  opps[:minIntAPI(len(opps), 15)],
	})
}

func (s *Server) handleListKeywordOpportunities(w http.ResponseWriter, r *http.Request) {
	siteID, err := s.resolveTargetSiteID(r)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"opportunities": []any{}, "total": 0})
		return
	}
	q := r.URL.Query()
	var pillarID uint64
	if rawP := q.Get("pillar_id"); rawP != "" {
		if parsed, pErr := strconv.ParseUint(rawP, 10, 64); pErr == nil {
			pillarID = parsed
		}
	}
	limit := parseBoundedInt(q.Get("limit"), 50, 1, 200)
	offset := parseBoundedInt(q.Get("offset"), 0, 0, 20000)

	opps, total, err := s.store.ListKeywordOpportunities(r.Context(), db.KeywordOppFilter{
		SiteID:          siteID,
		ServicePillarID: pillarID,
		OpportunityType: q.Get("type"),
		SearchIntent:    q.Get("intent"),
		Status:          q.Get("status"),
		QuerySearch:     q.Get("q"),
		Limit:           limit,
		Offset:          offset,
	})
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to list keyword opportunities")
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

func (s *Server) handleListKeywordAssociations(w http.ResponseWriter, r *http.Request) {
	siteID, err := s.resolveTargetSiteID(r)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"associations": []any{}})
		return
	}
	limit := parseBoundedInt(r.URL.Query().Get("limit"), 50, 1, 200)
	assocs, err := s.store.ListKeywordPageAssociations(r.Context(), siteID, r.URL.Query().Get("q"), limit)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to load keyword landing page associations")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"site_id": siteID, "associations": assocs})
}

func (s *Server) handleUpdateKeywordOpportunity(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUint64Param(r, "id")
	if !ok {
		writeError(w, r, http.StatusBadRequest, "invalid_id", "Opportunity ID must be a positive integer")
		return
	}
	var req updateKeywordOppStatusRequest
	if details, err := decodeAndValidate(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", err.Error(), details...)
		return
	}
	if err := s.store.UpdateKeywordOpportunityStatus(r.Context(), id, req.Status); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, r, http.StatusNotFound, "not_found", "Keyword opportunity not found")
			return
		}
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to update keyword opportunity")
		return
	}
	user, _ := auth.UserFromContext(r.Context())
	_ = s.store.InsertActivityLog(r.Context(), &user.ID, nil, "keywords.opportunity.update", "keyword_opportunity", strconv.FormatUint(id, 10), clientIP(r), "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id, "status": req.Status})
}

func minIntAPI(a, b int) int {
	if a < b {
		return a
	}
	return b
}
