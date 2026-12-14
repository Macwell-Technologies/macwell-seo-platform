package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/auth"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
	"github.com/go-chi/chi/v5"
)

type generateBriefRequest struct {
	SiteID          uint64  `json:"site_id" validate:"required,min=1"`
	ServicePillarID *uint64 `json:"service_pillar_id"`
	Title           string  `json:"title" validate:"required,min=4,max=240"`
	TargetSlug      string  `json:"target_slug" validate:"max=240"`
	SearchIntent    string  `json:"search_intent" validate:"omitempty,oneof=informational commercial transactional local"`
	PrimaryKeyword  string  `json:"primary_keyword" validate:"max=200"`
}

type updateBriefRequest struct {
	Status string `json:"status" validate:"required,oneof=draft approved scheduled published archived"`
}

type createCalendarRequest struct {
	SiteID        uint64  `json:"site_id" validate:"required,min=1"`
	BriefID       *uint64 `json:"brief_id"`
	Title         string  `json:"title" validate:"required,min=4,max=240"`
	TargetURL     string  `json:"target_url" validate:"max=500"`
	ScheduledDate string  `json:"scheduled_date" validate:"max=32"`
	Status        string  `json:"status" validate:"omitempty,oneof=planned in_progress review published paused"`
}

type updateCalendarRequest struct {
	Status        string `json:"status" validate:"required,oneof=planned in_progress review published paused"`
	ScheduledDate string `json:"scheduled_date" validate:"max=32"`
}

type updateInternalLinkRequest struct {
	Status    string `json:"status" validate:"required,oneof=suggested accepted applied dismissed"`
	QueueTask bool   `json:"queue_task"`
}

type createBacklinkRequest struct {
	SiteID         uint64 `json:"site_id" validate:"required,min=1"`
	Domain         string `json:"domain" validate:"required,min=3,max=240"`
	OpportunityURL string `json:"opportunity_url" validate:"max=1024"`
	Category       string `json:"category" validate:"required,oneof=directory publication partnership client_attribution community"`
	ContactEmail   string `json:"contact_email" validate:"omitempty,email,max=240"`
	DraftSubject   string `json:"draft_subject" validate:"max=240"`
	DraftBody      string `json:"draft_body" validate:"max=5000"`
	Notes          string `json:"notes" validate:"max=2000"`
}

type updateBacklinkRequest struct {
	OutreachStatus string `json:"outreach_status" validate:"required,oneof=identified drafted contacted approved live declined"`
	DraftSubject   string `json:"draft_subject" validate:"max=240"`
	DraftBody      string `json:"draft_body" validate:"max=5000"`
	Notes          string `json:"notes" validate:"max=2000"`
}

type generateReportRequest struct {
	SiteID     uint64 `json:"site_id" validate:"required,min=1"`
	PeriodType string `json:"period_type" validate:"required,oneof=weekly monthly"`
}

func (s *Server) handleListContentBriefs(w http.ResponseWriter, r *http.Request) {
	siteID, err := s.resolveTargetSiteID(r)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"briefs": []any{}, "service_pillars": []any{}, "crawled_pages": []any{}})
		return
	}
	briefs, err := s.store.ListContentBriefs(r.Context(), siteID, 50)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to load content briefs")
		return
	}
	pillars, _ := s.store.ListServicePillars(r.Context())
	pages := []db.CrawledPageRecord{}
	if run, cErr := s.store.GetLatestCompletedCrawlRun(r.Context(), siteID); cErr == nil {
		pages, _, _ = s.store.ListCrawledPages(r.Context(), run.ID, "", "", 40, 0)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"site_id":         siteID,
		"briefs":          briefs,
		"service_pillars": pillars,
		"crawled_pages":   pages,
	})
}

