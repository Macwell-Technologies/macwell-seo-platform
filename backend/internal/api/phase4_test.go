package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/crawler"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/crypto"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/intelligence"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/pagespeed"
)

type memQueueItem struct {
	rec    db.CrawlQueueRecord
	status string
	hash   string
}

var memPhase4Mu sync.Mutex

func (m *memoryStore) ensurePhase4Maps() {
	if m.crawlRuns == nil {
		m.crawlRuns = map[uint64]db.CrawlRunRecord{}
		m.crawlQueue = map[uint64][]memQueueItem{}
		m.crawlPages = map[uint64][]db.CrawledPageRecord{}
		m.crawlLinks = map[uint64][]db.CrawlLinkRecord{}
		m.crawlAssets = map[uint64][]db.CrawlAssetRecord{}
		m.crawlSD = map[uint64][]db.StructuredDataRecord{}
		m.seoIssues = map[string]db.SEOFindingRecord{}
		m.ruleResults = map[uint64][]db.SEORuleResultRecord{}
		m.seoOpps = map[string]db.SEOOpportunityRecord{}
		m.pillars = []db.ServicePillarRecord{
			{ID: 1, Slug: "crm-development", Name: "CRM Development", TargetPath: "/services/crm-development", IsCore: true},
			{ID: 2, Slug: "saas-development", Name: "SaaS Product Development", TargetPath: "/services/saas-development", IsCore: true},
		}
	}
}

func (m *memoryStore) CreateCrawlRun(ctx context.Context, in db.CrawlRunInput) (db.CrawlRunRecord, error) {
	memPhase4Mu.Lock()
	defer memPhase4Mu.Unlock()
	m.ensurePhase4Maps()
	m.seqCounter++
	rec := db.CrawlRunRecord{
		ID: m.seqCounter, SiteID: in.SiteID, TriggerType: in.TriggerType, Status: "queued",
		RobotsChecked: in.RobotsChecked, MaxPages: in.MaxPages, MaxDepth: in.MaxDepth,
		DelayMS: in.DelayMS, Concurrency: in.Concurrency, ConfigJSON: in.ConfigJSON, CreatedAt: time.Now().UTC(),
	}
	m.crawlRuns[rec.ID] = rec
	return rec, nil
}

func (m *memoryStore) GetCrawlRun(ctx context.Context, runID uint64) (db.CrawlRunRecord, error) {
	memPhase4Mu.Lock()
	defer memPhase4Mu.Unlock()
	m.ensurePhase4Maps()
	r, ok := m.crawlRuns[runID]
	if !ok {
		return db.CrawlRunRecord{}, db.ErrNotFound
	}
	return r, nil
}

func (m *memoryStore) ListCrawlRuns(ctx context.Context, siteID uint64, limit, offset int) ([]db.CrawlRunRecord, int64, error) {
	memPhase4Mu.Lock()
	defer memPhase4Mu.Unlock()
	m.ensurePhase4Maps()
	var out []db.CrawlRunRecord
	for _, r := range m.crawlRuns {
		if r.SiteID == siteID {
			out = append(out, r)
		}
	}
	return out, int64(len(out)), nil
}

func (m *memoryStore) GetLatestCompletedCrawlRun(ctx context.Context, siteID uint64) (db.CrawlRunRecord, error) {
	memPhase4Mu.Lock()
	defer memPhase4Mu.Unlock()
	m.ensurePhase4Maps()
	var best db.CrawlRunRecord
	for _, r := range m.crawlRuns {
		if r.SiteID == siteID && r.Status == "completed" && r.ID > best.ID {
			best = r
		}
	}
	if best.ID == 0 {
		return db.CrawlRunRecord{}, db.ErrNotFound
	}
	return best, nil
}

func (m *memoryStore) UpdateCrawlRunProgress(ctx context.Context, runID uint64, status string, pagesCrawled, urlsDiscovered, pagesFailed, sitemapURLs, issuesFound uint32, errMsg string, startedAt, finishedAt *time.Time) error {
	memPhase4Mu.Lock()
	defer memPhase4Mu.Unlock()
	m.ensurePhase4Maps()
	r := m.crawlRuns[runID]
	r.Status = status
	r.PagesCrawled = pagesCrawled
	r.URLsDiscovered = urlsDiscovered
	r.PagesFailed = pagesFailed
	r.SitemapURLsFound = sitemapURLs
	r.IssuesFound = issuesFound
	r.ErrorMessage = errMsg
	if startedAt != nil {
		r.StartedAt = startedAt
	}
	if finishedAt != nil {
		r.FinishedAt = finishedAt
	}
	m.crawlRuns[runID] = r
	return nil
}

