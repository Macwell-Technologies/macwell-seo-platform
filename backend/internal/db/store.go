package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/auth"
)

var (
	// ErrNotFound indicates the requested record does not exist.
	ErrNotFound = errors.New("record not found")
	// ErrConflict indicates a uniqueness violation such as duplicate email or domain.
	ErrConflict = errors.New("record conflict")
)

// UserRecord represents a row in the users table.
type UserRecord struct {
	ID           uint64
	Email        string
	Name         string
	PasswordHash string
	Role         string
	IsActive     bool
	LastLoginAt  *time.Time
	CreatedAt    time.Time
}

// SessionRecord stores a session lookup result joined with user fields.
type SessionRecord struct {
	ID        uint64
	User      auth.AuthenticatedUser
	ExpiresAt time.Time
}

// SiteRecord represents a monitored website property.
type SiteRecord struct {
	ID               uint64    `json:"id"`
	Domain           string    `json:"domain"`
	BaseURL          string    `json:"base_url"`
	DisplayName      string    `json:"display_name"`
	IsPrimary        bool      `json:"is_primary"`
	CrawlDelayMS     uint32    `json:"crawl_delay_ms"`
	MaxCrawlPages    uint32    `json:"max_crawl_pages"`
	RespectRobotsTxt bool      `json:"respect_robots_txt"`
	CreatedAt        time.Time `json:"created_at"`
}

// OverviewMetrics holds genuine database counts without synthetic data.
type OverviewMetrics struct {
	SitesCount            int64 `json:"sites_count"`
	ConnectedIntegrations int64 `json:"connected_integrations"`
	CrawlRunsCount        int64 `json:"crawl_runs_count"`
	OpenIssuesCount       int64 `json:"open_issues_count"`
	KeywordsCount         int64 `json:"keywords_count"`
	PendingProposalsCount int64 `json:"pending_proposals_count"`
	AutoPublishEnabled    bool  `json:"auto_publish_enabled"`
}