func (s *Server) handleGenerateContentBrief(w http.ResponseWriter, r *http.Request) {
	var req generateBriefRequest
	if details, err := decodeAndValidate(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", err.Error(), details...)
		return
	}
	site, err := s.store.GetSiteByID(r.Context(), req.SiteID)
	if err != nil {
		writeError(w, r, http.StatusNotFound, "site_not_found", "Site not found")
		return
	}

	intent := req.SearchIntent
	if intent == "" {
		intent = "commercial"
	}
	slug := strings.TrimSpace(req.TargetSlug)
	if slug == "" {
		slug = "/services/" + strings.ToLower(strings.ReplaceAll(strings.TrimSpace(req.Title), " ", "-"))
	}
	if !strings.HasPrefix(slug, "/") {
		slug = "/" + slug
	}

	pillarName := "Custom Software & Digital Product Engineering"
	if req.ServicePillarID != nil {
		if pillars, pErr := s.store.ListServicePillars(r.Context()); pErr == nil {
			for _, p := range pillars {
				if p.ID == *req.ServicePillarID {
					pillarName = p.Name
					if strings.TrimSpace(req.TargetSlug) == "" && p.TargetPath != "" {
						slug = p.TargetPath
					}
					break
				}
			}
		}
	}

	outline := []string{
		fmt.Sprintf("Overview: How Macwell Technologies delivers %s", pillarName),
		"Business challenges solved & measurable engineering approach (no unverified claims)",
		"Architecture, technology stack, security & maintainability standards",
		"Delivery workflow from discovery to production deployment & long-term support",
		"Frequently asked questions from B2B founders and technical buyers",
	}
	faqs := []string{
		fmt.Sprintf("How does Macwell Technologies scope and architect %s projects?", req.PrimaryKeyword),
		"How do you handle maintenance, security updates, and source code ownership?",
		"Can Macwell integrate new software with existing ERP, CRM, or payment workflows?",
	}
	generatedBy := "rules"

	if s.agent != nil && s.agent.LLM != nil && s.agent.LLM.IsConfigured() {
		prompt := fmt.Sprintf(
			"Draft an accurate B2B SEO content brief outline and 3 factual FAQ questions for Macwell Technologies (%s). Pillar: %s. Title: %s. Primary keyword: %s. Intent: %s. Target slug: %s. NEVER invent statistics, client names, or awards. Respond with valid JSON: {\"outline\":[\"...\"],\"faqs\":[\"...\"]}.",
			site.Domain, pillarName, req.Title, req.PrimaryKeyword, intent, slug,
		)
		if res, lErr := s.agent.LLM.AnalyzeUntrustedSEOData(r.Context(), &site.ID, "content_brief", prompt, req.Title); lErr == nil {
			var parsed struct {
				Outline []string `json:"outline"`
				FAQs    []string `json:"faqs"`
			}
			clean := strings.TrimSpace(res.Content)
			clean = strings.TrimPrefix(clean, "```json")
			clean = strings.TrimPrefix(clean, "```")
			clean = strings.TrimSuffix(clean, "```")
			if json.Unmarshal([]byte(strings.TrimSpace(clean)), &parsed) == nil && len(parsed.Outline) >= 3 {
				outline = parsed.Outline
				if len(parsed.FAQs) >= 2 {
					faqs = parsed.FAQs
				}
				generatedBy = "litellm"
			}
		}
	}

	outBytes, _ := json.Marshal(outline)
	faqBytes, _ := json.Marshal(faqs)
	user, _ := auth.UserFromContext(r.Context())

	created, err := s.store.CreateContentBrief(r.Context(), db.ContentBriefInput{
		SiteID:             site.ID,
		ServicePillarID:    req.ServicePillarID,
		Title:              strings.TrimSpace(req.Title),
		TargetSlug:         slug,
		SearchIntent:       intent,
		PrimaryKeyword:     strings.TrimSpace(req.PrimaryKeyword),
		OutlineJSON:        string(outBytes),
		FAQSuggestionsJSON: string(faqBytes),
		GeneratedBy:        generatedBy,
		Status:             "draft",
		CreatedBy:          &user.ID,
	})
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to save content brief")
		return
	}
	_ = s.store.InsertActivityLog(r.Context(), &user.ID, &site.ID, "content.brief.generate", "content_brief", strconv.FormatUint(created.ID, 10), clientIP(r), "")
	writeJSON(w, http.StatusCreated, map[string]any{"brief": created})
}

