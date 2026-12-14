package seo

import (
	"context"
	"testing"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
)

type fakeAuditStore struct {
	db.Store
	runs      map[uint64]db.CrawlRunRecord
	pages     map[uint64][]db.CrawledPageRecord
	links     map[uint64][]db.CrawlLinkRecord
	assets    map[uint64][]db.CrawlAssetRecord
	sd        map[uint64][]db.StructuredDataRecord
	sitemaps  []db.GSCSitemapRecord
	issues    map[string]db.SEOFindingRecord
	nextIssID uint64
	auditRuns []db.SEOAuditRunRecord
	ruleRes   map[uint64][]db.SEORuleResultRecord
}

func newFakeAuditStore() *fakeAuditStore {
	return &fakeAuditStore{
		runs:    map[uint64]db.CrawlRunRecord{},
		pages:   map[uint64][]db.CrawledPageRecord{},
		links:   map[uint64][]db.CrawlLinkRecord{},
		assets:  map[uint64][]db.CrawlAssetRecord{},
		sd:      map[uint64][]db.StructuredDataRecord{},
		issues:  map[string]db.SEOFindingRecord{},
		ruleRes: map[uint64][]db.SEORuleResultRecord{},
	}
}

func (f *fakeAuditStore) GetCrawlRun(ctx context.Context, runID uint64) (db.CrawlRunRecord, error) {
	r, ok := f.runs[runID]
	if !ok {
		return db.CrawlRunRecord{}, db.ErrNotFound
	}
	return r, nil
}

func (f *fakeAuditStore) GetLatestCompletedCrawlRun(ctx context.Context, siteID uint64) (db.CrawlRunRecord, error) {
	var best db.CrawlRunRecord
	for _, r := range f.runs {
		if r.SiteID == siteID && r.Status == "completed" && r.ID > best.ID {
			best = r
		}
	}
	if best.ID == 0 {
		return db.CrawlRunRecord{}, db.ErrNotFound
	}
	return best, nil
}

func (f *fakeAuditStore) ListAllCrawledPagesForRun(ctx context.Context, runID uint64) ([]db.CrawledPageRecord, error) {
	return f.pages[runID], nil
}

func (f *fakeAuditStore) ListCrawlLinksForRun(ctx context.Context, runID uint64) ([]db.CrawlLinkRecord, error) {
	return f.links[runID], nil
}

func (f *fakeAuditStore) ListCrawlAssetsForRun(ctx context.Context, runID uint64) ([]db.CrawlAssetRecord, error) {
	return f.assets[runID], nil
}

func (f *fakeAuditStore) ListStructuredDataForRun(ctx context.Context, runID uint64) ([]db.StructuredDataRecord, error) {
	return f.sd[runID], nil
}

func (f *fakeAuditStore) ListGSCSitemaps(ctx context.Context, siteID uint64) ([]db.GSCSitemapRecord, error) {
	return f.sitemaps, nil
}

func (f *fakeAuditStore) ListSEOIssuesForSite(ctx context.Context, siteID uint64) ([]db.SEOFindingRecord, error) {
	out := []db.SEOFindingRecord{}
	for _, iss := range f.issues {
		if iss.SiteID == siteID {
			out = append(out, iss)
		}
	}
	return out, nil
}

