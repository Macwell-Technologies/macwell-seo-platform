package keywords

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
)

type fakeKeywordStore struct {
	db.Store
	pillars []db.ServicePillarRecord
	recent  []db.GSCQueryPageStat
	prev    []db.GSCQueryPageStat
	crawl   db.CrawlRunRecord
	pages   []db.CrawledPageRecord
	tracked []db.TrackedKeywordInput
	opps    []db.KeywordOpportunityInput
	assocs  []db.KeywordPageAssociationInput
}

func (f *fakeKeywordStore) ListServicePillars(ctx context.Context) ([]db.ServicePillarRecord, error) {
	return f.pillars, nil
}

func (f *fakeKeywordStore) QueryGSCQueryPageStats(ctx context.Context, siteID uint64, startDate, endDate time.Time) ([]db.GSCQueryPageStat, error) {
	// Recent window ends today; prior window ends ~29 days ago.
	if time.Since(endDate) < 14*24*time.Hour {
		return f.recent, nil
	}
	return f.prev, nil
}

func (f *fakeKeywordStore) GetLatestCompletedCrawlRun(ctx context.Context, siteID uint64) (db.CrawlRunRecord, error) {
	if f.crawl.ID == 0 {
		return db.CrawlRunRecord{}, db.ErrNotFound
	}
	return f.crawl, nil
}

func (f *fakeKeywordStore) ListAllCrawledPagesForRun(ctx context.Context, crawlRunID uint64) ([]db.CrawledPageRecord, error) {
	return f.pages, nil
}

func (f *fakeKeywordStore) SaveKeywordIntelligence(ctx context.Context, siteID uint64, tracked []db.TrackedKeywordInput, opps []db.KeywordOpportunityInput, assocs []db.KeywordPageAssociationInput) error {
	f.tracked = tracked
	f.opps = opps
	f.assocs = assocs
	return nil
}

func TestKeywordEngineDetectsAllOpportunityTypesAndServiceGaps(t *testing.T) {
	store := &fakeKeywordStore{
		pillars: []db.ServicePillarRecord{
			{ID: 1, Slug: "crm-development", Name: "CRM Development", TargetPath: "/services/crm-development", IsCore: true},
			{ID: 2, Slug: "ai-integration-automation", Name: "AI Integration and Automation", TargetPath: "/services/ai-integration-automation", IsCore: true},
			{ID: 3, Slug: "saas-development", Name: "SaaS Product Development", TargetPath: "/services/saas-development", IsCore: true},
		},
		crawl: db.CrawlRunRecord{ID: 1, SiteID: 1, Status: "completed"},
		pages: []db.CrawledPageRecord{
			{
				ID: 1, URL: "https://macwelltechnologies.com/", FinalURL: "https://macwelltechnologies.com/",
				StatusCode: 200, IsIndexable: true, Title: "Macwell Technologies", H1Text: "Software Partner",
			},
			{
				ID: 2, URL: "https://macwelltechnologies.com/services/crm-development", FinalURL: "https://macwelltechnologies.com/services/crm-development",
				StatusCode: 200, IsIndexable: true, Title: "CRM Development India", H1Text: "CRM Development Services",
				InboundInternalLinks: 1,
			},
		},
		recent: []db.GSCQueryPageStat{
			// low_ctr + striking_distance + growing_impressions + missing_internal_link
			{QueryText: "custom crm development company", PageURL: "https://macwelltechnologies.com/services/crm-development", Clicks: 2, Impressions: 400, CTR: 0.005, AvgPosition: 7.2},
			// missing_dedicated_page commercial query landing on homepage
			{QueryText: "saas product development services", PageURL: "https://macwelltechnologies.com/", Clicks: 1, Impressions: 75, CTR: 0.013, AvgPosition: 15.0},
			// cannibalization across two URLs + long_tail
			{QueryText: "how to integrate ai automation in business", PageURL: "https://macwelltechnologies.com/", Clicks: 3, Impressions: 80, CTR: 0.0375, AvgPosition: 12.0},
			{QueryText: "how to integrate ai automation in business", PageURL: "https://macwelltechnologies.com/services/crm-development", Clicks: 1, Impressions: 35, CTR: 0.0285, AvgPosition: 14.5},
			// declining clicks query
			{QueryText: "macwell software partner", PageURL: "https://macwelltechnologies.com/", Clicks: 4, Impressions: 120, CTR: 0.033, AvgPosition: 3.8},
			// unexpected page match
			{QueryText: "react native application consulting", PageURL: "https://macwelltechnologies.com/services/crm-development", Clicks: 1, Impressions: 60, CTR: 0.016, AvgPosition: 11.4},
		},
		prev: []db.GSCQueryPageStat{
			{QueryText: "custom crm development company", PageURL: "https://macwelltechnologies.com/services/crm-development", Clicks: 1, Impressions: 100, CTR: 0.01, AvgPosition: 9.0},
			{QueryText: "macwell software partner", PageURL: "https://macwelltechnologies.com/", Clicks: 20, Impressions: 150, CTR: 0.133, AvgPosition: 1.9},
		},
	}

	eng := NewEngine(store)
	summary, err := eng.AnalyzeSite(context.Background(), 1)
	if err != nil {
		t.Fatalf("AnalyzeSite failed: %v", err)
	}
	if !summary.HasGSCData || !summary.HasCrawlData || summary.QueriesAnalyzed != 5 {
		t.Fatalf("unexpected analysis summary: %+v", summary)
	}

	foundTypes := map[string]bool{}
	for _, o := range store.opps {
		foundTypes[o.OpportunityType] = true
		if o.ScoreBreakdownJSON == "" || !strings.Contains(o.ScoreBreakdownJSON, "provenance") {
			t.Fatalf("expected transparent score_breakdown_json with provenance on %+v", o)
		}
		if o.OpportunityType == "service_content_gap" && !o.IsEstimate {
			t.Fatalf("expected heuristic service gap to be flagged is_estimate=true: %+v", o)
		}
	}

	expectedTypes := []string{
		"low_ctr", "striking_distance", "growing_impressions", "declining_clicks",
		"unexpected_page_match", "missing_dedicated_page", "cannibalization",
		"missing_internal_link", "long_tail", "service_content_gap",
	}
	for _, et := range expectedTypes {
		if !foundTypes[et] {
			t.Fatalf("expected opportunity type %s to be detected; found=%v", et, foundTypes)
		}
	}
}