func (s *Server) handleUpdateContentBrief(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseUint(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id == 0 {
		writeError(w, r, http.StatusBadRequest, "invalid_id", "Invalid brief id")
		return
	}
	var req updateBriefRequest
	if details, err := decodeAndValidate(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", err.Error(), details...)
		return
	}
	updated, err := s.store.UpdateContentBriefStatus(r.Context(), id, req.Status)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, r, http.StatusNotFound, "not_found", "Content brief not found")
			return
		}
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to update content brief")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"brief": updated})
}

func (s *Server) handleListContentCalendar(w http.ResponseWriter, r *http.Request) {
	siteID, err := s.resolveTargetSiteID(r)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"items": []any{}, "briefs": []any{}})
		return
	}
	items, err := s.store.ListContentCalendarItems(r.Context(), siteID, 60)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to load content calendar")
		return
	}
	briefs, _ := s.store.ListContentBriefs(r.Context(), siteID, 50)
	writeJSON(w, http.StatusOK, map[string]any{"site_id": siteID, "items": items, "briefs": briefs})
}

func (s *Server) handleCreateContentCalendarItem(w http.ResponseWriter, r *http.Request) {
	var req createCalendarRequest
	if details, err := decodeAndValidate(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", err.Error(), details...)
		return
	}
	var sched *time.Time
	if strings.TrimSpace(req.ScheduledDate) != "" {
		t, pErr := time.Parse("2006-01-02", strings.TrimSpace(req.ScheduledDate))
		if pErr != nil {
			writeError(w, r, http.StatusBadRequest, "validation_error", "scheduled_date must use YYYY-MM-DD format")
			return
		}
		sched = &t
	}
	user, _ := auth.UserFromContext(r.Context())
	created, err := s.store.CreateContentCalendarItem(r.Context(), db.ContentCalendarItemInput{
		SiteID:         req.SiteID,
		BriefID:        req.BriefID,
		Title:          strings.TrimSpace(req.Title),
		TargetURL:      strings.TrimSpace(req.TargetURL),
		ScheduledDate:  sched,
		Status:         req.Status,
		AssignedUserID: &user.ID,
	})
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to create calendar item")
		return
	}
	_ = s.store.InsertActivityLog(r.Context(), &user.ID, &req.SiteID, "content.calendar.create", "content_calendar_item", strconv.FormatUint(created.ID, 10), clientIP(r), "")
	writeJSON(w, http.StatusCreated, map[string]any{"item": created})
}

func (s *Server) handleUpdateContentCalendarItem(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseUint(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id == 0 {
		writeError(w, r, http.StatusBadRequest, "invalid_id", "Invalid calendar item id")
		return
	}
	var req updateCalendarRequest
	if details, err := decodeAndValidate(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", err.Error(), details...)
		return
	}
	var sched *time.Time
	if strings.TrimSpace(req.ScheduledDate) != "" {
		t, pErr := time.Parse("2006-01-02", strings.TrimSpace(req.ScheduledDate))
		if pErr != nil {
			writeError(w, r, http.StatusBadRequest, "validation_error", "scheduled_date must use YYYY-MM-DD format")
			return
		}
		sched = &t
	}
	updated, err := s.store.UpdateContentCalendarItem(r.Context(), id, req.Status, sched)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, r, http.StatusNotFound, "not_found", "Calendar item not found")
			return
		}
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to update calendar item")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"item": updated})
}