// ActivityLogRecord represents an entry in activity_logs.
type ActivityLogRecord struct {
	ID          uint64    `json:"id"`
	ActorUserID *uint64   `json:"actor_user_id,omitempty"`
	SiteID      *uint64   `json:"site_id,omitempty"`
	Action      string    `json:"action"`
	EntityType  string    `json:"entity_type"`
	EntityID    string    `json:"entity_id"`
	IPAddress   string    `json:"ip_address"`
	DetailsJSON string    `json:"details_json,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

// Store defines the persistence contract required by API handlers and services.
type Store interface {
	Ping(ctx context.Context) error
	GetUserByEmail(ctx context.Context, email string) (UserRecord, error)
	CreateUser(ctx context.Context, email, name, passwordHash, role string) (UserRecord, error)
	CountUsers(ctx context.Context) (int64, error)
	UpdateUserLastLogin(ctx context.Context, userID uint64, at time.Time) error
	CreateSession(ctx context.Context, userID uint64, tokenHash, userAgent, ipAddr string, expiresAt time.Time) error
	GetSessionByTokenHash(ctx context.Context, tokenHash string) (SessionRecord, error)
	DeleteSessionByTokenHash(ctx context.Context, tokenHash string) error
	ListSites(ctx context.Context) ([]SiteRecord, error)
	GetSiteByID(ctx context.Context, siteID uint64) (SiteRecord, error)
	CreateSite(ctx context.Context, domain, baseURL, displayName string, isPrimary bool, createdBy uint64) (SiteRecord, error)
	GetOverviewMetrics(ctx context.Context) (OverviewMetrics, error)
	InsertActivityLog(ctx context.Context, actorUserID, siteID *uint64, action, entityType, entityID, ipAddr, detailsJSON string) error
	ListActivityLogs(ctx context.Context, limit int) ([]ActivityLogRecord, error)

	CreateOAuthState(ctx context.Context, stateHash string, userID, siteID uint64, provider, verifierEnc, scopes string, expiresAt time.Time) error
	ConsumeOAuthState(ctx context.Context, stateHash string) (OAuthStateRecord, error)
	UpsertOAuthConnection(ctx context.Context, conn OAuthConnectionRecord, createdBy uint64) error
	GetOAuthConnection(ctx context.Context, siteID uint64, provider string) (OAuthConnectionRecord, error)
	ListOAuthConnections(ctx context.Context, siteID uint64) ([]OAuthConnectionRecord, error)
	UpdateOAuthTokens(ctx context.Context, connID uint64, accessEnc, refreshEnc string, expiresAt *time.Time, status, lastError string) error
	UpdateOAuthProperty(ctx context.Context, siteID uint64, provider, propertyURI string) error
	UpdateOAuthStatus(ctx context.Context, siteID uint64, provider, status, lastError string) error
	RevokeOAuthConnection(ctx context.Context, siteID uint64, provider string) error
	GetSyncCursor(ctx context.Context, siteID uint64, provider, cursorKey string) (SyncCursorRecord, error)
	UpsertSyncCursor(ctx context.Context, siteID uint64, provider, cursorKey string, lastSynced *time.Time, status, lastError string) error
	IncrementAPIQuota(ctx context.Context, provider string, siteID uint64, quotaDate time.Time, reqDelta, tokenDelta uint32, rateLimited bool) error
	GetAPIQuotaUsage(ctx context.Context, provider string, siteID uint64, quotaDate time.Time) (APIQuotaRecord, error)
	UpsertGSCDailyMetrics(ctx context.Context, siteID uint64, rows []GSCDailyMetricInput) error
	QueryGSCAnalytics(ctx context.Context, siteID uint64, startDate, endDate time.Time, limit int) (GSCAnalyticsReport, error)
	UpsertGSCSitemap(ctx context.Context, rec GSCSitemapRecord) error
	ListGSCSitemaps(ctx context.Context, siteID uint64) ([]GSCSitemapRecord, error)
	UpsertGSCURLInspection(ctx context.Context, rec GSCURLInspectionRecord) error
	ListGSCURLInspections(ctx context.Context, siteID uint64, limit int) ([]GSCURLInspectionRecord, error)
	UpsertGA4DailyMetrics(ctx context.Context, siteID uint64, rows []GA4MetricInput) error
	QueryGA4OrganicPages(ctx context.Context, siteID uint64, startDate, endDate time.Time, limit int) ([]GA4LandingPageSummary, error)
	UpsertGBPLocation(ctx context.Context, rec GBPLocationRecord) error
	ListGBPLocations(ctx context.Context, siteID uint64) ([]GBPLocationRecord, error)

	// Phase 4: Crawler persistence
	CreateCrawlRun(ctx context.Context, in CrawlRunInput) (CrawlRunRecord, error)
	GetCrawlRun(ctx context.Context, runID uint64) (CrawlRunRecord, error)
	ListCrawlRuns(ctx context.Context, siteID uint64, limit, offset int) ([]CrawlRunRecord, int64, error)
	GetLatestCompletedCrawlRun(ctx context.Context, siteID uint64) (CrawlRunRecord, error)
	UpdateCrawlRunProgress(ctx context.Context, runID uint64, status string, pagesCrawled, urlsDiscovered, pagesFailed, sitemapURLs, issuesFound uint32, errMsg string, startedAt, finishedAt *time.Time) error
	UpdateCrawlRunConfig(ctx context.Context, runID uint64, configJSON string) error
	RequestCancelCrawlRun(ctx context.Context, runID uint64) error
	IsCrawlCancelRequested(ctx context.Context, runID uint64) (bool, error)
	ListInterruptedCrawlRuns(ctx context.Context) ([]CrawlRunRecord, error)
	EnqueueCrawlURLs(ctx context.Context, crawlRunID uint64, items []CrawlQueueItemInput) error
	ClaimNextCrawlURLs(ctx context.Context, crawlRunID uint64, limit int) ([]CrawlQueueRecord, error)
	MarkCrawlQueueURL(ctx context.Context, id uint64, status, errMsg string) error
	UpsertCrawledPage(ctx context.Context, in CrawledPageInput) (uint64, error)
	ReplacePageLinksAndAssets(ctx context.Context, crawlRunID, pageID uint64, links []CrawlLinkInput, assets []CrawlAssetInput, structuredData []StructuredDataInput) error
	UpdatePageInboundCounts(ctx context.Context, crawlRunID uint64) error
	ListCrawledPages(ctx context.Context, crawlRunID uint64, statusFilter, search string, limit, offset int) ([]CrawledPageRecord, int64, error)
	ListAllCrawledPagesForRun(ctx context.Context, crawlRunID uint64) ([]CrawledPageRecord, error)
	ListCrawlLinksForRun(ctx context.Context, crawlRunID uint64) ([]CrawlLinkRecord, error)
	ListCrawlAssetsForRun(ctx context.Context, crawlRunID uint64) ([]CrawlAssetRecord, error)
	ListStructuredDataForRun(ctx context.Context, crawlRunID uint64) ([]StructuredDataRecord, error)

	// Phase 4: Technical SEO audit & findings lifecycle
	ListSEOIssuesForSite(ctx context.Context, siteID uint64) ([]SEOFindingRecord, error)
	ApplySEOAuditResults(ctx context.Context, in AuditSaveInput) (SEOAuditRunRecord, error)
	GetLatestSEOAuditRun(ctx context.Context, siteID uint64) (SEOAuditRunRecord, error)
	ListRecentSEOAuditRuns(ctx context.Context, siteID uint64, limit int) ([]SEOAuditRunRecord, error)
	ListSEORuleResults(ctx context.Context, auditRunID uint64) ([]SEORuleResultRecord, error)
	ListSEOFindings(ctx context.Context, filter SEOFindingFilter) ([]SEOFindingRecord, int64, error)
	GetSEOFindingByID(ctx context.Context, findingID uint64) (SEOFindingRecord, error)
	UpdateSEOFindingStatus(ctx context.Context, findingID uint64, status string) error

	// Phase 4: Keyword intelligence, PageSpeed v5, unified opportunities & competitors
	ListServicePillars(ctx context.Context) ([]ServicePillarRecord, error)
	QueryGSCQueryPageStats(ctx context.Context, siteID uint64, startDate, endDate time.Time) ([]GSCQueryPageStat, error)
	SaveKeywordIntelligence(ctx context.Context, siteID uint64, tracked []TrackedKeywordInput, opps []KeywordOpportunityInput, assocs []KeywordPageAssociationInput) error
	ListKeywordOpportunities(ctx context.Context, filter KeywordOppFilter) ([]KeywordOpportunityRecord, int64, error)
	ListKeywordPageAssociations(ctx context.Context, siteID uint64, query string, limit int) ([]KeywordPageAssociationRecord, error)
	UpdateKeywordOpportunityStatus(ctx context.Context, id uint64, status string) error
	GetLatestCachedPageSpeedAudit(ctx context.Context, siteID uint64, pageURL, strategy string, maxAge time.Duration) (PageSpeedAuditRecord, error)
	SavePageSpeedAudit(ctx context.Context, rec PageSpeedAuditRecord) (PageSpeedAuditRecord, error)
	ListPageSpeedAudits(ctx context.Context, siteID uint64, pageURL, strategy string, limit, offset int) ([]PageSpeedAuditRecord, int64, error)
	SaveSEOOpportunities(ctx context.Context, siteID uint64, opps []SEOOpportunityInput) error
	ListSEOOpportunities(ctx context.Context, filter SEOOpportunityFilter) ([]SEOOpportunityRecord, int64, error)
	GetSEOOpportunityByID(ctx context.Context, id uint64) (SEOOpportunityRecord, error)
	UpdateSEOOpportunityStatus(ctx context.Context, id uint64, status string) error
	UpsertCompetitorSnapshot(ctx context.Context, rec CompetitorSnapshotRecord) (CompetitorSnapshotRecord, error)
	ListCompetitorSnapshots(ctx context.Context, siteID uint64, limit int) ([]CompetitorSnapshotRecord, error)

	// Phase 5: Autonomous SEO Agent persistence
	GetOrCreateAgentConfig(ctx context.Context, siteID uint64, def AgentConfigInput) (AgentConfigRecord, error)
	UpdateAgentConfig(ctx context.Context, siteID uint64, patch AgentConfigUpdate, updatedBy uint64) (AgentConfigRecord, error)
	SeedAgentScheduledJobs(ctx context.Context, siteID uint64, jobs []AgentScheduledJobInput) error
	ListAgentScheduledJobs(ctx context.Context, siteID uint64) ([]AgentScheduledJobRecord, error)
	GetAgentScheduledJob(ctx context.Context, id uint64) (AgentScheduledJobRecord, error)
	SetAgentJobEnabled(ctx context.Context, id uint64, enabled bool) error
	ClaimDueAgentJobs(ctx context.Context, workerID string, now time.Time, lease time.Duration, limit int) ([]AgentScheduledJobRecord, error)
	TryLockAgentJobByKey(ctx context.Context, siteID uint64, jobKey, workerID string, lease time.Duration) (AgentScheduledJobRecord, bool, error)
	CreateAgentJobExecution(ctx context.Context, in AgentJobExecutionInput) (AgentJobExecutionRecord, error)
	FinishAgentJobExecution(ctx context.Context, execID, jobID uint64, status string, nextRunAt time.Time, summaryJSON, notes, errMsg string, durationMS uint32) error
	ListAgentJobExecutions(ctx context.Context, siteID uint64, limit int) ([]AgentJobExecutionRecord, error)
	CreateAgentPlan(ctx context.Context, in AgentPlanInput) (AgentPlanRecord, error)
	ListAgentPlans(ctx context.Context, siteID uint64, limit int) ([]AgentPlanRecord, error)
	EnqueueAgentTask(ctx context.Context, in AgentTaskInput) (AgentTaskRecord, bool, error)
	ClaimDueAgentTasks(ctx context.Context, workerID string, now time.Time, lease time.Duration, limit int) ([]AgentTaskRecord, error)
	RecoverExpiredAgentLocks(ctx context.Context, now time.Time) (int64, error)
	ListAgentTasks(ctx context.Context, filter AgentTaskFilter) ([]AgentTaskRecord, int64, error)
	GetAgentTaskByID(ctx context.Context, id uint64) (AgentTaskRecord, error)
	HasRecentTaskByIdempotency(ctx context.Context, siteID uint64, key string, cooldown time.Duration) (bool, string, error)
	RecordTaskAttemptStart(ctx context.Context, taskID uint64, attempt uint8, workerID string) (uint64, error)
	FinishTaskAttemptAndUpdateTask(ctx context.Context, attemptID, taskID uint64, attemptStatus, taskStatus string, backoffSec uint32, nextAttempt *time.Time, errMsg, detailsJSON string) error
	UpdateAgentTaskStatus(ctx context.Context, taskID uint64, status, lastError string) error
	ListAgentTaskAttempts(ctx context.Context, taskID uint64) ([]AgentTaskAttemptRecord, error)
	CreateAgentApproval(ctx context.Context, in AgentApprovalInput) (AgentApprovalRecord, error)
	GetAgentApprovalByID(ctx context.Context, id uint64) (AgentApprovalRecord, error)
	ListAgentApprovals(ctx context.Context, siteID uint64, status string, limit int) ([]AgentApprovalRecord, error)
	DecideAgentApproval(ctx context.Context, id uint64, approved bool, userID uint64, note string) (AgentApprovalRecord, error)
	ConsumeApprovedNonce(ctx context.Context, approvalID uint64, nonce string) (bool, error)
	InsertAgentDecision(ctx context.Context, in AgentDecisionInput) error
	ListAgentDecisions(ctx context.Context, siteID uint64, limit int) ([]AgentDecisionRecord, error)
	CreateGitHubChange(ctx context.Context, in GitHubChangeInput) (GitHubChangeRecord, error)
	UpdateGitHubChangeVerification(ctx context.Context, id uint64, ciStatus, deployStatus, notes, afterSnapshotJSON string, verifiedAt *time.Time) error
	UpdateGitHubChangeMerged(ctx context.Context, id uint64, mergedSHA, deployStatus, notes string) error
	ListGitHubChanges(ctx context.Context, siteID uint64, limit int) ([]GitHubChangeRecord, error)
	CountRecentGitHubChanges(ctx context.Context, siteID uint64, since time.Time) (int64, error)
	CreateChangeImpact(ctx context.Context, in ChangeImpactInput) (ChangeImpactRecord, error)
	ListChangeImpacts(ctx context.Context, siteID uint64, limit int) ([]ChangeImpactRecord, error)
	UpdateChangeImpactEvaluation(ctx context.Context, id uint64, observedJSON, gscBeforeJSON, gscAfterJSON string, regressed bool, outcome, notes string) error
	RecordLLMUsage(ctx context.Context, in LLMUsageInput) error
	GetDailyLLMUsageSummary(ctx context.Context, usageDate time.Time) (LLMUsageSummary, error)
	UpsertWorkerHeartbeat(ctx context.Context, rec WorkerHeartbeatRecord) error
	GetLatestWorkerHeartbeat(ctx context.Context) (WorkerHeartbeatRecord, error)

	// Operations modules: Content Briefs, Calendar, Internal Linking, Backlinks, SEO Reports
	CreateContentBrief(ctx context.Context, in ContentBriefInput) (ContentBriefRecord, error)
	ListContentBriefs(ctx context.Context, siteID uint64, limit int) ([]ContentBriefRecord, error)
	UpdateContentBriefStatus(ctx context.Context, id uint64, status string) (ContentBriefRecord, error)
	CreateContentCalendarItem(ctx context.Context, in ContentCalendarItemInput) (ContentCalendarItemRecord, error)
	ListContentCalendarItems(ctx context.Context, siteID uint64, limit int) ([]ContentCalendarItemRecord, error)
	UpdateContentCalendarItem(ctx context.Context, id uint64, status string, scheduledDate *time.Time) (ContentCalendarItemRecord, error)
	SaveInternalLinkSuggestions(ctx context.Context, siteID uint64, items []InternalLinkSuggestionInput) (int, error)
	ListInternalLinkSuggestions(ctx context.Context, siteID uint64, limit int) ([]InternalLinkSuggestionRecord, error)
	UpdateInternalLinkSuggestionStatus(ctx context.Context, id uint64, status string) (InternalLinkSuggestionRecord, error)
	UpsertBacklinkOpportunity(ctx context.Context, in BacklinkOpportunityInput) (BacklinkOpportunityRecord, error)
	ListBacklinkOpportunities(ctx context.Context, siteID uint64, limit int) ([]BacklinkOpportunityRecord, error)
	UpdateBacklinkOpportunity(ctx context.Context, id uint64, status, draftSubject, draftBody, notes string) (BacklinkOpportunityRecord, error)
	ListBacklinkRecords(ctx context.Context, siteID uint64, limit int) ([]BacklinkRecord, error)
	CreateSEOReport(ctx context.Context, in SEOReportInput) (SEOReportRecord, error)
	ListSEOReports(ctx context.Context, siteID uint64, limit int) ([]SEOReportRecord, error)

	// Social & Multi-Platform Publishing Hub
	EnsureDefaultSocialChannels(ctx context.Context, siteID uint64) error
	ListSocialChannels(ctx context.Context, siteID uint64) ([]SocialChannelRecord, error)
	GetSocialChannel(ctx context.Context, siteID uint64, platform string) (SocialChannelRecord, error)
	UpsertSocialChannel(ctx context.Context, in SocialChannelInput) (SocialChannelRecord, error)
	UpdateSocialChannelPublishState(ctx context.Context, siteID uint64, platform, status, errMsg string, publishedAt *time.Time) error
	CreateSocialPost(ctx context.Context, in SocialPostInput) (SocialPostRecord, error)
	GetSocialPost(ctx context.Context, id uint64) (SocialPostRecord, error)
	ListSocialPosts(ctx context.Context, siteID uint64, limit int) ([]SocialPostRecord, error)
	UpdateSocialPost(ctx context.Context, id uint64, status, peerStatus, peerNotes, variantsJSON, resultsJSON string, publishedAt *time.Time) (SocialPostRecord, error)
}

// MySQLStore implements Store against MySQL 8.0 / MariaDB.
type MySQLStore struct {
	db *sql.DB
}

// NewMySQLStore creates a Store backed by the provided *sql.DB pool.
func NewMySQLStore(db *sql.DB) *MySQLStore {
	return &MySQLStore{db: db}
}

func (s *MySQLStore) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

func (s *MySQLStore) GetUserByEmail(ctx context.Context, email string) (UserRecord, error) {
	const q = `SELECT id, email, name, password_hash, role, is_active, last_login_at, created_at FROM users WHERE email = ? LIMIT 1`
	var u UserRecord
	var lastLogin sql.NullTime
	err := s.db.QueryRowContext(ctx, q, email).Scan(
		&u.ID, &u.Email, &u.Name, &u.PasswordHash, &u.Role, &u.IsActive, &lastLogin, &u.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return UserRecord{}, ErrNotFound
	}
	if err != nil {
		return UserRecord{}, fmt.Errorf("query user by email: %w", err)
	}
	if lastLogin.Valid {
		t := lastLogin.Time
		u.LastLoginAt = &t
	}
	return u, nil
}

func (s *MySQLStore) CreateUser(ctx context.Context, email, name, passwordHash, role string) (UserRecord, error) {
	const q = `INSERT INTO users (email, name, password_hash, role, is_active) VALUES (?, ?, ?, ?, 1)`
	res, err := s.db.ExecContext(ctx, q, email, name, passwordHash, role)
	if err != nil {
		return UserRecord{}, fmt.Errorf("insert user: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return UserRecord{}, fmt.Errorf("last insert id: %w", err)
	}
	if id <= 0 {
		return UserRecord{}, fmt.Errorf("invalid inserted user id: %d", id)
	}
	return UserRecord{
		ID:           uint64(id), // #nosec G115 -- guarded id > 0 above
		Email:        email,
		Name:         name,
		PasswordHash: passwordHash,
		Role:         role,
		IsActive:     true,
		CreatedAt:    time.Now().UTC(),
	}, nil
}

func (s *MySQLStore) CountUsers(ctx context.Context) (int64, error) {
	var count int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&count); err != nil {
		return 0, fmt.Errorf("count users: %w", err)
	}
	return count, nil
}

func (s *MySQLStore) UpdateUserLastLogin(ctx context.Context, userID uint64, at time.Time) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE users SET last_login_at = ? WHERE id = ?`, at.UTC(), userID); err != nil {
		return fmt.Errorf("update last login: %w", err)
	}
	return nil
}

