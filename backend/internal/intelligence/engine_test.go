package intelligence

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/agent/llm"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/config"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/crawler"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
)

type fakeIntelStore struct {
	db.Store
	issues       []db.SEOFindingRecord
	kwOpps       []db.KeywordOpportunityRecord
	psi          []db.PageSpeedAuditRecord
	savedOpps    []db.SEOOpportunityInput
	pillars      []db.ServicePillarRecord
	crawledPages []db.CrawledPageRecord
	competitor   []db.CompetitorSnapshotRecord
}

func (f *fakeIntelStore) ListCompetitorSnapshots(ctx context.Context, siteID uint64, limit int) ([]db.CompetitorSnapshotRecord, error) {
	return f.competitor, nil
}

func (f *fakeIntelStore) ListCrawledPages(ctx context.Context, crawlRunID uint64, search, indexable string, limit, offset int) ([]db.CrawledPageRecord, int64, error) {
	return f.crawledPages, int64(len(f.crawledPages)), nil
}

func (f *fakeIntelStore) RecordLLMUsage(ctx context.Context, in db.LLMUsageInput) error {
	return nil
}

func (f *fakeIntelStore) GetDailyLLMUsageSummary(ctx context.Context, usageDate time.Time) (db.LLMUsageSummary, error) {
	return db.LLMUsageSummary{UsageDate: usageDate.UTC().Format("2006-01-02")}, nil
}

func (f *fakeIntelStore) ListSEOFindings(ctx context.Context, filter db.SEOFindingFilter) ([]db.SEOFindingRecord, int64, error) {
	return f.issues, int64(len(f.issues)), nil
}

func (f *fakeIntelStore) ListKeywordOpportunities(ctx context.Context, filter db.KeywordOppFilter) ([]db.KeywordOpportunityRecord, int64, error) {
	return f.kwOpps, int64(len(f.kwOpps)), nil
}

func (f *fakeIntelStore) ListPageSpeedAudits(ctx context.Context, siteID uint64, pageURL, strategy string, limit, offset int) ([]db.PageSpeedAuditRecord, int64, error) {
	var out []db.PageSpeedAuditRecord
	for _, p := range f.psi {
		if strategy == "" || p.Strategy == strategy {
			out = append(out, p)
		}
	}
	return out, int64(len(out)), nil
}

func (f *fakeIntelStore) SaveSEOOpportunities(ctx context.Context, siteID uint64, opps []db.SEOOpportunityInput) error {
	f.savedOpps = opps
	return nil
}

func (f *fakeIntelStore) ListSEOOpportunities(ctx context.Context, filter db.SEOOpportunityFilter) ([]db.SEOOpportunityRecord, int64, error) {
	return []db.SEOOpportunityRecord{}, 0, nil
}

func (f *fakeIntelStore) GetLatestCompletedCrawlRun(ctx context.Context, siteID uint64) (db.CrawlRunRecord, error) {
	return db.CrawlRunRecord{ID: 1, SiteID: siteID, Status: "completed", PagesCrawled: 12}, nil
}

func (f *fakeIntelStore) GetLatestSEOAuditRun(ctx context.Context, siteID uint64) (db.SEOAuditRunRecord, error) {
	return db.SEOAuditRunRecord{ID: 1, SiteID: siteID, HealthScore: 84}, nil
}

func (f *fakeIntelStore) ListServicePillars(ctx context.Context) ([]db.ServicePillarRecord, error) {
	return f.pillars, nil
}

func (f *fakeIntelStore) UpsertCompetitorSnapshot(ctx context.Context, rec db.CompetitorSnapshotRecord) (db.CompetitorSnapshotRecord, error) {
	rec.ID = uint64(len(f.competitor) + 1)
	f.competitor = append(f.competitor, rec)
	return rec, nil
}