func (s *Server) handleListInternalLinks(w http.ResponseWriter, r *http.Request) {
	siteID, err := s.resolveTargetSiteID(r)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"suggestions": []any{}, "broken_links": []any{}, "orphan_pages": []any{}})
		return
	}
	suggestions, err := s.store.ListInternalLinkSuggestions(r.Context(), siteID, 100)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to load internal link suggestions")
		return
	}
	brokenLinks := []db.CrawlLinkRecord{}
	orphanPages := []db.CrawledPageRecord{}
	if run, cErr := s.store.GetLatestCompletedCrawlRun(r.Context(), siteID); cErr == nil {
		if links, lErr := s.store.ListCrawlLinksForRun(r.Context(), run.ID); lErr == nil {
			for _, l := range links {
				if l.IsInternal && l.TargetStatusCode != nil && *l.TargetStatusCode >= 400 {
					brokenLinks = append(brokenLinks, l)
				}
			}
		}
		if pages, pErr := s.store.ListAllCrawledPagesForRun(r.Context(), run.ID); pErr == nil {
			for _, p := range pages {
				if p.StatusCode == 200 && p.InboundInternalLinks == 0 && !isRootPath(p.URL) {
					orphanPages = append(orphanPages, p)
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"site_id":      siteID,
		"suggestions":  suggestions,
		"broken_links": brokenLinks,
		"orphan_pages": orphanPages,
	})
}

func (s *Server) handleAnalyzeInternalLinks(w http.ResponseWriter, r *http.Request) {
	var req siteActionRequest
	if details, err := decodeAndValidate(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", err.Error(), details...)
		return
	}
	site, err := s.store.GetSiteByID(r.Context(), req.SiteID)
	if err != nil {
		writeError(w, r, http.StatusNotFound, "site_not_found", "Site not found")
		return
	}
	run, err := s.store.GetLatestCompletedCrawlRun(r.Context(), site.ID)
	if err != nil {
		writeError(w, r, http.StatusPreconditionFailed, "no_crawl", "Run a Technical SEO Crawl first so internal links can be analyzed from real pages")
		return
	}
	pages, err := s.store.ListAllCrawledPagesForRun(r.Context(), run.ID)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to read crawled pages")
		return
	}
	pillars, _ := s.store.ListServicePillars(r.Context())

	sourceCandidate := strings.TrimRight(site.BaseURL, "/") + "/"
	for _, p := range pages {
		if p.StatusCode == 200 && (isRootPath(p.URL) || strings.Contains(p.URL, "/services")) {
			sourceCandidate = p.URL
			if isRootPath(p.URL) {
				break
			}
		}
	}

	suggestions := []db.InternalLinkSuggestionInput{}
	for _, p := range pages {
		if p.StatusCode != 200 || isRootPath(p.URL) || p.URL == sourceCandidate || !isContentPageURL(p.URL) {
			continue
		}
		if p.InboundInternalLinks <= 1 || strings.Contains(p.URL, "/services/") || strings.Contains(p.URL, "/blog/") {
			anchor := cleanAnchorFromPage(p, pillars)
			score := 0.72
			rationale := "Page has strong topical relevance and low inbound internal link count (" + strconv.FormatUint(uint64(p.InboundInternalLinks), 10) + ")."
			if p.InboundInternalLinks == 0 {
				score = 0.92
				rationale = "Orphaned URL detected during crawl with zero inbound internal links."
			}
			suggestions = append(suggestions, db.InternalLinkSuggestionInput{
				SourceURL:       sourceCandidate,
				TargetURL:       p.URL,
				SuggestedAnchor: anchor,
				RelevanceScore:  score,
				Rationale:       rationale,
			})
		}
	}
	inserted, err := s.store.SaveInternalLinkSuggestions(r.Context(), site.ID, suggestions)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to persist internal link suggestions")
		return
	}
	user, _ := auth.UserFromContext(r.Context())
	_ = s.store.InsertActivityLog(r.Context(), &user.ID, &site.ID, "internal_links.analyze", "site", strconv.FormatUint(site.ID, 10), clientIP(r), "")
	writeJSON(w, http.StatusOK, map[string]any{"suggestions_created": inserted, "pages_scanned": len(pages)})
}