func (s *MySQLStore) CreateSession(ctx context.Context, userID uint64, tokenHash, userAgent, ipAddr string, expiresAt time.Time) error {
	const q = `INSERT INTO user_sessions (user_id, token_hash, user_agent, ip_address, expires_at) VALUES (?, ?, ?, ?, ?)`
	if _, err := s.db.ExecContext(ctx, q, userID, tokenHash, userAgent, ipAddr, expiresAt.UTC()); err != nil {
		return fmt.Errorf("insert session: %w", err)
	}
	return nil
}

func (s *MySQLStore) GetSessionByTokenHash(ctx context.Context, tokenHash string) (SessionRecord, error) {
	const q = `
		SELECT s.id, u.id, u.email, u.name, u.role, s.expires_at
		FROM user_sessions s
		INNER JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ? AND u.is_active = 1 AND s.expires_at > UTC_TIMESTAMP(6)
		LIMIT 1`
	var rec SessionRecord
	err := s.db.QueryRowContext(ctx, q, tokenHash).Scan(
		&rec.ID, &rec.User.ID, &rec.User.Email, &rec.User.Name, &rec.User.Role, &rec.ExpiresAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return SessionRecord{}, ErrNotFound
	}
	if err != nil {
		return SessionRecord{}, fmt.Errorf("query session: %w", err)
	}
	return rec, nil
}