func (m *memoryStore) UpdateCrawlRunConfig(ctx context.Context, runID uint64, configJSON string) error {
	memPhase4Mu.Lock()
	defer memPhase4Mu.Unlock()
	m.ensurePhase4Maps()
	r := m.crawlRuns[runID]
	r.ConfigJSON = configJSON
	m.crawlRuns[runID] = r
	return nil
}

func (m *memoryStore) RequestCancelCrawlRun(ctx context.Context, runID uint64) error {
	memPhase4Mu.Lock()
	defer memPhase4Mu.Unlock()
	m.ensurePhase4Maps()
	r := m.crawlRuns[runID]
	r.CancelRequested = true
	m.crawlRuns[runID] = r
	return nil
}

func (m *memoryStore) IsCrawlCancelRequested(ctx context.Context, runID uint64) (bool, error) {
	memPhase4Mu.Lock()
	defer memPhase4Mu.Unlock()
	m.ensurePhase4Maps()
	return m.crawlRuns[runID].CancelRequested, nil
}

func (m *memoryStore) ListInterruptedCrawlRuns(ctx context.Context) ([]db.CrawlRunRecord, error) {
	return nil, nil
}

func (m *memoryStore) EnqueueCrawlURLs(ctx context.Context, crawlRunID uint64, items []db.CrawlQueueItemInput) error {
	memPhase4Mu.Lock()
	defer memPhase4Mu.Unlock()
	m.ensurePhase4Maps()
	list := m.crawlQueue[crawlRunID]
	seen := map[string]bool{}
	for _, it := range list {
		seen[it.hash] = true
	}
	for _, item := range items {
		h := crypto.HashTokenSHA256(item.URL)
		if seen[h] {
			continue
		}
		seen[h] = true
		m.seqCounter++
		list = append(list, memQueueItem{
			rec:    db.CrawlQueueRecord{ID: m.seqCounter, CrawlRunID: crawlRunID, URL: item.URL, Depth: item.Depth, SourceType: item.SourceType},
			status: "pending",
			hash:   h,
		})
	}
	m.crawlQueue[crawlRunID] = list
	return nil
}

func (m *memoryStore) ClaimNextCrawlURLs(ctx context.Context, crawlRunID uint64, limit int) ([]db.CrawlQueueRecord, error) {
	memPhase4Mu.Lock()
	defer memPhase4Mu.Unlock()
	m.ensurePhase4Maps()
	var out []db.CrawlQueueRecord
	list := m.crawlQueue[crawlRunID]
	for i := range list {
		if list[i].status == "pending" {
			list[i].status = "processing"
			out = append(out, list[i].rec)
			if len(out) >= limit {
				break
			}
		}
	}
	m.crawlQueue[crawlRunID] = list
	return out, nil
}

func (m *memoryStore) MarkCrawlQueueURL(ctx context.Context, id uint64, status, errMsg string) error {
	memPhase4Mu.Lock()
	defer memPhase4Mu.Unlock()
	m.ensurePhase4Maps()
	for runID, list := range m.crawlQueue {
		for i := range list {
			if list[i].rec.ID == id {
				list[i].status = status
				m.crawlQueue[runID] = list
				return nil
			}
		}
	}
	return nil
}