func (s *Server) handleUpdateInternalLink(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseUint(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id == 0 {
		writeError(w, r, http.StatusBadRequest, "invalid_id", "Invalid internal link id")
		return
	}
	var req updateInternalLinkRequest
	if details, err := decodeAndValidate(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", err.Error(), details...)
		return
	}
	updated, err := s.store.UpdateInternalLinkSuggestionStatus(r.Context(), id, req.Status)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, r, http.StatusNotFound, "not_found", "Internal link suggestion not found")
			return
		}
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to update internal link suggestion")
		return
	}
	if req.QueueTask && req.Status == "accepted" && s.agent != nil {
		user, _ := auth.UserFromContext(r.Context())
		urlsJSON, _ := json.Marshal([]string{updated.SourceURL, updated.TargetURL})
		_, _, _ = s.store.EnqueueAgentTask(r.Context(), db.AgentTaskInput{
			SiteID:           updated.SiteID,
			IdempotencyKey:   fmt.Sprintf("internal_link_%d", updated.ID),
			SourceType:       "internal_link_suggestion",
			SourceRefID:      &updated.ID,
			ActionCategory:   "internal_link",
			RiskLevel:        "low",
			Title:            fmt.Sprintf("Add contextual link: %s", updated.SuggestedAnchor),
			Description:      fmt.Sprintf("Link from %s to %s using anchor '%s'", updated.SourceURL, updated.TargetURL, updated.SuggestedAnchor),
			Evidence:         updated.Rationale,
			AffectedURLsJSON: string(urlsJSON),
			RollbackPlan:     "Revert the isolated GitHub PR diff.",
			Status:           "queued",
			MaxAttempts:      3,
			CreatedBy:        &user.ID,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"suggestion": updated})
}

func (s *Server) handleListBacklinks(w http.ResponseWriter, r *http.Request) {
	siteID, err := s.resolveTargetSiteID(r)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"opportunities": []any{}, "records": []any{}})
		return
	}
	opps, err := s.store.ListBacklinkOpportunities(r.Context(), siteID, 50)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to load backlink opportunities")
		return
	}
	recs, _ := s.store.ListBacklinkRecords(r.Context(), siteID, 50)
	writeJSON(w, http.StatusOK, map[string]any{
		"site_id":       siteID,
		"opportunities": opps,
		"records":       recs,
	})
}

func (s *Server) handleDiscoverBacklinks(w http.ResponseWriter, r *http.Request) {
	var req siteActionRequest
	if details, err := decodeAndValidate(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", err.Error(), details...)
		return
	}
	site, err := s.store.GetSiteByID(r.Context(), req.SiteID)
	if err != nil {
		writeError(w, r, http.StatusNotFound, "site_not_found", "Site not found")
		return
	}

	seeds := []db.BacklinkOpportunityInput{
		{
			SiteID: site.ID, Domain: "clutch.co", OpportunityURL: "https://clutch.co/profile/macwell-technologies",
			Category: "directory", OutreachStatus: "identified",
			DraftSubject: "Macwell Technologies Profile & Verified Software Engineering Listing",
			DraftBody:    fmt.Sprintf("Verify and maintain %s company profile, custom software, web/mobile app, CRM, SaaS, and AI automation service categories cleanly on Clutch.", site.DisplayName),
			Notes:        "High-trust B2B software directory — keep business info strictly accurate.",
		},
		{
			SiteID: site.ID, Domain: "goodfirms.co", OpportunityURL: "https://www.goodfirms.co",
			Category: "directory", OutreachStatus: "drafted",
			DraftSubject: "Company Verification: Macwell Technologies (Amreli, Gujarat, India)",
			DraftBody:    "Submit factual company overview and link to official custom software, SaaS, and CRM service pages.",
			Notes:        "Reputable IT services directory with manual editorial review.",
		},
		{
			SiteID: site.ID, Domain: "linkedin.com", OpportunityURL: "https://www.linkedin.com/company/macwelltechnologies/",
			Category: "community", OutreachStatus: "identified",
			DraftSubject: "Publish Technical Engineering Articles & Product Updates",
			DraftBody:    "Publish original technical architecture breakdowns linking cleanly back to matching Macwell Technologies service pages.",
			Notes:        "Verified company social channel.",
		},
		{
			SiteID: site.ID, Domain: "github.com", OpportunityURL: "https://github.com/Macwell-Technologies",
			Category: "community", OutreachStatus: "live",
			DraftSubject: "Open-Source Technical Visibility",
			DraftBody:    "Maintain public README links back to https://macwelltechnologies.com across open-source engineering repositories.",
			Notes:        "Official GitHub Organization.",
		},
		{
			SiteID: site.ID, Domain: "dev.to", OpportunityURL: "https://dev.to",
			Category: "publication", OutreachStatus: "identified",
			DraftSubject: "Engineering Case Walkthroughs & Open-Source Deep Dives",
			DraftBody:    "Publish genuine technical tutorials authored by Macwell engineers (Go backends, Next.js SEO architecture, multi-tenant ERP design) with canonical reference links.",
			Notes:        "Developer publication — helpful original technical articles only; no spam links.",
		},
	}

	for _, seed := range seeds {
		_, _ = s.store.UpsertBacklinkOpportunity(r.Context(), seed)
	}
	user, _ := auth.UserFromContext(r.Context())
	_ = s.store.InsertActivityLog(r.Context(), &user.ID, &site.ID, "backlinks.discover", "site", strconv.FormatUint(site.ID, 10), clientIP(r), "")
	opps, _ := s.store.ListBacklinkOpportunities(r.Context(), site.ID, 50)
	writeJSON(w, http.StatusOK, map[string]any{"opportunities": opps})
}

