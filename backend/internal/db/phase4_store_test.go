package db

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/golang-migrate/migrate/v4"
	mysqlmigrate "github.com/golang-migrate/migrate/v4/database/mysql"
	"github.com/golang-migrate/migrate/v4/source/iofs"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/auth"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/config"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/crypto"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/migrations"
)

func TestPhase4MySQLPersistenceIntegration(t *testing.T) {
	if os.Getenv("RUN_DB_TESTS") != "1" {
		t.Skip("set RUN_DB_TESTS=1 with TEST_DB_* env vars to run Phase 4 MySQL integration test")
	}

	port := 3306
	if p := os.Getenv("TEST_DB_PORT"); p != "" {
		parsed, err := strconv.Atoi(p)
		if err != nil {
			t.Fatalf("invalid TEST_DB_PORT: %v", err)
		}
		port = parsed
	}
	host := os.Getenv("TEST_DB_HOST")
	if host == "" {
		host = "127.0.0.1"
	}
	dbName := os.Getenv("TEST_DB_NAME")
	if dbName == "" {
		dbName = "test_macwell_seo"
	}

	cfg := config.Config{
		DBHost:            host,
		DBPort:            port,
		DBName:            dbName,
		DBUser:            os.Getenv("TEST_DB_USER"),
		DBPassword:        os.Getenv("TEST_DB_PASSWORD"),
		DBTLSMode:         "false",
		DBMaxOpenConns:    5,
		DBMaxIdleConns:    2,
		DBConnMaxLifetime: 5 * time.Minute,
	}

	migSQLDB, err := sql.Open("mysql", BuildMySQLConfig(cfg, true).FormatDSN())
	if err != nil {
		t.Fatalf("open migration db: %v", err)
	}
	driver, err := mysqlmigrate.WithInstance(migSQLDB, &mysqlmigrate.Config{MigrationsTable: "schema_migrations", DatabaseName: cfg.DBName})
	if err != nil {
		t.Fatalf("mysql migrate driver: %v", err)
	}
	src, err := iofs.New(migrations.FS, ".")
	if err != nil {
		t.Fatalf("iofs source: %v", err)
	}
	m, err := migrate.NewWithInstance("iofs", src, "mysql", driver)
	if err != nil {
		t.Fatalf("create migrator: %v", err)
	}
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("apply migrations: %v", err)
	}
	_, _ = m.Close()

	ctx := context.Background()
	sqlDB, err := OpenMySQL(ctx, cfg)
	if err != nil {
		t.Fatalf("OpenMySQL failed: %v", err)
	}
	defer sqlDB.Close()
	store := NewMySQLStore(sqlDB)

	email := "p4-int-" + strconv.FormatInt(time.Now().UnixNano(), 10) + "@macwelltechnologies.com"
	hash, _ := auth.HashPassword("Phase4IntPass123!")
	user, err := store.CreateUser(ctx, email, "Phase4 Integration", hash, auth.RoleAdmin)
	if err != nil {
		t.Fatalf("CreateUser failed: %v", err)
	}
	defer func() { _, _ = sqlDB.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, user.ID) }()

	domain := "p4-" + strconv.FormatInt(time.Now().UnixNano(), 10) + ".example.com"
	site, err := store.CreateSite(ctx, domain, "https://"+domain, "Phase4 Test Site", false, user.ID)
	if err != nil {
		t.Fatalf("CreateSite failed: %v", err)
	}
	defer func() { _, _ = sqlDB.ExecContext(ctx, `DELETE FROM sites WHERE id = ?`, site.ID) }()

	// 1. Crawl run, frontier queue, crawled page, links, assets, structured data
	run, err := store.CreateCrawlRun(ctx, CrawlRunInput{
		SiteID: site.ID, TriggerType: "manual", RobotsChecked: true, MaxPages: 50, MaxDepth: 3, DelayMS: 100, Concurrency: 1, CreatedBy: &user.ID,
	})
	if err != nil {
		t.Fatalf("CreateCrawlRun failed: %v", err)
	}
	if err := store.EnqueueCrawlURLs(ctx, run.ID, []CrawlQueueItemInput{
		{URL: "https://" + domain + "/", Depth: 0, SourceType: "seed"},
		{URL: "https://" + domain + "/services/crm", Depth: 1, SourceType: "link"},
	}); err != nil {
		t.Fatalf("EnqueueCrawlURLs failed: %v", err)
	}
	claimed, err := store.ClaimNextCrawlURLs(ctx, run.ID, 5)
	if err != nil || len(claimed) != 2 {
		t.Fatalf("ClaimNextCrawlURLs failed: got=%d err=%v", len(claimed), err)
	}
	_ = store.MarkCrawlQueueURL(ctx, claimed[0].ID, "done", "")

	pageID, err := store.UpsertCrawledPage(ctx, CrawledPageInput{
		CrawlRunID: run.ID, SiteID: site.ID, RequestedURL: "https://" + domain + "/",
		URL: "https://" + domain + "/", FinalURL: "https://" + domain + "/", StatusCode: 200,
		Title: "Home", H1Text: "Macwell", H1Count: 1, WordCount: 250, IsIndexable: true, HasViewport: true,
	})
	if err != nil {
		t.Fatalf("UpsertCrawledPage failed: %v", err)
	}
	status200 := uint16(200)
	if err := store.ReplacePageLinksAndAssets(ctx, run.ID, pageID,
		[]CrawlLinkInput{{TargetURL: "https://" + domain + "/services/crm", AnchorText: "CRM", IsInternal: true, TargetStatusCode: &status200}},
		[]CrawlAssetInput{{AssetURL: "https://" + domain + "/hero.webp", AssetType: "image", AltText: "Hero", HasAlt: true, HasDimensions: true, FormatHint: "webp"}},
		[]StructuredDataInput{{SchemaType: "Organization", IsValidJSON: true, PayloadJSON: `{"@type":"Organization"}`}},
	); err != nil {
		t.Fatalf("ReplacePageLinksAndAssets failed: %v", err)
	}
	now := time.Now().UTC()
	if err := store.UpdateCrawlRunProgress(ctx, run.ID, "completed", 1, 2, 0, 0, 0, "", &now, &now); err != nil {
		t.Fatalf("UpdateCrawlRunProgress failed: %v", err)
	}
	if err := store.UpdateCrawlRunConfig(ctx, run.ID, `{"robots_found":true,"sitemap_found":true}`); err != nil {
		t.Fatalf("UpdateCrawlRunConfig failed: %v", err)
	}
	updatedRun, err := store.GetCrawlRun(ctx, run.ID)
	if err != nil || updatedRun.ConfigJSON == "" {
		t.Fatalf("expected ConfigJSON persisted on crawl run, got %+v err=%v", updatedRun, err)
	}

	// 2. Technical SEO audit & deduplicated finding save
	fKey := crypto.HashTokenSHA256("test|META_DESC_MISSING|home")
	auditRec, err := store.ApplySEOAuditResults(ctx, AuditSaveInput{
		SiteID: site.ID, CrawlRunID: run.ID, HealthScore: 88, PagesEvaluated: 1,
		Findings: []SEOFindingInput{{
			CrawlRunID: run.ID, SiteID: site.ID, CrawledPageID: &pageID, FindingKey: fKey,
			RuleCode: "META_DESC_MISSING", Severity: "medium", Category: "metadata",
			Title: "Missing description", AffectedURL: "https://" + domain + "/",
			Evidence: "desc len 0", Explanation: "No meta description", Recommendation: "Add meta description",
			Confidence: 1.0, MeasurementKind: "observed", LifecycleState: "new", Status: "open",
		}},
		RuleResults: []SEORuleResultInput{{
			RuleCode: "META_DESC_MISSING", Category: "metadata", Severity: "medium",
			PagesChecked: 1, AffectedCount: 1, NewCount: 1,
		}},
	})
	if err != nil || auditRec.HealthScore != 88 {
		t.Fatalf("ApplySEOAuditResults failed: %+v err=%v", auditRec, err)
	}
	findings, totalF, err := store.ListSEOFindings(ctx, SEOFindingFilter{SiteID: site.ID, Limit: 10})
	if err != nil || totalF != 1 || len(findings) != 1 {
		t.Fatalf("ListSEOFindings failed: total=%d err=%v", totalF, err)
	}

	// 3. Keywords, PSI v5, Unified Opportunities, Competitors
	pillars, err := store.ListServicePillars(ctx)
	if err != nil || len(pillars) < 9 {
		t.Fatalf("expected seeded service pillars >= 9, got %d err=%v", len(pillars), err)
	}
	pid := pillars[0].ID
	if err := store.SaveKeywordIntelligence(ctx, site.ID,
		[]TrackedKeywordInput{{ServicePillarID: &pid, KeywordText: "custom software", CurrentPosition: 8.5, Impressions30d: 100, Clicks30d: 5, PriorityScore: 70}},
		[]KeywordOpportunityInput{{ServicePillarID: &pid, QueryText: "custom software", AssociatedPageURL: "https://" + domain + "/", SearchIntent: "commercial", Clicks: 5, Impressions: 100, CTR: 0.05, AvgPosition: 8.5, OpportunityType: "striking_distance", OpportunityScore: 72, Confidence: 0.8, EstimatedEffort: "medium", RecommendedAction: "Optimize headings", Evidence: "100 imp"}},
		[]KeywordPageAssociationInput{{QueryText: "custom software", PageURL: "https://" + domain + "/", Clicks: 5, Impressions: 100, CTR: 0.05, AvgPosition: 8.5, IsPrimaryTarget: true, ImpressionShare: 1.0}},
	); err != nil {
		t.Fatalf("SaveKeywordIntelligence failed: %v", err)
	}
	kwListed, kwTotal, err := store.ListKeywordOpportunities(ctx, KeywordOppFilter{SiteID: site.ID, Limit: 10})
	if err != nil || kwTotal != 1 || len(kwListed) != 1 {
		t.Fatalf("ListKeywordOpportunities failed: total=%d len=%d err=%v", kwTotal, len(kwListed), err)
	}

	perf := uint16(82)
	lcp := uint32(2200)
	cls := 0.05
	psiSaved, err := store.SavePageSpeedAudit(ctx, PageSpeedAuditRecord{
		SiteID: site.ID, PageURL: "https://" + domain + "/", Strategy: "mobile", Status: "completed",
		PerformanceScore: &perf, LabLCPMS: &lcp, LabCLS: &cls, FieldAvailable: false,
	})
	if err != nil || psiSaved.ID == 0 || psiSaved.FieldAvailable {
		t.Fatalf("SavePageSpeedAudit failed: %+v err=%v", psiSaved, err)
	}
	if _, err := store.GetLatestCachedPageSpeedAudit(ctx, site.ID, "https://"+domain+"/", "mobile", time.Hour); err != nil {
		t.Fatalf("GetLatestCachedPageSpeedAudit cache hit failed: %v", err)
	}

	oppKey := crypto.HashTokenSHA256("unified|test")
	oppInferredKey := crypto.HashTokenSHA256("unified|inferred")
	if err := store.SaveSEOOpportunities(ctx, site.ID, []SEOOpportunityInput{
		{
			OpportunityKey: oppKey, Category: "technical_metadata", Title: "Add description",
			Description: "Missing meta description", Evidence: "crawl", ExpectedBenefit: "Better snippet clarity",
			Confidence: 1.0, PriorityLevel: "medium", PriorityScore: 68, EstimatedEffort: "low",
			MeasurementKind: "observed", RecommendedAction: "Add meta description",
		},
		{
			OpportunityKey: oppInferredKey, Category: "technical_performance", Title: "Review render-blocking head scripts",
			Description: "Synchronous head scripts", Evidence: "crawl", ExpectedBenefit: "Faster render path",
			Confidence: 0.75, PriorityLevel: "info", PriorityScore: 30, EstimatedEffort: "medium",
			MeasurementKind: "inferred", RecommendedAction: "Defer non-critical scripts",
		},
	}); err != nil {
		t.Fatalf("SaveSEOOpportunities failed: %v", err)
	}
	oppListed, oppTotal, err := store.ListSEOOpportunities(ctx, SEOOpportunityFilter{SiteID: site.ID, Limit: 10})
	if err != nil || oppTotal != 2 || len(oppListed) != 2 {
		t.Fatalf("ListSEOOpportunities failed: total=%d len=%d err=%v", oppTotal, len(oppListed), err)
	}

	comp, err := store.UpsertCompetitorSnapshot(ctx, CompetitorSnapshotRecord{
		SiteID: site.ID, CompetitorURL: "https://comp.example.com/", CompetitorDomain: "comp.example.com",
		StatusCode: 200, Title: "Competitor", H1Text: "CRM Services", WordCount: 600,
	})
	if err != nil || comp.ID == 0 {
		t.Fatalf("UpsertCompetitorSnapshot failed: %+v err=%v", comp, err)
	}
}