func (m *memoryStore) UpsertCrawledPage(ctx context.Context, in db.CrawledPageInput) (uint64, error) {
	memPhase4Mu.Lock()
	defer memPhase4Mu.Unlock()
	m.ensurePhase4Maps()
	for i, existing := range m.crawlPages[in.CrawlRunID] {
		if existing.URL == in.URL {
			m.crawlPages[in.CrawlRunID][i].Title = in.Title
			return existing.ID, nil
		}
	}
	m.seqCounter++
	id := m.seqCounter
	m.crawlPages[in.CrawlRunID] = append(m.crawlPages[in.CrawlRunID], db.CrawledPageRecord{
		ID: id, CrawlRunID: in.CrawlRunID, SiteID: in.SiteID, RequestedURL: in.RequestedURL,
		URL: in.URL, FinalURL: in.FinalURL, Depth: in.Depth, StatusCode: in.StatusCode,
		RedirectHops: in.RedirectHops, ContentType: in.ContentType, Title: in.Title,
		MetaDescription: in.MetaDescription, CanonicalURL: in.CanonicalURL, MetaRobots: in.MetaRobots,
		H1Text: in.H1Text, H1Count: in.H1Count, H2Count: in.H2Count, WordCount: in.WordCount,
		ResponseBytes: in.ResponseBytes, TTFBMS: in.TTFBMS, InSitemap: in.InSitemap,
		OutboundInternalLinks: in.OutboundInternalLinks, ImagesTotal: in.ImagesTotal,
		ImagesMissingAlt: in.ImagesMissingAlt, ImagesMissingDimensions: in.ImagesMissingDimensions,
		HasViewport: in.HasViewport, IsIndexable: in.IsIndexable, ContentHash: in.ContentHash,
		HeadersMetaJSON: in.HeadersMetaJSON, CrawledAt: time.Now().UTC(),
	})
	return id, nil
}

func (m *memoryStore) ReplacePageLinksAndAssets(ctx context.Context, crawlRunID, pageID uint64, links []db.CrawlLinkInput, assets []db.CrawlAssetInput, sd []db.StructuredDataInput) error {
	memPhase4Mu.Lock()
	defer memPhase4Mu.Unlock()
	m.ensurePhase4Maps()
	for _, l := range links {
		m.crawlLinks[crawlRunID] = append(m.crawlLinks[crawlRunID], db.CrawlLinkRecord{
			CrawlRunID: crawlRunID, SourcePageID: pageID, TargetURL: l.TargetURL, TargetHash: crypto.HashTokenSHA256(l.TargetURL), IsInternal: l.IsInternal,
		})
	}
	for _, s := range sd {
		m.crawlSD[crawlRunID] = append(m.crawlSD[crawlRunID], db.StructuredDataRecord{
			CrawledPageID: pageID, SchemaType: s.SchemaType, IsValidJSON: s.IsValidJSON, ValidationErrorsJSON: s.ValidationErrorsJSON,
		})
	}
	return nil
}

func (m *memoryStore) UpdatePageInboundCounts(ctx context.Context, crawlRunID uint64) error {
	return nil
}

func (m *memoryStore) ListCrawledPages(ctx context.Context, crawlRunID uint64, statusFilter, search string, limit, offset int) ([]db.CrawledPageRecord, int64, error) {
	memPhase4Mu.Lock()
	defer memPhase4Mu.Unlock()
	m.ensurePhase4Maps()
	all := m.crawlPages[crawlRunID]
	return all, int64(len(all)), nil
}

func (m *memoryStore) ListAllCrawledPagesForRun(ctx context.Context, crawlRunID uint64) ([]db.CrawledPageRecord, error) {
	memPhase4Mu.Lock()
	defer memPhase4Mu.Unlock()
	m.ensurePhase4Maps()
	return m.crawlPages[crawlRunID], nil
}

func (m *memoryStore) ListCrawlLinksForRun(ctx context.Context, crawlRunID uint64) ([]db.CrawlLinkRecord, error) {
	memPhase4Mu.Lock()
	defer memPhase4Mu.Unlock()
	return m.crawlLinks[crawlRunID], nil
}

func (m *memoryStore) ListCrawlAssetsForRun(ctx context.Context, crawlRunID uint64) ([]db.CrawlAssetRecord, error) {
	return nil, nil
}

func (m *memoryStore) ListStructuredDataForRun(ctx context.Context, crawlRunID uint64) ([]db.StructuredDataRecord, error) {
	memPhase4Mu.Lock()
	defer memPhase4Mu.Unlock()
	return m.crawlSD[crawlRunID], nil
}

func (m *memoryStore) ListSEOIssuesForSite(ctx context.Context, siteID uint64) ([]db.SEOFindingRecord, error) {
	memPhase4Mu.Lock()
	defer memPhase4Mu.Unlock()
	m.ensurePhase4Maps()
	var out []db.SEOFindingRecord
	for _, iss := range m.seoIssues {
		if iss.SiteID == siteID {
			out = append(out, iss)
		}
	}
	return out, nil
}