func (s *Server) handleCreateBacklink(w http.ResponseWriter, r *http.Request) {
	var req createBacklinkRequest
	if details, err := decodeAndValidate(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", err.Error(), details...)
		return
	}
	created, err := s.store.UpsertBacklinkOpportunity(r.Context(), db.BacklinkOpportunityInput{
		SiteID:         req.SiteID,
		Domain:         strings.ToLower(strings.TrimSpace(req.Domain)),
		OpportunityURL: strings.TrimSpace(req.OpportunityURL),
		Category:       req.Category,
		ContactEmail:   strings.TrimSpace(req.ContactEmail),
		OutreachStatus: "identified",
		DraftSubject:   strings.TrimSpace(req.DraftSubject),
		DraftBody:      strings.TrimSpace(req.DraftBody),
		Notes:          strings.TrimSpace(req.Notes),
	})
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to save backlink opportunity")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"opportunity": created})
}

func (s *Server) handleUpdateBacklink(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseUint(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id == 0 {
		writeError(w, r, http.StatusBadRequest, "invalid_id", "Invalid backlink opportunity id")
		return
	}
	var req updateBacklinkRequest
	if details, err := decodeAndValidate(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", err.Error(), details...)
		return
	}
	updated, err := s.store.UpdateBacklinkOpportunity(r.Context(), id, req.OutreachStatus, req.DraftSubject, req.DraftBody, req.Notes)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, r, http.StatusNotFound, "not_found", "Backlink opportunity not found")
			return
		}
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to update backlink opportunity")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"opportunity": updated})
}

func (s *Server) handleListSEOReports(w http.ResponseWriter, r *http.Request) {
	siteID, err := s.resolveTargetSiteID(r)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"reports": []any{}})
		return
	}
	reports, err := s.store.ListSEOReports(r.Context(), siteID, 25)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to load SEO reports")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"site_id": siteID, "reports": reports})
}