func TestUnifiedPrioritizationAndCompetitorAnalysis(t *testing.T) {
	perfScore := uint16(62)
	lcpMS := uint32(3400)
	store := &fakeIntelStore{
		pillars: []db.ServicePillarRecord{
			{ID: 1, Slug: "crm-development", Name: "CRM Development"},
			{ID: 2, Slug: "saas-development", Name: "SaaS Product Development"},
		},
		issues: []db.SEOFindingRecord{
			{
				ID: 1, RuleCode: "META_TITLE_MISSING", Category: "metadata", Severity: "high",
				Title: "Page missing title", AffectedURL: "https://macwelltechnologies.com/about",
				Evidence: "title len 0", Explanation: "Missing title", Recommendation: "Add title",
				Confidence: 1.0, MeasurementKind: "observed",
			},
		},
		kwOpps: []db.KeywordOpportunityRecord{
			{
				ID: 2, QueryText: "crm development india", AssociatedPageURL: "https://macwelltechnologies.com/",
				SearchIntent: "commercial", ServicePillarName: "CRM Development",
				Clicks: 4, Impressions: 300, CTR: 0.013, AvgPosition: 8.5,
				OpportunityType: "low_ctr", OpportunityScore: 76.5, Confidence: 0.85,
				EstimatedEffort: "low", Evidence: "Low CTR on 300 impressions", RecommendedAction: "Update snippet",
			},
		},
		psi: []db.PageSpeedAuditRecord{
			{ID: 3, PageURL: "https://macwelltechnologies.com/", Strategy: "mobile", Status: "completed", PerformanceScore: &perfScore, LabLCPMS: &lcpMS},
		},
	}

	eng := NewEngine(store)
	summary, err := eng.RefreshSiteOpportunities(context.Background(), 1)
	if err != nil {
		t.Fatalf("RefreshSiteOpportunities failed: %v", err)
	}
	if summary.OpportunitiesSaved != 3 || summary.TechnicalInputs != 1 || summary.KeywordInputs != 1 || summary.PageSpeedInputs != 1 {
		t.Fatalf("unexpected summary: %+v", summary)
	}
	for _, o := range store.savedOpps {
		if o.ScoreInputsJSON == "" {
			t.Fatalf("expected transparent score inputs JSON on opportunity %+v", o)
		}
	}

	health, err := eng.GetWebsiteHealth(context.Background(), 1)
	if err != nil || health.LatestAudit == nil || health.LatestMobile == nil {
		t.Fatalf("unexpected health summary: %+v err=%v", health, err)
	}

	// SSRF default policy blocks private competitor URL before any network call.
	if _, err := eng.AnalyzePublicCompetitor(context.Background(), 1, "http://127.0.0.1/secret"); err == nil {
		t.Fatal("expected default competitor analyzer to block private loopback target")
	}

	// Test mock public HTML page using explicit test transport override.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<html><head><title>CRM Development Experts</title></head><body><h1>Custom CRM Development</h1><h2>SaaS Product Development</h2><p>Public overview.</p></body></html>`))
	}))
	defer srv.Close()

	engTest := NewEngine(store).WithCompetitorPolicyForTest(func() crawler.SecurityPolicy {
		return crawler.NewPublicFetchPolicy().EnableTestLoopbackTransport()
	})
	snap, err := engTest.AnalyzePublicCompetitor(context.Background(), 1, srv.URL)
	if err != nil {
		t.Fatalf("AnalyzePublicCompetitor failed: %v", err)
	}
	if !strings.Contains(snap.MatchedPillarsJSON, "CRM Development") {
		t.Fatalf("expected matched pillars JSON to include CRM Development, got %s", snap.MatchedPillarsJSON)
	}

	// Competitor coverage gap should materialize cleanly during RefreshSiteOpportunities.
	store.crawledPages = []db.CrawledPageRecord{
		{URL: "https://macwelltechnologies.com/", Title: "Home", MetaDescription: "Short", WordCount: 120},
	}
	refGap, err := engTest.RefreshSiteOpportunities(context.Background(), 1)
	if err != nil || refGap.CompetitorGapInput == 0 {
		t.Fatalf("expected competitor gap opportunity, got %+v err=%v", refGap, err)
	}

	// Ensure LLM client can suggest candidates and verified competitors populate snapshots.
	aiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"content": `["https://127.0.0.1/blocked"]`}}},
			"usage":   map[string]any{"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15},
		})
	}))
	defer aiSrv.Close()

	llmCfg := config.Config{
		LiteLLMBaseURL:          aiSrv.URL,
		LiteLLMAPIKey:           "k",
		LiteLLMModel:            "m",
		LiteLLMDailyTokenBudget: 1000,
		LiteLLMDailyCostBudget:  1.0,
	}
	discRes, err := engTest.DiscoverAndAnalyzeCompetitors(context.Background(), db.SiteRecord{ID: 1, Domain: "macwelltechnologies.com", BaseURL: "https://macwelltechnologies.com"}, llm.NewClient(llmCfg, store, nil), 2)
	if err != nil || discRes.CompetitorsAnalyzed == 0 {
		t.Fatalf("DiscoverAndAnalyzeCompetitors failed: %+v err=%v", discRes, err)
	}
}