func (m *memoryStore) ApplySEOAuditResults(ctx context.Context, in db.AuditSaveInput) (db.SEOAuditRunRecord, error) {
	memPhase4Mu.Lock()
	defer memPhase4Mu.Unlock()
	m.ensurePhase4Maps()
	for _, f := range in.Findings {
		m.seqCounter++
		id := m.seqCounter
		if old, ok := m.seoIssues[f.FindingKey]; ok {
			id = old.ID
		}
		m.seoIssues[f.FindingKey] = db.SEOFindingRecord{
			ID: id, CrawlRunID: in.CrawlRunID, SiteID: in.SiteID, FindingKey: f.FindingKey,
			RuleCode: f.RuleCode, Severity: f.Severity, Category: f.Category, Title: f.Title,
			AffectedURL: f.AffectedURL, Evidence: f.Evidence, Explanation: f.Explanation,
			Recommendation: f.Recommendation, Confidence: f.Confidence, MeasurementKind: f.MeasurementKind,
			Status: "open", LifecycleState: f.LifecycleState,
		}
	}
	rec := db.SEOAuditRunRecord{
		ID: uint64(len(m.auditRuns) + 1), SiteID: in.SiteID, CrawlRunID: in.CrawlRunID,
		HealthScore: in.HealthScore, PagesEvaluated: in.PagesEvaluated, FindingsTotal: uint32(len(in.Findings)),
		CreatedAt: time.Now().UTC(),
	}
	m.auditRuns = append(m.auditRuns, rec)
	return rec, nil
}

func (m *memoryStore) GetLatestSEOAuditRun(ctx context.Context, siteID uint64) (db.SEOAuditRunRecord, error) {
	memPhase4Mu.Lock()
	defer memPhase4Mu.Unlock()
	for i := len(m.auditRuns) - 1; i >= 0; i-- {
		if m.auditRuns[i].SiteID == siteID {
			return m.auditRuns[i], nil
		}
	}
	return db.SEOAuditRunRecord{}, db.ErrNotFound
}

func (m *memoryStore) ListRecentSEOAuditRuns(ctx context.Context, siteID uint64, limit int) ([]db.SEOAuditRunRecord, error) {
	memPhase4Mu.Lock()
	defer memPhase4Mu.Unlock()
	return m.auditRuns, nil
}

func (m *memoryStore) ListSEORuleResults(ctx context.Context, auditRunID uint64) ([]db.SEORuleResultRecord, error) {
	return m.ruleResults[auditRunID], nil
}

func (m *memoryStore) ListSEOFindings(ctx context.Context, filter db.SEOFindingFilter) ([]db.SEOFindingRecord, int64, error) {
	memPhase4Mu.Lock()
	defer memPhase4Mu.Unlock()
	var out []db.SEOFindingRecord
	for _, iss := range m.seoIssues {
		if iss.SiteID != filter.SiteID {
			continue
		}
		if filter.Severity != "" && iss.Severity != filter.Severity {
			continue
		}
		if filter.Status != "" && iss.Status != filter.Status {
			continue
		}
		out = append(out, iss)
	}
	return out, int64(len(out)), nil
}

func (m *memoryStore) GetSEOFindingByID(ctx context.Context, findingID uint64) (db.SEOFindingRecord, error) {
	memPhase4Mu.Lock()
	defer memPhase4Mu.Unlock()
	for _, iss := range m.seoIssues {
		if iss.ID == findingID {
			return iss, nil
		}
	}
	return db.SEOFindingRecord{}, db.ErrNotFound
}

func (m *memoryStore) UpdateSEOFindingStatus(ctx context.Context, findingID uint64, status string) error {
	memPhase4Mu.Lock()
	defer memPhase4Mu.Unlock()
	for k, iss := range m.seoIssues {
		if iss.ID == findingID {
			iss.Status = status
			m.seoIssues[k] = iss
			return nil
		}
	}
	return db.ErrNotFound
}

func (m *memoryStore) ListServicePillars(ctx context.Context) ([]db.ServicePillarRecord, error) {
	m.ensurePhase4Maps()
	return m.pillars, nil
}

