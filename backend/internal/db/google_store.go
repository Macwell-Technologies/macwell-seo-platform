package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/crypto"
)

// Provider identifiers matching oauth_connections.provider ENUM values.
const (
	ProviderGSC = "google_search_console"
	ProviderGA4 = "google_analytics_4"
	ProviderGBP = "google_business_profile"
)

// OAuthStateRecord stores a single-use CSRF & PKCE OAuth authorization state.
type OAuthStateRecord struct {
	ID              uint64
	UserID          uint64
	SiteID          uint64
	Provider        string
	CodeVerifierEnc string
	ScopesText      string
	ExpiresAt       time.Time
}

// OAuthConnectionRecord represents a stored provider OAuth connection.
// Encrypted token fields are intentionally omitted from JSON serialization.
type OAuthConnectionRecord struct {
	ID              uint64     `json:"id"`
	SiteID          uint64     `json:"site_id"`
	Provider        string     `json:"provider"`
	AccountEmail    string     `json:"account_email"`
	PropertyURI     string     `json:"property_uri"`
	ScopesText      string     `json:"scopes_text"`
	AccessTokenEnc  string     `json:"-"`
	RefreshTokenEnc string     `json:"-"`
	KeyVersion      uint32     `json:"-"`
	TokenExpiresAt  *time.Time `json:"token_expires_at,omitempty"`
	Status          string     `json:"status"`
	LastError       string     `json:"last_error,omitempty"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

// SyncCursorRecord tracks incremental synchronization progress per provider and cursor key.
type SyncCursorRecord struct {
	ID             uint64     `json:"id"`
	SiteID         uint64     `json:"site_id"`
	Provider       string     `json:"provider"`
	CursorKey      string     `json:"cursor_key"`
	LastSyncedDate *time.Time `json:"last_synced_date,omitempty"`
	LastStatus     string     `json:"last_status"`
	LastError      string     `json:"last_error,omitempty"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

// APIQuotaRecord tracks daily request and token consumption per provider.
type APIQuotaRecord struct {
	Provider      string    `json:"provider"`
	SiteID        uint64    `json:"site_id"`
	QuotaDate     time.Time `json:"quota_date"`
	RequestsCount uint32    `json:"requests_count"`
	TokensUsed    uint32    `json:"tokens_used"`
}

// GSCDailyMetricInput represents one Search Analytics row for idempotent upsert.
type GSCDailyMetricInput struct {
	MetricDate  time.Time
	QueryText   string
	PageURL     string
	Country     string
	Device      string
	Clicks      uint32
	Impressions uint32
	CTR         float64
	Position    float64
}

// GSCAnalyticsTotals represents real aggregated metrics across the selected date window.
type GSCAnalyticsTotals struct {
	Clicks      uint64  `json:"clicks"`
	Impressions uint64  `json:"impressions"`
	CTR         float64 `json:"ctr"`
	AvgPosition float64 `json:"avg_position"`
}

// GSCAnalyticsRow represents a grouped query, page, country, device, or daily metric row.
type GSCAnalyticsRow struct {
	Key         string  `json:"key"`
	Clicks      uint64  `json:"clicks"`
	Impressions uint64  `json:"impressions"`
	CTR         float64 `json:"ctr"`
	AvgPosition float64 `json:"avg_position"`
}

// GSCAnalyticsReport holds grouped real GSC Search Analytics views.
type GSCAnalyticsReport struct {
	Totals    GSCAnalyticsTotals `json:"totals"`
	Daily     []GSCAnalyticsRow  `json:"daily"`
	Queries   []GSCAnalyticsRow  `json:"queries"`
	Pages     []GSCAnalyticsRow  `json:"pages"`
	Countries []GSCAnalyticsRow  `json:"countries"`
	Devices   []GSCAnalyticsRow  `json:"devices"`
}

// GSCSitemapRecord represents a sitemap synced from Search Console.
type GSCSitemapRecord struct {
	ID               uint64     `json:"id"`
	SiteID           uint64     `json:"site_id"`
	FeedPath         string     `json:"feed_path"`
	IsPending        bool       `json:"is_pending"`
	IsSitemapIndex   bool       `json:"is_sitemap_index"`
	WarningsCount    uint32     `json:"warnings_count"`
	ErrorsCount      uint32     `json:"errors_count"`
	LastSubmittedAt  *time.Time `json:"last_submitted_at,omitempty"`
	LastDownloadedAt *time.Time `json:"last_downloaded_at,omitempty"`
	SyncedAt         time.Time  `json:"synced_at"`
}

// GSCURLInspectionRecord represents a URL Inspection API verdict stored in MySQL.
type GSCURLInspectionRecord struct {
	ID              uint64     `json:"id"`
	SiteID          uint64     `json:"site_id"`
	InspectedURL    string     `json:"inspected_url"`
	Verdict         string     `json:"verdict"`
	CoverageState   string     `json:"coverage_state"`
	IndexingState   string     `json:"indexing_state"`
	RobotsTxtState  string     `json:"robots_txt_state"`
	PageFetchState  string     `json:"page_fetch_state"`
	GoogleCanonical string     `json:"google_canonical"`
	UserCanonical   string     `json:"user_canonical"`
	LastCrawlTime   *time.Time `json:"last_crawl_time,omitempty"`
	RawJSON         string     `json:"raw_json,omitempty"`
	InspectedAt     time.Time  `json:"inspected_at"`
}

// GA4MetricInput represents a single GA4 organic landing page daily row.
type GA4MetricInput struct {
	MetricDate      time.Time
	LandingPage     string
	ChannelGroup    string
	Sessions        uint32
	EngagedSessions uint32
	EngagementRate  float64
	Conversions     uint32
}

// GA4LandingPageSummary summarizes real GA4 traffic for an organic landing page.
type GA4LandingPageSummary struct {
	LandingPage     string  `json:"landing_page"`
	ChannelGroup    string  `json:"channel_group"`
	Sessions        uint64  `json:"sessions"`
	EngagedSessions uint64  `json:"engaged_sessions"`
	EngagementRate  float64 `json:"engagement_rate"`
	Conversions     uint64  `json:"conversions"`
}

// GBPLocationRecord represents a Google Business Profile location record.
type GBPLocationRecord struct {
	ID                 uint64     `json:"id"`
	SiteID             uint64     `json:"site_id"`
	LocationName       string     `json:"location_name"`
	LocationResourceID string     `json:"location_resource_id"`
	VerificationStatus string     `json:"verification_status"`
	APIAccessStatus    string     `json:"api_access_status"`
	MetadataJSON       string     `json:"metadata_json,omitempty"`
	LastSyncedAt       *time.Time `json:"last_synced_at,omitempty"`
}

func (s *MySQLStore) GetSiteByID(ctx context.Context, siteID uint64) (SiteRecord, error) {
	const q = `SELECT id, domain, base_url, display_name, is_primary, crawl_delay_ms, max_crawl_pages, respect_robots_txt, created_at FROM sites WHERE id = ? LIMIT 1`
	var item SiteRecord
	err := s.db.QueryRowContext(ctx, q, siteID).Scan(
		&item.ID, &item.Domain, &item.BaseURL, &item.DisplayName, &item.IsPrimary,
		&item.CrawlDelayMS, &item.MaxCrawlPages, &item.RespectRobotsTxt, &item.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return SiteRecord{}, ErrNotFound
	}
	if err != nil {
		return SiteRecord{}, fmt.Errorf("query site by id: %w", err)
	}
	return item, nil
}

func (s *MySQLStore) CreateOAuthState(ctx context.Context, stateHash string, userID, siteID uint64, provider, verifierEnc, scopes string, expiresAt time.Time) error {
	const q = `INSERT INTO oauth_states (state_hash, user_id, site_id, provider, code_verifier_enc, scopes_text, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?)`
	if _, err := s.db.ExecContext(ctx, q, stateHash, userID, siteID, provider, verifierEnc, scopes, expiresAt.UTC()); err != nil {
		return fmt.Errorf("insert oauth state: %w", err)
	}
	return nil
}

func (s *MySQLStore) ConsumeOAuthState(ctx context.Context, stateHash string) (OAuthStateRecord, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return OAuthStateRecord{}, fmt.Errorf("begin oauth state tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	const sel = `SELECT id, user_id, site_id, provider, code_verifier_enc, scopes_text, expires_at FROM oauth_states WHERE state_hash = ? AND expires_at > UTC_TIMESTAMP(6) LIMIT 1 FOR UPDATE`
	var rec OAuthStateRecord
	err = tx.QueryRowContext(ctx, sel, stateHash).Scan(
		&rec.ID, &rec.UserID, &rec.SiteID, &rec.Provider, &rec.CodeVerifierEnc, &rec.ScopesText, &rec.ExpiresAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return OAuthStateRecord{}, ErrNotFound
	}
	if err != nil {
		return OAuthStateRecord{}, fmt.Errorf("query oauth state: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM oauth_states WHERE id = ?`, rec.ID); err != nil {
		return OAuthStateRecord{}, fmt.Errorf("delete consumed oauth state: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return OAuthStateRecord{}, fmt.Errorf("commit oauth state tx: %w", err)
	}
	return rec, nil
}

func (s *MySQLStore) UpsertOAuthConnection(ctx context.Context, conn OAuthConnectionRecord, createdBy uint64) error {
	const q = `
		INSERT INTO oauth_connections
			(site_id, provider, account_email, property_uri, scopes_text, access_token_enc, refresh_token_enc, key_version, token_expires_at, status, last_error, created_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE
			account_email = VALUES(account_email),
			property_uri = IF(VALUES(property_uri) <> '', VALUES(property_uri), property_uri),
			scopes_text = VALUES(scopes_text),
			access_token_enc = VALUES(access_token_enc),
			refresh_token_enc = IF(VALUES(refresh_token_enc) <> '', VALUES(refresh_token_enc), refresh_token_enc),
			key_version = VALUES(key_version),
			token_expires_at = VALUES(token_expires_at),
			status = VALUES(status),
			last_error = VALUES(last_error)`
	var exp any
	if conn.TokenExpiresAt != nil {
		exp = conn.TokenExpiresAt.UTC()
	}
	if _, err := s.db.ExecContext(ctx, q,
		conn.SiteID, conn.Provider, conn.AccountEmail, conn.PropertyURI, conn.ScopesText,
		conn.AccessTokenEnc, conn.RefreshTokenEnc, conn.KeyVersion, exp, conn.Status, conn.LastError, createdBy,
	); err != nil {
		return fmt.Errorf("upsert oauth connection: %w", err)
	}
	return nil
}

func (s *MySQLStore) GetOAuthConnection(ctx context.Context, siteID uint64, provider string) (OAuthConnectionRecord, error) {
	const q = `
		SELECT id, site_id, provider, account_email, property_uri, scopes_text, access_token_enc, refresh_token_enc, key_version, token_expires_at, status, last_error, updated_at
		FROM oauth_connections
		WHERE site_id = ? AND provider = ?
		LIMIT 1`
	var rec OAuthConnectionRecord
	var exp sql.NullTime
	err := s.db.QueryRowContext(ctx, q, siteID, provider).Scan(
		&rec.ID, &rec.SiteID, &rec.Provider, &rec.AccountEmail, &rec.PropertyURI, &rec.ScopesText,
		&rec.AccessTokenEnc, &rec.RefreshTokenEnc, &rec.KeyVersion, &exp, &rec.Status, &rec.LastError, &rec.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return OAuthConnectionRecord{}, ErrNotFound
	}
	if err != nil {
		return OAuthConnectionRecord{}, fmt.Errorf("get oauth connection: %w", err)
	}
	if exp.Valid {
		t := exp.Time
		rec.TokenExpiresAt = &t
	}
	return rec, nil
}

func (s *MySQLStore) ListOAuthConnections(ctx context.Context, siteID uint64) ([]OAuthConnectionRecord, error) {
	const q = `
		SELECT id, site_id, provider, account_email, property_uri, scopes_text, token_expires_at, status, last_error, updated_at
		FROM oauth_connections
		WHERE site_id = ?
		ORDER BY provider ASC`
	rows, err := s.db.QueryContext(ctx, q, siteID)
	if err != nil {
		return nil, fmt.Errorf("list oauth connections: %w", err)
	}
	defer rows.Close()

	out := []OAuthConnectionRecord{}
	for rows.Next() {
		var rec OAuthConnectionRecord
		var exp sql.NullTime
		if err := rows.Scan(
			&rec.ID, &rec.SiteID, &rec.Provider, &rec.AccountEmail, &rec.PropertyURI, &rec.ScopesText,
			&exp, &rec.Status, &rec.LastError, &rec.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan oauth connection: %w", err)
		}
		if exp.Valid {
			t := exp.Time
			rec.TokenExpiresAt = &t
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (s *MySQLStore) UpdateOAuthTokens(ctx context.Context, connID uint64, accessEnc, refreshEnc string, expiresAt *time.Time, status, lastError string) error {
	const q = `
		UPDATE oauth_connections
		SET access_token_enc = ?,
			refresh_token_enc = IF(? <> '', ?, refresh_token_enc),
			token_expires_at = ?,
			status = ?,
			last_error = ?
		WHERE id = ?`
	var exp any
	if expiresAt != nil {
		exp = expiresAt.UTC()
	}
	if _, err := s.db.ExecContext(ctx, q, accessEnc, refreshEnc, refreshEnc, exp, status, lastError, connID); err != nil {
		return fmt.Errorf("update oauth tokens: %w", err)
	}
	return nil
}

func (s *MySQLStore) UpdateOAuthProperty(ctx context.Context, siteID uint64, provider, propertyURI string) error {
	var exists int
	if err := s.db.QueryRowContext(ctx, `SELECT 1 FROM oauth_connections WHERE site_id = ? AND provider = ? LIMIT 1`, siteID, provider).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return fmt.Errorf("check oauth connection: %w", err)
	}
	const q = `UPDATE oauth_connections SET property_uri = ? WHERE site_id = ? AND provider = ?`
	if _, err := s.db.ExecContext(ctx, q, propertyURI, siteID, provider); err != nil {
		return fmt.Errorf("update oauth property: %w", err)
	}
	return nil
}

func (s *MySQLStore) UpdateOAuthStatus(ctx context.Context, siteID uint64, provider, status, lastError string) error {
	const q = `UPDATE oauth_connections SET status = ?, last_error = ? WHERE site_id = ? AND provider = ?`
	if _, err := s.db.ExecContext(ctx, q, status, lastError, siteID, provider); err != nil {
		return fmt.Errorf("update oauth status: %w", err)
	}
	return nil
}

func (s *MySQLStore) RevokeOAuthConnection(ctx context.Context, siteID uint64, provider string) error {
	const q = `UPDATE oauth_connections SET access_token_enc = '', refresh_token_enc = '', status = 'revoked', last_error = '' WHERE site_id = ? AND provider = ?`
	if _, err := s.db.ExecContext(ctx, q, siteID, provider); err != nil {
		return fmt.Errorf("revoke oauth connection: %w", err)
	}
	return nil
}

func (s *MySQLStore) GetSyncCursor(ctx context.Context, siteID uint64, provider, cursorKey string) (SyncCursorRecord, error) {
	const q = `SELECT id, site_id, provider, cursor_key, last_synced_date, last_status, last_error, updated_at FROM sync_cursors WHERE site_id = ? AND provider = ? AND cursor_key = ? LIMIT 1`
	var rec SyncCursorRecord
	var d sql.NullTime
	err := s.db.QueryRowContext(ctx, q, siteID, provider, cursorKey).Scan(
		&rec.ID, &rec.SiteID, &rec.Provider, &rec.CursorKey, &d, &rec.LastStatus, &rec.LastError, &rec.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return SyncCursorRecord{}, ErrNotFound
	}
	if err != nil {
		return SyncCursorRecord{}, fmt.Errorf("get sync cursor: %w", err)
	}
	if d.Valid {
		t := d.Time
		rec.LastSyncedDate = &t
	}
	return rec, nil
}

func (s *MySQLStore) UpsertSyncCursor(ctx context.Context, siteID uint64, provider, cursorKey string, lastSynced *time.Time, status, lastError string) error {
	const q = `
		INSERT INTO sync_cursors (site_id, provider, cursor_key, last_synced_date, last_status, last_error)
		VALUES (?, ?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE
			last_synced_date = COALESCE(VALUES(last_synced_date), last_synced_date),
			last_status = VALUES(last_status),
			last_error = VALUES(last_error)`
	var d any
	if lastSynced != nil {
		d = lastSynced.UTC().Format("2006-01-02")
	}
	if len(lastError) > 512 {
		lastError = lastError[:512]
	}
	if _, err := s.db.ExecContext(ctx, q, siteID, provider, cursorKey, d, status, lastError); err != nil {
		return fmt.Errorf("upsert sync cursor: %w", err)
	}
	return nil
}

func (s *MySQLStore) IncrementAPIQuota(ctx context.Context, provider string, siteID uint64, quotaDate time.Time, reqDelta, tokenDelta uint32, rateLimited bool) error {
	const q = `
		INSERT INTO api_quota_usage (provider, site_id, quota_date, requests_count, tokens_used, last_rate_limit_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE
			requests_count = requests_count + VALUES(requests_count),
			tokens_used = tokens_used + VALUES(tokens_used),
			last_rate_limit_at = COALESCE(VALUES(last_rate_limit_at), last_rate_limit_at)`
	var rlAt any
	if rateLimited {
		rlAt = time.Now().UTC()
	}
	if _, err := s.db.ExecContext(ctx, q, provider, siteID, quotaDate.UTC().Format("2006-01-02"), reqDelta, tokenDelta, rlAt); err != nil {
		return fmt.Errorf("increment api quota: %w", err)
	}
	return nil
}

func (s *MySQLStore) GetAPIQuotaUsage(ctx context.Context, provider string, siteID uint64, quotaDate time.Time) (APIQuotaRecord, error) {
	const q = `SELECT provider, site_id, quota_date, requests_count, tokens_used FROM api_quota_usage WHERE provider = ? AND site_id = ? AND quota_date = ? LIMIT 1`
	var rec APIQuotaRecord
	err := s.db.QueryRowContext(ctx, q, provider, siteID, quotaDate.UTC().Format("2006-01-02")).Scan(
		&rec.Provider, &rec.SiteID, &rec.QuotaDate, &rec.RequestsCount, &rec.TokensUsed,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return APIQuotaRecord{Provider: provider, SiteID: siteID, QuotaDate: quotaDate}, nil
	}
	if err != nil {
		return APIQuotaRecord{}, fmt.Errorf("get api quota usage: %w", err)
	}
	return rec, nil
}

func (s *MySQLStore) UpsertGSCDailyMetrics(ctx context.Context, siteID uint64, rows []GSCDailyMetricInput) error {
	if len(rows) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin gsc metrics tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	const q = `
		INSERT INTO gsc_daily_metrics
			(site_id, metric_date, query_text, query_hash, page_url, page_url_hash, country, device, clicks, impressions, ctr, position, synced_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, UTC_TIMESTAMP(6))
		ON DUPLICATE KEY UPDATE
			clicks = VALUES(clicks),
			impressions = VALUES(impressions),
			ctr = VALUES(ctr),
			position = VALUES(position),
			synced_at = UTC_TIMESTAMP(6)`
	stmt, err := tx.PrepareContext(ctx, q)
	if err != nil {
		return fmt.Errorf("prepare gsc metrics insert: %w", err)
	}
	defer stmt.Close()

	for _, row := range rows {
		qText := row.QueryText
		if len(qText) > 512 {
			qText = qText[:512]
		}
		pURL := row.PageURL
		if len(pURL) > 2048 {
			pURL = pURL[:2048]
		}
		country := row.Country
		if len(country) > 8 {
			country = country[:8]
		}
		device := row.Device
		if len(device) > 32 {
			device = device[:32]
		}
		qHash := crypto.HashTokenSHA256(qText)
		pHash := crypto.HashTokenSHA256(pURL)
		if _, err := stmt.ExecContext(ctx,
			siteID, row.MetricDate.UTC().Format("2006-01-02"),
			qText, qHash, pURL, pHash, country, device,
			row.Clicks, row.Impressions, row.CTR, row.Position,
		); err != nil {
			return fmt.Errorf("upsert gsc row: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit gsc metrics tx: %w", err)
	}
	return nil
}

func (s *MySQLStore) QueryGSCAnalytics(ctx context.Context, siteID uint64, startDate, endDate time.Time, limit int) (GSCAnalyticsReport, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	startStr := startDate.UTC().Format("2006-01-02")
	endStr := endDate.UTC().Format("2006-01-02")

	report := GSCAnalyticsReport{
		Daily:     []GSCAnalyticsRow{},
		Queries:   []GSCAnalyticsRow{},
		Pages:     []GSCAnalyticsRow{},
		Countries: []GSCAnalyticsRow{},
		Devices:   []GSCAnalyticsRow{},
	}

	const totalsQ = `
		SELECT
			COALESCE(SUM(clicks), 0),
			COALESCE(SUM(impressions), 0),
			COALESCE(SUM(position * GREATEST(impressions, 1)) / NULLIF(SUM(GREATEST(impressions, 1)), 0), 0)
		FROM gsc_daily_metrics
		WHERE site_id = ? AND metric_date BETWEEN ? AND ?`
	if err := s.db.QueryRowContext(ctx, totalsQ, siteID, startStr, endStr).Scan(
		&report.Totals.Clicks, &report.Totals.Impressions, &report.Totals.AvgPosition,
	); err != nil {
		return GSCAnalyticsReport{}, fmt.Errorf("query gsc totals: %w", err)
	}
	if report.Totals.Impressions > 0 {
		report.Totals.CTR = float64(report.Totals.Clicks) / float64(report.Totals.Impressions)
	}

	var err error
	if report.Daily, err = s.queryGSCGroup(ctx,
		`SELECT DATE_FORMAT(metric_date, '%Y-%m-%d') AS k, SUM(clicks), SUM(impressions),
		 COALESCE(SUM(position * GREATEST(impressions, 1)) / NULLIF(SUM(GREATEST(impressions, 1)), 0), 0)
		 FROM gsc_daily_metrics WHERE site_id = ? AND metric_date BETWEEN ? AND ?
		 GROUP BY metric_date ORDER BY metric_date ASC LIMIT ?`,
		siteID, startStr, endStr, 90,
	); err != nil {
		return GSCAnalyticsReport{}, err
	}

	if report.Queries, err = s.queryGSCGroup(ctx,
		`SELECT query_text AS k, SUM(clicks), SUM(impressions),
		 COALESCE(SUM(position * GREATEST(impressions, 1)) / NULLIF(SUM(GREATEST(impressions, 1)), 0), 0)
		 FROM gsc_daily_metrics WHERE site_id = ? AND metric_date BETWEEN ? AND ? AND query_text <> ''
		 GROUP BY query_hash, query_text ORDER BY SUM(impressions) DESC, SUM(clicks) DESC LIMIT ?`,
		siteID, startStr, endStr, limit,
	); err != nil {
		return GSCAnalyticsReport{}, err
	}

	if report.Pages, err = s.queryGSCGroup(ctx,
		`SELECT page_url AS k, SUM(clicks), SUM(impressions),
		 COALESCE(SUM(position * GREATEST(impressions, 1)) / NULLIF(SUM(GREATEST(impressions, 1)), 0), 0)
		 FROM gsc_daily_metrics WHERE site_id = ? AND metric_date BETWEEN ? AND ? AND page_url <> ''
		 GROUP BY page_url_hash, page_url ORDER BY SUM(impressions) DESC, SUM(clicks) DESC LIMIT ?`,
		siteID, startStr, endStr, limit,
	); err != nil {
		return GSCAnalyticsReport{}, err
	}

	if report.Countries, err = s.queryGSCGroup(ctx,
		`SELECT country AS k, SUM(clicks), SUM(impressions),
		 COALESCE(SUM(position * GREATEST(impressions, 1)) / NULLIF(SUM(GREATEST(impressions, 1)), 0), 0)
		 FROM gsc_daily_metrics WHERE site_id = ? AND metric_date BETWEEN ? AND ? AND country <> ''
		 GROUP BY country ORDER BY SUM(impressions) DESC LIMIT ?`,
		siteID, startStr, endStr, 30,
	); err != nil {
		return GSCAnalyticsReport{}, err
	}

	if report.Devices, err = s.queryGSCGroup(ctx,
		`SELECT device AS k, SUM(clicks), SUM(impressions),
		 COALESCE(SUM(position * GREATEST(impressions, 1)) / NULLIF(SUM(GREATEST(impressions, 1)), 0), 0)
		 FROM gsc_daily_metrics WHERE site_id = ? AND metric_date BETWEEN ? AND ? AND device <> ''
		 GROUP BY device ORDER BY SUM(impressions) DESC LIMIT ?`,
		siteID, startStr, endStr, 10,
	); err != nil {
		return GSCAnalyticsReport{}, err
	}

	return report, nil
}

func (s *MySQLStore) queryGSCGroup(ctx context.Context, query string, siteID uint64, startStr, endStr string, limit int) ([]GSCAnalyticsRow, error) {
	rows, err := s.db.QueryContext(ctx, query, siteID, startStr, endStr, limit)
	if err != nil {
		return nil, fmt.Errorf("query gsc group: %w", err)
	}
	defer rows.Close()

	out := []GSCAnalyticsRow{}
	for rows.Next() {
		var r GSCAnalyticsRow
		if err := rows.Scan(&r.Key, &r.Clicks, &r.Impressions, &r.AvgPosition); err != nil {
			return nil, fmt.Errorf("scan gsc group row: %w", err)
		}
		if r.Impressions > 0 {
			r.CTR = float64(r.Clicks) / float64(r.Impressions)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *MySQLStore) UpsertGSCSitemap(ctx context.Context, rec GSCSitemapRecord) error {
	const q = `
		INSERT INTO gsc_sitemaps
			(site_id, feed_path, feed_hash, is_pending, is_sitemap_index, warnings_count, errors_count, last_submitted_at, last_downloaded_at, synced_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, UTC_TIMESTAMP(6))
		ON DUPLICATE KEY UPDATE
			is_pending = VALUES(is_pending),
			is_sitemap_index = VALUES(is_sitemap_index),
			warnings_count = VALUES(warnings_count),
			errors_count = VALUES(errors_count),
			last_submitted_at = VALUES(last_submitted_at),
			last_downloaded_at = VALUES(last_downloaded_at),
			synced_at = UTC_TIMESTAMP(6)`
	var sub, dl any
	if rec.LastSubmittedAt != nil {
		sub = rec.LastSubmittedAt.UTC()
	}
	if rec.LastDownloadedAt != nil {
		dl = rec.LastDownloadedAt.UTC()
	}
	feedHash := crypto.HashTokenSHA256(rec.FeedPath)
	if _, err := s.db.ExecContext(ctx, q,
		rec.SiteID, rec.FeedPath, feedHash, rec.IsPending, rec.IsSitemapIndex,
		rec.WarningsCount, rec.ErrorsCount, sub, dl,
	); err != nil {
		return fmt.Errorf("upsert gsc sitemap: %w", err)
	}
	return nil
}

func (s *MySQLStore) ListGSCSitemaps(ctx context.Context, siteID uint64) ([]GSCSitemapRecord, error) {
	const q = `SELECT id, site_id, feed_path, is_pending, is_sitemap_index, warnings_count, errors_count, last_submitted_at, last_downloaded_at, synced_at FROM gsc_sitemaps WHERE site_id = ? ORDER BY feed_path ASC`
	rows, err := s.db.QueryContext(ctx, q, siteID)
	if err != nil {
		return nil, fmt.Errorf("list gsc sitemaps: %w", err)
	}
	defer rows.Close()

	out := []GSCSitemapRecord{}
	for rows.Next() {
		var r GSCSitemapRecord
		var sub, dl sql.NullTime
		if err := rows.Scan(
			&r.ID, &r.SiteID, &r.FeedPath, &r.IsPending, &r.IsSitemapIndex,
			&r.WarningsCount, &r.ErrorsCount, &sub, &dl, &r.SyncedAt,
		); err != nil {
			return nil, fmt.Errorf("scan gsc sitemap: %w", err)
		}
		if sub.Valid {
			t := sub.Time
			r.LastSubmittedAt = &t
		}
		if dl.Valid {
			t := dl.Time
			r.LastDownloadedAt = &t
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *MySQLStore) UpsertGSCURLInspection(ctx context.Context, rec GSCURLInspectionRecord) error {
	const q = `
		INSERT INTO gsc_url_inspections
			(site_id, inspected_url, url_hash, verdict, coverage_state, indexing_state, robots_txt_state, page_fetch_state, google_canonical, user_canonical, last_crawl_time, raw_json, inspected_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, UTC_TIMESTAMP(6))
		ON DUPLICATE KEY UPDATE
			verdict = VALUES(verdict),
			coverage_state = VALUES(coverage_state),
			indexing_state = VALUES(indexing_state),
			robots_txt_state = VALUES(robots_txt_state),
			page_fetch_state = VALUES(page_fetch_state),
			google_canonical = VALUES(google_canonical),
			user_canonical = VALUES(user_canonical),
			last_crawl_time = VALUES(last_crawl_time),
			raw_json = VALUES(raw_json),
			inspected_at = UTC_TIMESTAMP(6)`
	var crawl any
	if rec.LastCrawlTime != nil {
		crawl = rec.LastCrawlTime.UTC()
	}
	var raw any
	if rec.RawJSON != "" {
		raw = rec.RawJSON
	}
	urlHash := crypto.HashTokenSHA256(rec.InspectedURL)
	if _, err := s.db.ExecContext(ctx, q,
		rec.SiteID, rec.InspectedURL, urlHash, rec.Verdict, rec.CoverageState,
		rec.IndexingState, rec.RobotsTxtState, rec.PageFetchState, rec.GoogleCanonical,
		rec.UserCanonical, crawl, raw,
	); err != nil {
		return fmt.Errorf("upsert gsc url inspection: %w", err)
	}
	return nil
}

func (s *MySQLStore) ListGSCURLInspections(ctx context.Context, siteID uint64, limit int) ([]GSCURLInspectionRecord, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	const q = `SELECT id, site_id, inspected_url, verdict, coverage_state, indexing_state, robots_txt_state, page_fetch_state, google_canonical, user_canonical, last_crawl_time, inspected_at FROM gsc_url_inspections WHERE site_id = ? ORDER BY inspected_at DESC LIMIT ?`
	rows, err := s.db.QueryContext(ctx, q, siteID, limit)
	if err != nil {
		return nil, fmt.Errorf("list gsc url inspections: %w", err)
	}
	defer rows.Close()

	out := []GSCURLInspectionRecord{}
	for rows.Next() {
		var r GSCURLInspectionRecord
		var crawl sql.NullTime
		if err := rows.Scan(
			&r.ID, &r.SiteID, &r.InspectedURL, &r.Verdict, &r.CoverageState, &r.IndexingState,
			&r.RobotsTxtState, &r.PageFetchState, &r.GoogleCanonical, &r.UserCanonical, &crawl, &r.InspectedAt,
		); err != nil {
			return nil, fmt.Errorf("scan gsc url inspection: %w", err)
		}
		if crawl.Valid {
			t := crawl.Time
			r.LastCrawlTime = &t
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *MySQLStore) UpsertGA4DailyMetrics(ctx context.Context, siteID uint64, rows []GA4MetricInput) error {
	if len(rows) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin ga4 metrics tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	const q = `
		INSERT INTO ga4_daily_metrics
			(site_id, metric_date, landing_page, landing_page_hash, channel_group, sessions, engaged_sessions, engagement_rate, conversions, synced_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, UTC_TIMESTAMP(6))
		ON DUPLICATE KEY UPDATE
			sessions = VALUES(sessions),
			engaged_sessions = VALUES(engaged_sessions),
			engagement_rate = VALUES(engagement_rate),
			conversions = VALUES(conversions),
			synced_at = UTC_TIMESTAMP(6)`
	stmt, err := tx.PrepareContext(ctx, q)
	if err != nil {
		return fmt.Errorf("prepare ga4 metrics insert: %w", err)
	}
	defer stmt.Close()

	for _, row := range rows {
		lp := row.LandingPage
		if len(lp) > 1024 {
			lp = lp[:1024]
		}
		cg := row.ChannelGroup
		if len(cg) > 128 {
			cg = cg[:128]
		}
		lpHash := crypto.HashTokenSHA256(lp)
		if _, err := stmt.ExecContext(ctx,
			siteID, row.MetricDate.UTC().Format("2006-01-02"), lp, lpHash, cg,
			row.Sessions, row.EngagedSessions, row.EngagementRate, row.Conversions,
		); err != nil {
			return fmt.Errorf("upsert ga4 row: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit ga4 metrics tx: %w", err)
	}
	return nil
}

func (s *MySQLStore) QueryGA4OrganicPages(ctx context.Context, siteID uint64, startDate, endDate time.Time, limit int) ([]GA4LandingPageSummary, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	const q = `
		SELECT landing_page, channel_group, SUM(sessions), SUM(engaged_sessions),
			COALESCE(SUM(engaged_sessions) / NULLIF(SUM(sessions), 0), 0),
			SUM(conversions)
		FROM ga4_daily_metrics
		WHERE site_id = ? AND metric_date BETWEEN ? AND ?
		GROUP BY landing_page_hash, landing_page, channel_group
		ORDER BY SUM(sessions) DESC
		LIMIT ?`
	rows, err := s.db.QueryContext(ctx, q, siteID, startDate.UTC().Format("2006-01-02"), endDate.UTC().Format("2006-01-02"), limit)
	if err != nil {
		return nil, fmt.Errorf("query ga4 organic pages: %w", err)
	}
	defer rows.Close()

	out := []GA4LandingPageSummary{}
	for rows.Next() {
		var r GA4LandingPageSummary
		if err := rows.Scan(&r.LandingPage, &r.ChannelGroup, &r.Sessions, &r.EngagedSessions, &r.EngagementRate, &r.Conversions); err != nil {
			return nil, fmt.Errorf("scan ga4 landing page: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *MySQLStore) UpsertGBPLocation(ctx context.Context, rec GBPLocationRecord) error {
	// Update existing by site_id + location_resource_id, or insert if absent.
	const sel = `SELECT id FROM gbp_locations WHERE site_id = ? AND location_resource_id = ? LIMIT 1`
	var existingID uint64
	err := s.db.QueryRowContext(ctx, sel, rec.SiteID, rec.LocationResourceID).Scan(&existingID)
	var meta any
	if rec.MetadataJSON != "" {
		meta = rec.MetadataJSON
	}
	var synced any
	if rec.LastSyncedAt != nil {
		synced = rec.LastSyncedAt.UTC()
	}

	if errors.Is(err, sql.ErrNoRows) {
		const ins = `INSERT INTO gbp_locations (site_id, location_name, location_resource_id, verification_status, api_access_status, metadata_json, last_synced_at) VALUES (?, ?, ?, ?, ?, ?, ?)`
		if _, insErr := s.db.ExecContext(ctx, ins, rec.SiteID, rec.LocationName, rec.LocationResourceID, rec.VerificationStatus, rec.APIAccessStatus, meta, synced); insErr != nil {
			return fmt.Errorf("insert gbp location: %w", insErr)
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("check gbp location: %w", err)
	}
	const upd = `UPDATE gbp_locations SET location_name = ?, verification_status = ?, api_access_status = ?, metadata_json = ?, last_synced_at = ? WHERE id = ?`
	if _, updErr := s.db.ExecContext(ctx, upd, rec.LocationName, rec.VerificationStatus, rec.APIAccessStatus, meta, synced, existingID); updErr != nil {
		return fmt.Errorf("update gbp location: %w", updErr)
	}
	return nil
}

func (s *MySQLStore) ListGBPLocations(ctx context.Context, siteID uint64) ([]GBPLocationRecord, error) {
	const q = `SELECT id, site_id, location_name, location_resource_id, verification_status, api_access_status, COALESCE(CAST(metadata_json AS CHAR), ''), last_synced_at FROM gbp_locations WHERE site_id = ? ORDER BY id ASC`
	rows, err := s.db.QueryContext(ctx, q, siteID)
	if err != nil {
		return nil, fmt.Errorf("list gbp locations: %w", err)
	}
	defer rows.Close()

	out := []GBPLocationRecord{}
	for rows.Next() {
		var r GBPLocationRecord
		var synced sql.NullTime
		if err := rows.Scan(&r.ID, &r.SiteID, &r.LocationName, &r.LocationResourceID, &r.VerificationStatus, &r.APIAccessStatus, &r.MetadataJSON, &synced); err != nil {
			return nil, fmt.Errorf("scan gbp location: %w", err)
		}
		if synced.Valid {
			t := synced.Time
			r.LastSyncedAt = &t
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