func (f *fakeAuditStore) ApplySEOAuditResults(ctx context.Context, in db.AuditSaveInput) (db.SEOAuditRunRecord, error) {
	var newC, recC, regC, crit, high, med, low, info uint32
	for _, fi := range in.Findings {
		if existing, ok := f.issues[fi.FindingKey]; ok {
			existing.CrawlRunID = in.CrawlRunID
			existing.Status = "open"
			existing.LifecycleState = fi.LifecycleState
			existing.OccurrenceCount++
			f.issues[fi.FindingKey] = existing
		} else {
			f.nextIssID++
			now := time.Now().UTC()
			f.issues[fi.FindingKey] = db.SEOFindingRecord{
				ID: f.nextIssID, CrawlRunID: in.CrawlRunID, SiteID: in.SiteID,
				FindingKey: fi.FindingKey, RuleCode: fi.RuleCode, Severity: fi.Severity,
				Category: fi.Category, Title: fi.Title, AffectedURL: fi.AffectedURL,
				Evidence: fi.Evidence, Explanation: fi.Explanation, Recommendation: fi.Recommendation,
				Confidence: fi.Confidence, MeasurementKind: fi.MeasurementKind,
				Status: "open", LifecycleState: fi.LifecycleState,
				FirstDetectedAt: &now, LastDetectedAt: &now, OccurrenceCount: 1,
			}
		}
		switch fi.LifecycleState {
		case "new":
			newC++
		case "recurring":
			recC++
		case "regressed":
			regC++
		}
		switch fi.Severity {
		case "critical":
			crit++
		case "high":
			high++
		case "medium":
			med++
		case "low":
			low++
		default:
			info++
		}
	}
	for _, rk := range in.ResolvedKeys {
		if iss, ok := f.issues[rk]; ok {
			iss.Status = "resolved"
			iss.LifecycleState = "resolved"
			f.issues[rk] = iss
		}
	}
	rec := db.SEOAuditRunRecord{
		ID: uint64(len(f.auditRuns) + 1), SiteID: in.SiteID, CrawlRunID: in.CrawlRunID,
		HealthScore: in.HealthScore, PagesEvaluated: in.PagesEvaluated,
		FindingsTotal: uint32(len(in.Findings)), FindingsNew: newC, FindingsRecurring: recC,
		FindingsResolved: uint32(len(in.ResolvedKeys)), FindingsRegressed: regC,
		CriticalCount: crit, HighCount: high, MediumCount: med, LowCount: low, InfoCount: info,
		CreatedAt: time.Now().UTC(),
	}
	f.auditRuns = append(f.auditRuns, rec)
	var rules []db.SEORuleResultRecord
	for _, rr := range in.RuleResults {
		rules = append(rules, db.SEORuleResultRecord{
			AuditRunID: rec.ID, CrawlRunID: in.CrawlRunID, SiteID: in.SiteID,
			RuleCode: rr.RuleCode, Category: rr.Category, Severity: rr.Severity,
			PagesChecked: rr.PagesChecked, AffectedCount: rr.AffectedCount,
			NewCount: rr.NewCount, RecurringCount: rr.RecurringCount, ResolvedCount: rr.ResolvedCount, RegressedCount: rr.RegressedCount,
		})
	}
	f.ruleRes[rec.ID] = rules
	return rec, nil
}

func (f *fakeAuditStore) ListRecentSEOAuditRuns(ctx context.Context, siteID uint64, limit int) ([]db.SEOAuditRunRecord, error) {
	var out []db.SEOAuditRunRecord
	for i := len(f.auditRuns) - 1; i >= 0; i-- {
		if f.auditRuns[i].SiteID == siteID {
			out = append(out, f.auditRuns[i])
			if len(out) >= limit {
				break
			}
		}
	}
	return out, nil
}

func (f *fakeAuditStore) ListSEORuleResults(ctx context.Context, auditRunID uint64) ([]db.SEORuleResultRecord, error) {
	return f.ruleRes[auditRunID], nil
}