func (m *memoryStore) QueryGSCQueryPageStats(ctx context.Context, siteID uint64, startDate, endDate time.Time) ([]db.GSCQueryPageStat, error) {
	var out []db.GSCQueryPageStat
	for _, r := range m.gscRows {
		out = append(out, db.GSCQueryPageStat{
			QueryText: r.QueryText, PageURL: r.PageURL, Clicks: uint64(r.Clicks), Impressions: uint64(r.Impressions), CTR: r.CTR, AvgPosition: r.Position,
		})
	}
	return out, nil
}

func (m *memoryStore) SaveKeywordIntelligence(ctx context.Context, siteID uint64, tracked []db.TrackedKeywordInput, opps []db.KeywordOpportunityInput, assocs []db.KeywordPageAssociationInput) error {
	m.kwOpps = nil
	for i, o := range opps {
		m.kwOpps = append(m.kwOpps, db.KeywordOpportunityRecord{
			ID: uint64(i + 1), SiteID: siteID, ServicePillarID: o.ServicePillarID, QueryText: o.QueryText,
			AssociatedPageURL: o.AssociatedPageURL, SearchIntent: o.SearchIntent, Clicks: o.Clicks,
			Impressions: o.Impressions, CTR: o.CTR, AvgPosition: o.AvgPosition, OpportunityType: o.OpportunityType,
			OpportunityScore: o.OpportunityScore, ScoreBreakdownJSON: o.ScoreBreakdownJSON, Confidence: o.Confidence,
			EstimatedEffort: o.EstimatedEffort, IsEstimate: o.IsEstimate, RecommendedAction: o.RecommendedAction,
			Evidence: o.Evidence, Status: "open",
		})
	}
	m.kwAssocs = nil
	for i, a := range assocs {
		m.kwAssocs = append(m.kwAssocs, db.KeywordPageAssociationRecord{
			ID: uint64(i + 1), SiteID: siteID, QueryText: a.QueryText, PageURL: a.PageURL,
			Clicks: a.Clicks, Impressions: a.Impressions, CTR: a.CTR, AvgPosition: a.AvgPosition,
			InTitle: a.InTitle, InH1: a.InH1, IsPrimaryTarget: a.IsPrimaryTarget, ImpressionShare: a.ImpressionShare,
		})
	}
	return nil
}

func (m *memoryStore) ListKeywordOpportunities(ctx context.Context, filter db.KeywordOppFilter) ([]db.KeywordOpportunityRecord, int64, error) {
	return m.kwOpps, int64(len(m.kwOpps)), nil
}

func (m *memoryStore) ListKeywordPageAssociations(ctx context.Context, siteID uint64, query string, limit int) ([]db.KeywordPageAssociationRecord, error) {
	return m.kwAssocs, nil
}

func (m *memoryStore) UpdateKeywordOpportunityStatus(ctx context.Context, id uint64, status string) error {
	for i := range m.kwOpps {
		if m.kwOpps[i].ID == id {
			m.kwOpps[i].Status = status
			return nil
		}
	}
	return db.ErrNotFound
}

func (m *memoryStore) GetLatestCachedPageSpeedAudit(ctx context.Context, siteID uint64, pageURL, strategy string, maxAge time.Duration) (db.PageSpeedAuditRecord, error) {
	for i := len(m.psiAudits) - 1; i >= 0; i-- {
		a := m.psiAudits[i]
		if a.SiteID == siteID && a.PageURL == pageURL && a.Strategy == strategy && a.Status == "completed" {
			return a, nil
		}
	}
	return db.PageSpeedAuditRecord{}, db.ErrNotFound
}

func (m *memoryStore) SavePageSpeedAudit(ctx context.Context, rec db.PageSpeedAuditRecord) (db.PageSpeedAuditRecord, error) {
	rec.ID = uint64(len(m.psiAudits) + 1)
	rec.AuditedAt = time.Now().UTC()
	m.psiAudits = append(m.psiAudits, rec)
	return rec, nil
}

func (m *memoryStore) ListPageSpeedAudits(ctx context.Context, siteID uint64, pageURL, strategy string, limit, offset int) ([]db.PageSpeedAuditRecord, int64, error) {
	return m.psiAudits, int64(len(m.psiAudits)), nil
}