func (s *MySQLStore) DeleteSessionByTokenHash(ctx context.Context, tokenHash string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM user_sessions WHERE token_hash = ?`, tokenHash); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

func (s *MySQLStore) ListSites(ctx context.Context) ([]SiteRecord, error) {
	const q = `SELECT id, domain, base_url, display_name, is_primary, crawl_delay_ms, max_crawl_pages, respect_robots_txt, created_at FROM sites ORDER BY is_primary DESC, id ASC`
	rows, err := s.db.QueryContext(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("list sites: %w", err)
	}
	defer rows.Close()

	sites := []SiteRecord{}
	for rows.Next() {
		var item SiteRecord
		if err := rows.Scan(
			&item.ID, &item.Domain, &item.BaseURL, &item.DisplayName, &item.IsPrimary,
			&item.CrawlDelayMS, &item.MaxCrawlPages, &item.RespectRobotsTxt, &item.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan site: %w", err)
		}
		sites = append(sites, item)
	}
	return sites, rows.Err()
}

func (s *MySQLStore) CreateSite(ctx context.Context, domain, baseURL, displayName string, isPrimary bool, createdBy uint64) (SiteRecord, error) {
	const q = `INSERT INTO sites (domain, base_url, display_name, is_primary, created_by) VALUES (?, ?, ?, ?, ?)`
	res, err := s.db.ExecContext(ctx, q, domain, baseURL, displayName, isPrimary, createdBy)
	if err != nil {
		return SiteRecord{}, fmt.Errorf("insert site: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return SiteRecord{}, fmt.Errorf("site insert id: %w", err)
	}
	if id <= 0 {
		return SiteRecord{}, fmt.Errorf("invalid inserted site id: %d", id)
	}
	return SiteRecord{
		ID:               uint64(id), // #nosec G115 -- guarded id > 0 above
		Domain:           domain,
		BaseURL:          baseURL,
		DisplayName:      displayName,
		IsPrimary:        isPrimary,
		CrawlDelayMS:     500,
		MaxCrawlPages:    500,
		RespectRobotsTxt: true,
		CreatedAt:        time.Now().UTC(),
	}, nil
}

func (s *MySQLStore) GetOverviewMetrics(ctx context.Context) (OverviewMetrics, error) {
	const q = `
		SELECT
			(SELECT COUNT(*) FROM sites),
			(SELECT COUNT(*) FROM oauth_connections WHERE status = 'connected'),
			(SELECT COUNT(*) FROM crawl_runs),
			(SELECT COUNT(*) FROM seo_issues WHERE status = 'open'),
			(SELECT COUNT(*) FROM keywords),
			(SELECT COUNT(*) FROM optimization_proposals WHERE status IN ('draft', 'pending_approval'))`
	var m OverviewMetrics
	if err := s.db.QueryRowContext(ctx, q).Scan(
		&m.SitesCount, &m.ConnectedIntegrations, &m.CrawlRunsCount,
		&m.OpenIssuesCount, &m.KeywordsCount, &m.PendingProposalsCount,
	); err != nil {
		return OverviewMetrics{}, fmt.Errorf("overview counts: %w", err)
	}
	return m, nil
}

func (s *MySQLStore) InsertActivityLog(ctx context.Context, actorUserID, siteID *uint64, action, entityType, entityID, ipAddr, detailsJSON string) error {
	var details any
	if detailsJSON != "" {
		details = detailsJSON
	}
	const q = `INSERT INTO activity_logs (actor_user_id, site_id, action, entity_type, entity_id, ip_address, details_json) VALUES (?, ?, ?, ?, ?, ?, ?)`
	if _, err := s.db.ExecContext(ctx, q, actorUserID, siteID, action, entityType, entityID, ipAddr, details); err != nil {
		return fmt.Errorf("insert activity log: %w", err)
	}
	return nil
}

func (s *MySQLStore) ListActivityLogs(ctx context.Context, limit int) ([]ActivityLogRecord, error) {
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	const q = `SELECT id, actor_user_id, site_id, action, entity_type, entity_id, ip_address, COALESCE(CAST(details_json AS CHAR), ''), created_at FROM activity_logs ORDER BY id DESC LIMIT ?`
	rows, err := s.db.QueryContext(ctx, q, limit)
	if err != nil {
		return nil, fmt.Errorf("list activity logs: %w", err)
	}
	defer rows.Close()

	logs := []ActivityLogRecord{}
	for rows.Next() {
		var rec ActivityLogRecord
		var actor sql.Null[uint64]
		var site sql.Null[uint64]
		if err := rows.Scan(
			&rec.ID, &actor, &site, &rec.Action, &rec.EntityType, &rec.EntityID,
			&rec.IPAddress, &rec.DetailsJSON, &rec.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan activity log: %w", err)
		}
		if actor.Valid {
			v := actor.V
			rec.ActorUserID = &v
		}
		if site.Valid {
			v := site.V
			rec.SiteID = &v
		}
		logs = append(logs, rec)
	}
	return logs, rows.Err()
}