func TestAuditorDetectsRulesAndTracksFindingLifecycleAcrossRuns(t *testing.T) {
	store := newFakeAuditStore()
	auditor := NewAuditor(store)
	ctx := context.Background()

	// Crawl Run 1 with multiple technical defects.
	store.runs[1] = db.CrawlRunRecord{ID: 1, SiteID: 1, Status: "completed", RobotsChecked: true}
	brokenStatus := uint16(404)
	store.pages[1] = []db.CrawledPageRecord{
		{
			ID: 10, CrawlRunID: 1, SiteID: 1, URL: "https://macwelltechnologies.com/",
			FinalURL: "https://macwelltechnologies.com/", StatusCode: 200, IsIndexable: true,
			Title: "Macwell Technologies", MetaDescription: "", CanonicalURL: "",
			H1Count: 0, WordCount: 100, HasViewport: false, ContentHash: "samehash",
			ImagesTotal: 1, ImagesMissingAlt: 1, ImagesMissingDimensions: 1, TTFBMS: 1950,
			HeadersMetaJSON: `{"robots_found":true,"has_og_title":false,"blocking_head_scripts":2}`,
		},
		{
			ID: 11, CrawlRunID: 1, SiteID: 1, URL: "https://macwelltechnologies.com/services/crm",
			FinalURL: "https://macwelltechnologies.com/services/crm", StatusCode: 200, IsIndexable: true,
			Title: "Macwell Technologies", MetaDescription: "", CanonicalURL: "https://macwelltechnologies.com/",
			H1Count: 2, H1Text: "CRM", WordCount: 300, HasViewport: true, InSitemap: true, ContentHash: "samehash",
			HeadersMetaJSON: `{"robots_found":true,"has_og_title":true,"has_og_description":true}`,
		},
		{
			ID: 12, CrawlRunID: 1, SiteID: 1, URL: "https://macwelltechnologies.com/missing",
			StatusCode: 404, InSitemap: true, HeadersMetaJSON: `{"robots_found":true}`,
		},
	}
	store.links[1] = []db.CrawlLinkRecord{
		{CrawlRunID: 1, SourcePageID: 10, SourceURL: "https://macwelltechnologies.com/", TargetURL: "https://macwelltechnologies.com/missing", IsInternal: true, TargetStatusCode: &brokenStatus},
	}
	store.sd[1] = []db.StructuredDataRecord{
		{CrawledPageID: 10, SchemaType: "Invalid", IsValidJSON: false, ValidationErrorsJSON: `["syntax error"]`},
	}

	audit1, err := auditor.AuditLatestCrawl(ctx, 1)
	if err != nil {
		t.Fatalf("AuditLatestCrawl failed: %v", err)
	}
	if audit1.FindingsTotal == 0 || audit1.FindingsNew != audit1.FindingsTotal {
		t.Fatalf("expected all run-1 findings marked new, got %+v", audit1)
	}
	if audit1.CriticalCount == 0 && audit1.HighCount == 0 {
		t.Fatalf("expected high/critical findings on 404, broken link, viewport, invalid JSON-LD: %+v", audit1)
	}

	hasRule := func(code string) bool {
		for _, iss := range store.issues {
			if iss.RuleCode == code && iss.Status == "open" {
				return true
			}
		}
		return false
	}
	for _, expected := range []string{
		"IDX_HTTP_ERROR", "IDX_SITEMAP_URL_ERROR", "IDX_BROKEN_INTERNAL_LINK",
		"IDX_MISSING_CANONICAL", "IDX_CANONICAL_MISMATCH", "META_DESC_MISSING",
		"META_TITLE_DUPLICATE", "CONTENT_H1_MISSING", "CONTENT_DUPLICATE_HASH",
		"IMG_MISSING_ALT", "IMG_MISSING_DIMENSIONS", "SCHEMA_INVALID_JSON",
		"MOBILE_VIEWPORT_MISSING", "PERF_SLOW_TTFB", "PERF_RENDER_BLOCKING_HEAD",
	} {
		if !hasRule(expected) {
			t.Fatalf("expected technical SEO rule %s to trigger", expected)
		}
	}

	// Crawl Run 2 resolves broken link, viewport, and 404 while keeping home page missing description.
	store.runs[2] = db.CrawlRunRecord{ID: 2, SiteID: 1, Status: "completed", RobotsChecked: true}
	store.pages[2] = []db.CrawledPageRecord{
		{
			ID: 20, CrawlRunID: 2, SiteID: 1, URL: "https://macwelltechnologies.com/",
			FinalURL: "https://macwelltechnologies.com/", StatusCode: 200, IsIndexable: true,
			Title: "Macwell Technologies | Custom Software Engineering", MetaDescription: "",
			CanonicalURL: "https://macwelltechnologies.com/", H1Count: 1, H1Text: "Engineering",
			OutboundInternalLinks: 3, WordCount: 450, HasViewport: true, ContentHash: "unique-home",
			TTFBMS: 120, HeadersMetaJSON: `{"robots_found":true,"content_encoding":"gzip","has_og_title":true,"has_og_description":true}`,
		},
	}
	store.sd[2] = []db.StructuredDataRecord{
		{CrawledPageID: 20, SchemaType: "Organization", IsValidJSON: true, ValidationErrorsJSON: ""},
	}

	audit2, err := auditor.AuditCrawlRun(ctx, 1, 2)
	if err != nil {
		t.Fatalf("AuditCrawlRun 2 failed: %v", err)
	}
	if audit2.FindingsResolved == 0 || audit2.FindingsRecurring == 0 {
		t.Fatalf("expected run 2 to record both resolved and recurring findings, got %+v", audit2)
	}

	comp, err := auditor.CompareLatestAudits(ctx, 1)
	if err != nil || comp.Latest == nil || comp.Previous == nil || comp.Delta["health_score_delta"] <= 0 {
		t.Fatalf("expected positive health_score_delta in comparison, got %+v err=%v", comp, err)
	}

	// Crawl Run 3 re-introduces missing viewport -> must mark MOBILE_VIEWPORT_MISSING as regressed (no duplicate row created).
	beforeIssueCount := len(store.issues)
	store.runs[3] = db.CrawlRunRecord{ID: 3, SiteID: 1, Status: "completed", RobotsChecked: true}
	p3 := store.pages[2][0]
	p3.CrawlRunID = 3
	p3.HasViewport = false
	store.pages[3] = []db.CrawledPageRecord{p3}
	store.sd[3] = store.sd[2]

	audit3, err := auditor.AuditCrawlRun(ctx, 1, 3)
	if err != nil {
		t.Fatalf("AuditCrawlRun 3 failed: %v", err)
	}
	if audit3.FindingsRegressed == 0 {
		t.Fatalf("expected regressed finding count > 0, got %+v", audit3)
	}
	if len(store.issues) != beforeIssueCount {
		t.Fatalf("expected zero duplicate issue rows inserted across repeated runs: before=%d after=%d", beforeIssueCount, len(store.issues))
	}
}

func TestAuditorNoindexCategoryAndSeverity(t *testing.T) {
	store := newFakeAuditStore()
	auditor := NewAuditor(store)
	store.runs[1] = db.CrawlRunRecord{ID: 1, SiteID: 1, Status: "completed", RobotsChecked: false}
	store.pages[1] = []db.CrawledPageRecord{
		{
			ID: 1, CrawlRunID: 1, SiteID: 1, URL: "https://macwelltechnologies.com/draft",
			FinalURL: "https://macwelltechnologies.com/draft", StatusCode: 200, IsIndexable: false,
			MetaRobots: "noindex, nofollow", HasViewport: true, InSitemap: false,
		},
	}
	if _, err := auditor.AuditCrawlRun(context.Background(), 1, 1); err != nil {
		t.Fatalf("AuditCrawlRun failed: %v", err)
	}
	for _, iss := range store.issues {
		if iss.RuleCode == "IDX_NOINDEX_PAGE" {
			if iss.Category != "indexing" || iss.Severity != "medium" {
				t.Fatalf("unexpected category/severity on IDX_NOINDEX_PAGE: category=%q severity=%q", iss.Category, iss.Severity)
			}
			return
		}
	}
	t.Fatal("expected IDX_NOINDEX_PAGE finding")
}