func (m *memoryStore) SaveSEOOpportunities(ctx context.Context, siteID uint64, opps []db.SEOOpportunityInput) error {
	m.ensurePhase4Maps()
	for _, o := range opps {
		m.seqCounter++
		id := m.seqCounter
		if old, ok := m.seoOpps[o.OpportunityKey]; ok {
			id = old.ID
		}
		m.seoOpps[o.OpportunityKey] = db.SEOOpportunityRecord{
			ID: id, SiteID: siteID, OpportunityKey: o.OpportunityKey, Category: o.Category,
			Title: o.Title, Description: o.Description, Evidence: o.Evidence, AffectedPagesJSON: o.AffectedPagesJSON,
			ExpectedBenefit: o.ExpectedBenefit, Confidence: o.Confidence, PriorityLevel: o.PriorityLevel,
			PriorityScore: o.PriorityScore, ScoreInputsJSON: o.ScoreInputsJSON, EstimatedEffort: o.EstimatedEffort,
			MeasurementKind: o.MeasurementKind, RecommendedAction: o.RecommendedAction, Status: "open",
		}
	}
	return nil
}

func (m *memoryStore) ListSEOOpportunities(ctx context.Context, filter db.SEOOpportunityFilter) ([]db.SEOOpportunityRecord, int64, error) {
	var out []db.SEOOpportunityRecord
	for _, o := range m.seoOpps {
		if filter.Status == "" || o.Status == filter.Status {
			out = append(out, o)
		}
	}
	return out, int64(len(out)), nil
}

func (m *memoryStore) GetSEOOpportunityByID(ctx context.Context, id uint64) (db.SEOOpportunityRecord, error) {
	for _, o := range m.seoOpps {
		if o.ID == id {
			return o, nil
		}
	}
	return db.SEOOpportunityRecord{}, db.ErrNotFound
}

func (m *memoryStore) UpdateSEOOpportunityStatus(ctx context.Context, id uint64, status string) error {
	for k, o := range m.seoOpps {
		if o.ID == id {
			o.Status = status
			m.seoOpps[k] = o
			return nil
		}
	}
	return db.ErrNotFound
}

func (m *memoryStore) UpsertCompetitorSnapshot(ctx context.Context, rec db.CompetitorSnapshotRecord) (db.CompetitorSnapshotRecord, error) {
	rec.ID = uint64(len(m.competitors) + 1)
	m.competitors = append(m.competitors, rec)
	return rec, nil
}

func (m *memoryStore) ListCompetitorSnapshots(ctx context.Context, siteID uint64, limit int) ([]db.CompetitorSnapshotRecord, error) {
	return m.competitors, nil
}

