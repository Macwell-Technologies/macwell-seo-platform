package api

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/auth"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/crawler"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
)

type startCrawlRequest struct {
	SiteID           uint64 `json:"site_id" validate:"required,min=1"`
	MaxPages         uint32 `json:"max_pages" validate:"omitempty,min=1,max=1000"`
	MaxDepth         uint8  `json:"max_depth" validate:"omitempty,min=1,max=8"`
	DelayMS          uint32 `json:"delay_ms" validate:"omitempty,max=10000"`
	Concurrency      uint8  `json:"concurrency" validate:"omitempty,min=1,max=4"`
	RespectRobotsTxt *bool  `json:"respect_robots_txt"`
	Incremental      bool   `json:"incremental"`
	Sync             bool   `json:"sync"`
}

func (s *Server) handleStartCrawl(w http.ResponseWriter, r *http.Request) {
	var req startCrawlRequest
	if details, err := decodeAndValidate(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", err.Error(), details...)
		return
	}
	site, err := s.store.GetSiteByID(r.Context(), req.SiteID)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, r, http.StatusNotFound, "site_not_found", "Requested site does not exist")
			return
		}
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to load site")
		return
	}

	user, _ := auth.UserFromContext(r.Context())
	opts := crawler.CrawlOptions{
		MaxPages:         req.MaxPages,
		MaxDepth:         req.MaxDepth,
		DelayMS:          req.DelayMS,
		Concurrency:      req.Concurrency,
		RespectRobotsTxt: req.RespectRobotsTxt,
		Incremental:      req.Incremental,
		TriggerType:      "manual",
		CreatedBy:        &user.ID,
	}

	var run db.CrawlRunRecord
	if req.Sync {
		run, err = s.crawler.ExecuteCrawlSync(r.Context(), site, opts)
	} else {
		run, err = s.crawler.StartCrawlAsync(r.Context(), site, opts)
	}
	if err != nil {
		s.log.Error("failed to start crawl", "site_id", req.SiteID, "error", err)
		writeError(w, r, http.StatusInternalServerError, "crawl_start_failed", "Failed to start website crawl")
		return
	}

	_ = s.store.InsertActivityLog(r.Context(), &user.ID, &site.ID, "crawl.start", "crawl_run", strconv.FormatUint(run.ID, 10), clientIP(r), "")
	statusCode := http.StatusAccepted
	if req.Sync {
		statusCode = http.StatusOK
	}
	writeJSON(w, statusCode, map[string]any{"crawl": run})
}

func (s *Server) handleListCrawls(w http.ResponseWriter, r *http.Request) {
	siteID, err := s.resolveTargetSiteID(r)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"crawls": []any{}, "total": 0})
		return
	}
	limit := parseBoundedInt(r.URL.Query().Get("limit"), 20, 1, 100)
	offset := parseBoundedInt(r.URL.Query().Get("offset"), 0, 0, 10000)

	runs, total, err := s.store.ListCrawlRuns(r.Context(), siteID, limit, offset)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to load crawl history")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"site_id": siteID, "crawls": runs, "total": total, "limit": limit, "offset": offset})
}

func (s *Server) handleGetCrawl(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUint64Param(r, "id")
	if !ok {
		writeError(w, r, http.StatusBadRequest, "invalid_id", "Crawl ID must be a positive integer")
		return
	}
	run, err := s.store.GetCrawlRun(r.Context(), id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, r, http.StatusNotFound, "not_found", "Crawl run not found")
			return
		}
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to load crawl run")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"crawl": run})
}

func (s *Server) handleCancelCrawl(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUint64Param(r, "id")
	if !ok {
		writeError(w, r, http.StatusBadRequest, "invalid_id", "Crawl ID must be a positive integer")
		return
	}
	run, err := s.store.GetCrawlRun(r.Context(), id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, r, http.StatusNotFound, "not_found", "Crawl run not found")
			return
		}
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to load crawl run")
		return
	}
	if err := s.crawler.CancelCrawl(r.Context(), id); err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to cancel crawl")
		return
	}
	user, _ := auth.UserFromContext(r.Context())
	_ = s.store.InsertActivityLog(r.Context(), &user.ID, &run.SiteID, "crawl.cancel", "crawl_run", strconv.FormatUint(id, 10), clientIP(r), "")
	updated, _ := s.store.GetCrawlRun(r.Context(), id)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "crawl": updated})
}

func (s *Server) handleListCrawledPages(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUint64Param(r, "id")
	if !ok {
		writeError(w, r, http.StatusBadRequest, "invalid_id", "Crawl ID must be a positive integer")
		return
	}
	statusFilter := r.URL.Query().Get("status")
	search := r.URL.Query().Get("search")
	limit := parseBoundedInt(r.URL.Query().Get("limit"), 50, 1, 200)
	offset := parseBoundedInt(r.URL.Query().Get("offset"), 0, 0, 20000)

	pages, total, err := s.store.ListCrawledPages(r.Context(), id, statusFilter, search, limit, offset)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to list crawled pages")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"crawl_run_id": id, "pages": pages, "total": total, "limit": limit, "offset": offset})
}

func parseUint64Param(r *http.Request, name string) (uint64, bool) {
	raw := chi.URLParam(r, name)
	id, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || id == 0 {
		return 0, false
	}
	return id, true
}