func (s *Server) handleGenerateSEOReport(w http.ResponseWriter, r *http.Request) {
	var req generateReportRequest
	if details, err := decodeAndValidate(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", err.Error(), details...)
		return
	}
	site, err := s.store.GetSiteByID(r.Context(), req.SiteID)
	if err != nil {
		writeError(w, r, http.StatusNotFound, "site_not_found", "Site not found")
		return
	}
	end := time.Now().UTC()
	days := 30
	if req.PeriodType == "weekly" {
		days = 7
	}
	start := end.AddDate(0, 0, -days)

	ov, _ := s.store.GetOverviewMetrics(r.Context())
	gsc, _ := s.store.QueryGSCAnalytics(r.Context(), site.ID, start, end, 20)
	_, kwTotal, _ := s.store.ListKeywordOpportunities(r.Context(), db.KeywordOppFilter{SiteID: site.ID, Limit: 1})
	_, openIssuesTotal, _ := s.store.ListSEOFindings(r.Context(), db.SEOFindingFilter{SiteID: site.ID, Status: "open", Limit: 1})
	comps, _ := s.store.ListCompetitorSnapshots(r.Context(), site.ID, 25)
	changes, _ := s.store.ListGitHubChanges(r.Context(), site.ID, 25)
	briefs, _ := s.store.ListContentBriefs(r.Context(), site.ID, 25)
	latestCrawl, crawlErr := s.store.GetLatestCompletedCrawlRun(r.Context(), site.ID)

	payload := map[string]any{
		"generated_at":          end.Format(time.RFC3339),
		"site_domain":           site.Domain,
		"period_type":           req.PeriodType,
		"period_days":           days,
		"open_technical_issues": openIssuesTotal,
		"keyword_opportunities": kwTotal,
		"competitors_tracked":   len(comps),
		"content_briefs":        len(briefs),
		"github_changes_total":  len(changes),
		"gsc_clicks":            gsc.Totals.Clicks,
		"gsc_impressions":       gsc.Totals.Impressions,
		"gsc_avg_ctr":           gsc.Totals.CTR,
		"gsc_avg_position":      gsc.Totals.AvgPosition,
		"sites_count":           ov.SitesCount,
	}
	if crawlErr == nil {
		payload["latest_crawl_pages"] = latestCrawl.PagesCrawled
		payload["latest_crawl_issues"] = latestCrawl.IssuesFound
	}
	raw, _ := json.Marshal(payload)

	rec, err := s.store.CreateSEOReport(r.Context(), db.SEOReportInput{
		SiteID:      site.ID,
		PeriodType:  req.PeriodType,
		PeriodStart: start,
		PeriodEnd:   end,
		ReportJSON:  string(raw),
	})
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to save SEO report")
		return
	}
	user, _ := auth.UserFromContext(r.Context())
	_ = s.store.InsertActivityLog(r.Context(), &user.ID, &site.ID, "reports.generate", "seo_report", strconv.FormatUint(rec.ID, 10), clientIP(r), "")
	writeJSON(w, http.StatusCreated, map[string]any{"report": rec})
}

func isRootPath(rawURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return false
	}
	return u.Path == "" || u.Path == "/"
}

func isContentPageURL(rawURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return false
	}
	lower := strings.ToLower(u.Path)
	for _, prefix := range []string{"/brand/", "/icons/", "/_next/", "/static/", "/assets/"} {
		if strings.HasPrefix(lower, prefix) {
			return false
		}
	}
	for _, ext := range []string{".svg", ".png", ".jpg", ".jpeg", ".webp", ".gif", ".ico", ".css", ".js", ".json", ".xml", ".txt", ".pdf", ".woff", ".woff2"} {
		if strings.HasSuffix(lower, ext) {
			return false
		}
	}
	return true
}

func cleanAnchorFromPage(page db.CrawledPageRecord, pillars []db.ServicePillarRecord) string {
	for _, p := range pillars {
		if p.TargetPath != "" && strings.Contains(strings.ToLower(page.URL), strings.ToLower(p.TargetPath)) {
			return p.Name
		}
	}
	if strings.TrimSpace(page.H1Text) != "" && len(page.H1Text) <= 80 {
		return strings.TrimSpace(page.H1Text)
	}
	if strings.TrimSpace(page.Title) != "" {
		parts := strings.Split(page.Title, "|")
		t := strings.TrimSpace(parts[0])
		if len(t) > 80 {
			return t[:80]
		}
		return t
	}
	return "Explore Macwell Technologies Service"
}