func TestPhase4EndToEndAPIRBACCrawlAuditKeywordsPSIAndSSRF(t *testing.T) {
	// Mock site HTML server + Mock PSI v5 server
	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<html><head><title>Short</title></head><body><h1>Macwell</h1></body></html>`))
	}))
	defer targetSrv.Close()

	psiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Goog-Api-Key") == "" {
			t.Fatal("missing PSI API key header")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"lighthouseResult": map[string]any{
				"categories": map[string]any{"performance": map[string]any{"score": 0.65}},
				"audits":     map[string]any{"largest-contentful-paint": map[string]any{"numericValue": 2900.0}},
			},
		})
	}))
	defer psiSrv.Close()

	store := newMemoryStore()
	store.gscRows = []db.GSCDailyMetricInput{
		{QueryText: "crm software development", PageURL: targetSrv.URL + "/", Clicks: 2, Impressions: 220, CTR: 0.009, Position: 8.2},
	}

	cfg := testConfig()
	cfg.GooglePSIAPIKey = "test-psi-secret"
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	crawlSvc := crawler.NewService(store, log).WithPolicyOverrideForTest(func(hosts []string) crawler.SecurityPolicy {
		return crawler.NewSitePolicy(hosts).EnableTestLoopbackTransport()
	})
	psiSvc := pagespeed.NewService(cfg, store, log).WithEndpoint(psiSrv.URL)
	intelSvc := intelligence.NewEngine(store)

	handler := NewRouterWithServices(cfg, log, store, nil, crawlSvc, psiSvc, intelSvc)

	// Login viewer & admin.
	loginReq := func(email, pass string) *http.Cookie {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBufferString(`{"email":"`+email+`","password":"`+pass+`"}`))
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if res.Code != http.StatusOK {
			t.Fatalf("login failed for %s: %d", email, res.Code)
		}
		return res.Result().Cookies()[0]
	}
	viewerCookie := loginReq("viewer@macwelltechnologies.com", "ViewerSecretPass123!")
	adminCookie := loginReq("admin@macwelltechnologies.com", "AdminSecretPass123!")

	// POST /api/v1/sites validates hostname and rejects raw IP literals (127.0.0.1).
	req := httptest.NewRequest(http.MethodPost, "/api/v1/sites", bytes.NewBufferString(`{"domain":"127.0.0.1","base_url":"`+targetSrv.URL+`","display_name":"Mock Site","is_primary":true}`))
	req.AddCookie(adminCookie)
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 rejecting IP literal in /sites, got %d %s", res.Code, res.Body.String())
	}

	// Seed site pointing to httptest server cleanly for crawler & PSI integration tests.
	if _, sErr := store.CreateSite(context.Background(), "127.0.0.1", targetSrv.URL, "Mock Site", true, 1); sErr != nil {
		t.Fatalf("seed test site failed: %v", sErr)
	}

	// Viewer cannot start crawl or run PSI/keyword mutations.
	for _, path := range []string{"/api/v1/crawls", "/api/v1/seo/audit", "/api/v1/keywords/analyze", "/api/v1/pagespeed/audit", "/api/v1/competitors/analyze"} {
		req = httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(`{"site_id":1}`))
		req.AddCookie(viewerCookie)
		res = httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if res.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for viewer on POST %s, got %d", path, res.Code)
		}
	}

	// Synchronous crawl executes cleanly & populates findings automatically.
	req = httptest.NewRequest(http.MethodPost, "/api/v1/crawls", bytes.NewBufferString(`{"site_id":1,"max_pages":5,"delay_ms":1,"concurrency":1,"sync":true}`))
	req.AddCookie(adminCookie)
	res = httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"status":"completed"`) {
		t.Fatalf("sync crawl failed: %d %s", res.Code, res.Body.String())
	}

	// Fetch findings and verify technical issues recorded.
	req = httptest.NewRequest(http.MethodGet, "/api/v1/seo/findings?site_id=1", nil)
	req.AddCookie(viewerCookie)
	res = httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), "META_DESC_MISSING") {
		t.Fatalf("expected META_DESC_MISSING finding, got %d %s", res.Code, res.Body.String())
	}

	// Keyword analysis against synced GSC + crawled pages.
	req = httptest.NewRequest(http.MethodPost, "/api/v1/keywords/analyze", bytes.NewBufferString(`{"site_id":1}`))
	req.AddCookie(adminCookie)
	res = httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("keyword analysis failed: %d %s", res.Code, res.Body.String())
	}

	// PageSpeed audit endpoint succeeds & NEVER exposes GOOGLE_PSI_API_KEY.
	req = httptest.NewRequest(http.MethodPost, "/api/v1/pagespeed/audit", bytes.NewBufferString(`{"site_id":1,"url":"`+targetSrv.URL+`/","strategy":"mobile"}`))
	req.AddCookie(adminCookie)
	res = httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusOK || strings.Contains(res.Body.String(), "test-psi-secret") || !strings.Contains(res.Body.String(), `"performance_score":65`) {
		t.Fatalf("pagespeed audit unexpected: %d %s", res.Code, res.Body.String())
	}

	// Unified opportunities should combine technical + keyword + PSI without AI provider.
	req = httptest.NewRequest(http.MethodGet, "/api/v1/intelligence/opportunities?site_id=1", nil)
	req.AddCookie(viewerCookie)
	res = httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), "pagespeed_mobile") {
		t.Fatalf("expected unified opportunities with pagespeed_mobile, got %d %s", res.Code, res.Body.String())
	}

	// SSRF test on /competitors/analyze: private metadata/loopback URL must be rejected cleanly with 400 blocked_url.
	req = httptest.NewRequest(http.MethodPost, "/api/v1/competitors/analyze", bytes.NewBufferString(`{"site_id":1,"url":"http://169.254.169.254/latest/meta-data/"}`))
	req.AddCookie(adminCookie)
	res = httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), "blocked_url") {
		t.Fatalf("expected SSRF blocked_url on competitor analysis, got %d %s", res.Code, res.Body.String())
	}
}
