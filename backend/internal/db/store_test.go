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
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/migrations"
)

func TestMySQLStoreIntegration(t *testing.T) {
	if os.Getenv("RUN_DB_TESTS") != "1" {
		t.Skip("set RUN_DB_TESTS=1 with TEST_DB_* env vars to run MySQLStore integration test")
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
	if err := store.Ping(ctx); err != nil {
		t.Fatalf("Ping failed: %v", err)
	}

	email := "integration-test-" + strconv.FormatInt(time.Now().UnixNano(), 10) + "@macwelltechnologies.com"
	hash, err := auth.HashPassword("IntegrationTestPass123!")
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}

	user, err := store.CreateUser(ctx, email, "Integration Test", hash, auth.RoleAdmin)
	if err != nil {
		t.Fatalf("CreateUser failed: %v", err)
	}
	defer func() {
		_, _ = sqlDB.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, user.ID)
	}()

	fetched, err := store.GetUserByEmail(ctx, email)
	if err != nil || fetched.ID != user.ID {
		t.Fatalf("GetUserByEmail failed: got %+v err=%v", fetched, err)
	}

	ov, err := store.GetOverviewMetrics(ctx)
	if err != nil {
		t.Fatalf("GetOverviewMetrics failed: %v", err)
	}
	if ov.SitesCount < 0 {
		t.Fatalf("unexpected negative sites_count: %d", ov.SitesCount)
	}

	// Phase 3 integration persistence test on isolated test site.
	domain := "test-" + strconv.FormatInt(time.Now().UnixNano(), 10) + ".example.com"
	site, err := store.CreateSite(ctx, domain, "https://"+domain, "Integration Site", false, user.ID)
	if err != nil {
		t.Fatalf("CreateSite failed: %v", err)
	}
	defer func() {
		_, _ = sqlDB.ExecContext(ctx, `DELETE FROM sites WHERE id = ?`, site.ID)
	}()

	stateHash := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	if err := store.CreateOAuthState(ctx, stateHash, user.ID, site.ID, ProviderGSC, "enc-verifier", "webmasters", time.Now().Add(10*time.Minute)); err != nil {
		t.Fatalf("CreateOAuthState failed: %v", err)
	}
	consumed, err := store.ConsumeOAuthState(ctx, stateHash)
	if err != nil || consumed.SiteID != site.ID {
		t.Fatalf("ConsumeOAuthState failed: %+v err=%v", consumed, err)
	}
	// Replay must fail.
	if _, err := store.ConsumeOAuthState(ctx, stateHash); err == nil {
		t.Fatal("expected replayed oauth state to fail")
	}

	exp := time.Now().UTC().Add(time.Hour)
	if err := store.UpsertOAuthConnection(ctx, OAuthConnectionRecord{
		SiteID:          site.ID,
		Provider:        ProviderGSC,
		AccountEmail:    "seo@macwelltechnologies.com",
		PropertyURI:     "sc-domain:macwelltechnologies.com",
		ScopesText:      "https://www.googleapis.com/auth/webmasters",
		AccessTokenEnc:  "enc-acc",
		RefreshTokenEnc: "enc-ref",
		KeyVersion:      1,
		TokenExpiresAt:  &exp,
		Status:          "connected",
	}, user.ID); err != nil {
		t.Fatalf("UpsertOAuthConnection failed: %v", err)
	}

	today := time.Now().UTC().Truncate(24 * time.Hour)
	if err := store.UpsertGSCDailyMetrics(ctx, site.ID, []GSCDailyMetricInput{
		{
			MetricDate:  today,
			QueryText:   "custom software development gujarat",
			PageURL:     "https://macwelltechnologies.com/services/custom-software-development",
			Country:     "ind",
			Device:      "MOBILE",
			Clicks:      12,
			Impressions: 240,
			CTR:         0.05,
			Position:    7.4,
		},
	}); err != nil {
		t.Fatalf("UpsertGSCDailyMetrics failed: %v", err)
	}

	report, err := store.QueryGSCAnalytics(ctx, site.ID, today.AddDate(0, 0, -1), today.AddDate(0, 0, 1), 10)
	if err != nil || report.Totals.Clicks != 12 || report.Totals.Impressions != 240 || len(report.Queries) != 1 {
		t.Fatalf("QueryGSCAnalytics unexpected: %+v err=%v", report, err)
	}

	if err := store.UpsertGSCSitemap(ctx, GSCSitemapRecord{
		SiteID:   site.ID,
		FeedPath: "https://macwelltechnologies.com/sitemap.xml",
	}); err != nil {
		t.Fatalf("UpsertGSCSitemap failed: %v", err)
	}
	if err := store.UpsertGSCURLInspection(ctx, GSCURLInspectionRecord{
		SiteID:        site.ID,
		InspectedURL:  "https://macwelltechnologies.com/",
		Verdict:       "PASS",
		CoverageState: "Submitted and indexed",
	}); err != nil {
		t.Fatalf("UpsertGSCURLInspection failed: %v", err)
	}
	if err := store.UpsertGA4DailyMetrics(ctx, site.ID, []GA4MetricInput{
		{MetricDate: today, LandingPage: "/services", ChannelGroup: "Organic Search", Sessions: 25, EngagedSessions: 18, EngagementRate: 0.72, Conversions: 2},
	}); err != nil {
		t.Fatalf("UpsertGA4DailyMetrics failed: %v", err)
	}
	if err := store.UpsertGBPLocation(ctx, GBPLocationRecord{
		SiteID:             site.ID,
		LocationName:       "Macwell Technologies",
		LocationResourceID: "accounts/1/locations/2",
		VerificationStatus: "verified",
		APIAccessStatus:    "pending_approval",
	}); err != nil {
		t.Fatalf("UpsertGBPLocation failed: %v", err)
	}
	if err := store.IncrementAPIQuota(ctx, ProviderGSC, site.ID, today, 1, 0, false); err != nil {
		t.Fatalf("IncrementAPIQuota failed: %v", err)
	}
	qUsage, err := store.GetAPIQuotaUsage(ctx, ProviderGSC, site.ID, today)
	if err != nil || qUsage.RequestsCount != 1 {
		t.Fatalf("GetAPIQuotaUsage failed: %+v err=%v", qUsage, err)
	}
}

func TestBuildMySQLConfigSetsUTCTimeZone(t *testing.T) {
	mc := BuildMySQLConfig(config.Config{
		DBHost: "127.0.0.1", DBPort: 3306, DBName: "macwell_seo", DBUser: "u", DBPassword: "p",
	}, false)
	if mc.Loc != time.UTC {
		t.Fatalf("expected mc.Loc UTC, got %v", mc.Loc)
	}
	if got := mc.Params["time_zone"]; got != "'+00:00'" {
		t.Fatalf("expected MySQL session time_zone='+00:00', got %q", got)
	}
}
