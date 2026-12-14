package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/auth"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/config"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/crypto"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/google"
)

type memoryStore struct {
	pingErr     error
	users       map[string]db.UserRecord
	sessions    map[string]db.SessionRecord
	sites       []db.SiteRecord
	logs        []db.ActivityLogRecord
	oauthStates map[string]db.OAuthStateRecord
	oauthConns  map[string]db.OAuthConnectionRecord
	syncCursors map[string]db.SyncCursorRecord
	quotas      map[string]db.APIQuotaRecord
	gscRows     []db.GSCDailyMetricInput
	sitemaps    []db.GSCSitemapRecord
	inspections []db.GSCURLInspectionRecord
	ga4Rows     []db.GA4MetricInput
	gbpLocs     []db.GBPLocationRecord

	// Phase 4 in-memory state
	crawlRuns   map[uint64]db.CrawlRunRecord
	crawlQueue  map[uint64][]memQueueItem
	crawlPages  map[uint64][]db.CrawledPageRecord
	crawlLinks  map[uint64][]db.CrawlLinkRecord
	crawlAssets map[uint64][]db.CrawlAssetRecord
	crawlSD     map[uint64][]db.StructuredDataRecord
	seoIssues   map[string]db.SEOFindingRecord
	auditRuns   []db.SEOAuditRunRecord
	ruleResults map[uint64][]db.SEORuleResultRecord
	kwOpps      []db.KeywordOpportunityRecord
	kwAssocs    []db.KeywordPageAssociationRecord
	psiAudits   []db.PageSpeedAuditRecord
	seoOpps     map[string]db.SEOOpportunityRecord
	competitors []db.CompetitorSnapshotRecord
	pillars     []db.ServicePillarRecord
	seqCounter  uint64

	// Phase 5 in-memory state
	agentConfigs   map[uint64]db.AgentConfigRecord
	agentJobs      map[uint64]db.AgentScheduledJobRecord
	agentExecs     []db.AgentJobExecutionRecord
	agentPlans     []db.AgentPlanRecord
	agentTasks     map[uint64]db.AgentTaskRecord
	agentAttempts  map[uint64][]db.AgentTaskAttemptRecord
	agentApprovals map[uint64]db.AgentApprovalRecord
	agentDecisions []db.AgentDecisionRecord
	agentChanges   []db.GitHubChangeRecord
	agentImpacts   []db.ChangeImpactRecord
	agentLLMUsage  []db.LLMUsageInput
	agentHB        *db.WorkerHeartbeatRecord

	// Social & Business Profile Publishing Hub
	socialChannels map[string]db.SocialChannelRecord
	socialPosts    []db.SocialPostRecord
}

func newMemoryStore() *memoryStore {
	hash, _ := auth.HashPassword("AdminSecretPass123!")
	viewerHash, _ := auth.HashPassword("ViewerSecretPass123!")
	return &memoryStore{
		users: map[string]db.UserRecord{
			"admin@macwelltechnologies.com": {
				ID:           1,
				Email:        "admin@macwelltechnologies.com",
				Name:         "Platform Admin",
				PasswordHash: hash,
				Role:         auth.RoleAdmin,
				IsActive:     true,
			},
			"viewer@macwelltechnologies.com": {
				ID:           2,
				Email:        "viewer@macwelltechnologies.com",
				Name:         "Read Only Viewer",
				PasswordHash: viewerHash,
				Role:         auth.RoleViewer,
				IsActive:     true,
			},
		},
		sessions:    map[string]db.SessionRecord{},
		sites:       []db.SiteRecord{},
		logs:        []db.ActivityLogRecord{},
		oauthStates: map[string]db.OAuthStateRecord{},
		oauthConns:  map[string]db.OAuthConnectionRecord{},
		syncCursors: map[string]db.SyncCursorRecord{},
		quotas:      map[string]db.APIQuotaRecord{},
	}
}

func (m *memoryStore) Ping(ctx context.Context) error { return m.pingErr }

func (m *memoryStore) GetUserByEmail(ctx context.Context, email string) (db.UserRecord, error) {
	u, ok := m.users[email]
	if !ok {
		return db.UserRecord{}, db.ErrNotFound
	}
	return u, nil
}

func (m *memoryStore) CreateUser(ctx context.Context, email, name, passwordHash, role string) (db.UserRecord, error) {
	u := db.UserRecord{ID: uint64(len(m.users) + 1), Email: email, Name: name, PasswordHash: passwordHash, Role: role, IsActive: true}
	m.users[email] = u
	return u, nil
}

func (m *memoryStore) CountUsers(ctx context.Context) (int64, error) {
	return int64(len(m.users)), nil
}

func (m *memoryStore) UpdateUserLastLogin(ctx context.Context, userID uint64, at time.Time) error {
	return nil
}

func (m *memoryStore) CreateSession(ctx context.Context, userID uint64, tokenHash, userAgent, ipAddr string, expiresAt time.Time) error {
	for _, u := range m.users {
		if u.ID == userID {
			m.sessions[tokenHash] = db.SessionRecord{
				ID: uint64(len(m.sessions) + 1),
				User: auth.AuthenticatedUser{
					ID:    u.ID,
					Email: u.Email,
					Name:  u.Name,
					Role:  u.Role,
				},
				ExpiresAt: expiresAt,
			}
			return nil
		}
	}
	return db.ErrNotFound
}

func (m *memoryStore) GetSessionByTokenHash(ctx context.Context, tokenHash string) (db.SessionRecord, error) {
	s, ok := m.sessions[tokenHash]
	if !ok || s.ExpiresAt.Before(time.Now()) {
		return db.SessionRecord{}, db.ErrNotFound
	}
	return s, nil
}

func (m *memoryStore) DeleteSessionByTokenHash(ctx context.Context, tokenHash string) error {
	delete(m.sessions, tokenHash)
	return nil
}

func (m *memoryStore) ListSites(ctx context.Context) ([]db.SiteRecord, error) {
	return m.sites, nil
}

func (m *memoryStore) GetSiteByID(ctx context.Context, siteID uint64) (db.SiteRecord, error) {
	for _, s := range m.sites {
		if s.ID == siteID {
			return s, nil
		}
	}
	return db.SiteRecord{}, db.ErrNotFound
}

func (m *memoryStore) CreateSite(ctx context.Context, domain, baseURL, displayName string, isPrimary bool, createdBy uint64) (db.SiteRecord, error) {
	for _, s := range m.sites {
		if s.Domain == domain {
			return db.SiteRecord{}, db.ErrConflict
		}
	}
	rec := db.SiteRecord{
		ID:               uint64(len(m.sites) + 1),
		Domain:           domain,
		BaseURL:          baseURL,
		DisplayName:      displayName,
		IsPrimary:        isPrimary,
		CrawlDelayMS:     500,
		MaxCrawlPages:    500,
		RespectRobotsTxt: true,
		CreatedAt:        time.Now().UTC(),
	}
	m.sites = append(m.sites, rec)
	return rec, nil
}

func (m *memoryStore) GetOverviewMetrics(ctx context.Context) (db.OverviewMetrics, error) {
	return db.OverviewMetrics{SitesCount: int64(len(m.sites))}, nil
}

func (m *memoryStore) InsertActivityLog(ctx context.Context, actorUserID, siteID *uint64, action, entityType, entityID, ipAddr, detailsJSON string) error {
	m.logs = append([]db.ActivityLogRecord{{
		ID:          uint64(len(m.logs) + 1),
		ActorUserID: actorUserID,
		SiteID:      siteID,
		Action:      action,
		EntityType:  entityType,
		EntityID:    entityID,
		IPAddress:   ipAddr,
		DetailsJSON: detailsJSON,
		CreatedAt:   time.Now().UTC(),
	}}, m.logs...)
	return nil
}

func (m *memoryStore) ListActivityLogs(ctx context.Context, limit int) ([]db.ActivityLogRecord, error) {
	if limit < len(m.logs) {
		return m.logs[:limit], nil
	}
	return m.logs, nil
}

func (m *memoryStore) CreateOAuthState(ctx context.Context, stateHash string, userID, siteID uint64, provider, verifierEnc, scopes string, expiresAt time.Time) error {
	m.oauthStates[stateHash] = db.OAuthStateRecord{ID: 1, UserID: userID, SiteID: siteID, Provider: provider, CodeVerifierEnc: verifierEnc, ScopesText: scopes, ExpiresAt: expiresAt}
	return nil
}

func (m *memoryStore) ConsumeOAuthState(ctx context.Context, stateHash string) (db.OAuthStateRecord, error) {
	st, ok := m.oauthStates[stateHash]
	if !ok || st.ExpiresAt.Before(time.Now().UTC()) {
		return db.OAuthStateRecord{}, db.ErrNotFound
	}
	delete(m.oauthStates, stateHash)
	return st, nil
}

func (m *memoryStore) UpsertOAuthConnection(ctx context.Context, conn db.OAuthConnectionRecord, createdBy uint64) error {
	k := conn.Provider
	conn.ID = uint64(len(m.oauthConns) + 1)
	conn.UpdatedAt = time.Now().UTC()
	m.oauthConns[k] = conn
	return nil
}

func (m *memoryStore) GetOAuthConnection(ctx context.Context, siteID uint64, provider string) (db.OAuthConnectionRecord, error) {
	c, ok := m.oauthConns[provider]
	if !ok {
		return db.OAuthConnectionRecord{}, db.ErrNotFound
	}
	return c, nil
}

func (m *memoryStore) ListOAuthConnections(ctx context.Context, siteID uint64) ([]db.OAuthConnectionRecord, error) {
	out := []db.OAuthConnectionRecord{}
	for _, c := range m.oauthConns {
		if c.SiteID == siteID {
			out = append(out, c)
		}
	}
	return out, nil
}

func (m *memoryStore) UpdateOAuthTokens(ctx context.Context, connID uint64, accessEnc, refreshEnc string, expiresAt *time.Time, status, lastError string) error {
	return nil
}

func (m *memoryStore) UpdateOAuthProperty(ctx context.Context, siteID uint64, provider, propertyURI string) error {
	c, ok := m.oauthConns[provider]
	if !ok {
		return db.ErrNotFound
	}
	c.PropertyURI = propertyURI
	m.oauthConns[provider] = c
	return nil
}

func (m *memoryStore) UpdateOAuthStatus(ctx context.Context, siteID uint64, provider, status, lastError string) error {
	if c, ok := m.oauthConns[provider]; ok {
		c.Status = status
		c.LastError = lastError
		m.oauthConns[provider] = c
	}
	return nil
}

func (m *memoryStore) RevokeOAuthConnection(ctx context.Context, siteID uint64, provider string) error {
	if c, ok := m.oauthConns[provider]; ok {
		c.AccessTokenEnc = ""
		c.RefreshTokenEnc = ""
		c.Status = "revoked"
		m.oauthConns[provider] = c
	}
	return nil
}

func (m *memoryStore) GetSyncCursor(ctx context.Context, siteID uint64, provider, cursorKey string) (db.SyncCursorRecord, error) {
	c, ok := m.syncCursors[provider+":"+cursorKey]
	if !ok {
		return db.SyncCursorRecord{}, db.ErrNotFound
	}
	return c, nil
}

func (m *memoryStore) UpsertSyncCursor(ctx context.Context, siteID uint64, provider, cursorKey string, lastSynced *time.Time, status, lastError string) error {
	m.syncCursors[provider+":"+cursorKey] = db.SyncCursorRecord{SiteID: siteID, Provider: provider, CursorKey: cursorKey, LastSyncedDate: lastSynced, LastStatus: status, LastError: lastError}
	return nil
}

func (m *memoryStore) IncrementAPIQuota(ctx context.Context, provider string, siteID uint64, quotaDate time.Time, reqDelta, tokenDelta uint32, rateLimited bool) error {
	q := m.quotas[provider]
	q.Provider = provider
	q.SiteID = siteID
	q.RequestsCount += reqDelta
	q.TokensUsed += tokenDelta
	m.quotas[provider] = q
	return nil
}

func (m *memoryStore) GetAPIQuotaUsage(ctx context.Context, provider string, siteID uint64, quotaDate time.Time) (db.APIQuotaRecord, error) {
	return m.quotas[provider], nil
}

func (m *memoryStore) UpsertGSCDailyMetrics(ctx context.Context, siteID uint64, rows []db.GSCDailyMetricInput) error {
	m.gscRows = append(m.gscRows, rows...)
	return nil
}

func (m *memoryStore) QueryGSCAnalytics(ctx context.Context, siteID uint64, startDate, endDate time.Time, limit int) (db.GSCAnalyticsReport, error) {
	rep := db.GSCAnalyticsReport{
		Daily: []db.GSCAnalyticsRow{}, Queries: []db.GSCAnalyticsRow{}, Pages: []db.GSCAnalyticsRow{}, Countries: []db.GSCAnalyticsRow{}, Devices: []db.GSCAnalyticsRow{},
	}
	for _, r := range m.gscRows {
		rep.Totals.Clicks += uint64(r.Clicks)
		rep.Totals.Impressions += uint64(r.Impressions)
		rep.Queries = append(rep.Queries, db.GSCAnalyticsRow{Key: r.QueryText, Clicks: uint64(r.Clicks), Impressions: uint64(r.Impressions), CTR: r.CTR, AvgPosition: r.Position})
	}
	if rep.Totals.Impressions > 0 {
		rep.Totals.CTR = float64(rep.Totals.Clicks) / float64(rep.Totals.Impressions)
	}
	return rep, nil
}

func (m *memoryStore) UpsertGSCSitemap(ctx context.Context, rec db.GSCSitemapRecord) error {
	m.sitemaps = append(m.sitemaps, rec)
	return nil
}

func (m *memoryStore) ListGSCSitemaps(ctx context.Context, siteID uint64) ([]db.GSCSitemapRecord, error) {
	return m.sitemaps, nil
}

func (m *memoryStore) UpsertGSCURLInspection(ctx context.Context, rec db.GSCURLInspectionRecord) error {
	m.inspections = append(m.inspections, rec)
	return nil
}

func (m *memoryStore) ListGSCURLInspections(ctx context.Context, siteID uint64, limit int) ([]db.GSCURLInspectionRecord, error) {
	return m.inspections, nil
}

func (m *memoryStore) UpsertGA4DailyMetrics(ctx context.Context, siteID uint64, rows []db.GA4MetricInput) error {
	m.ga4Rows = append(m.ga4Rows, rows...)
	return nil
}

func (m *memoryStore) QueryGA4OrganicPages(ctx context.Context, siteID uint64, startDate, endDate time.Time, limit int) ([]db.GA4LandingPageSummary, error) {
	out := []db.GA4LandingPageSummary{}
	for _, r := range m.ga4Rows {
		out = append(out, db.GA4LandingPageSummary{LandingPage: r.LandingPage, ChannelGroup: r.ChannelGroup, Sessions: uint64(r.Sessions), EngagedSessions: uint64(r.EngagedSessions), EngagementRate: r.EngagementRate, Conversions: uint64(r.Conversions)})
	}
	return out, nil
}

func (m *memoryStore) UpsertGBPLocation(ctx context.Context, rec db.GBPLocationRecord) error {
	m.gbpLocs = append(m.gbpLocs, rec)
	return nil
}

func (m *memoryStore) ListGBPLocations(ctx context.Context, siteID uint64) ([]db.GBPLocationRecord, error) {
	return m.gbpLocs, nil
}

func testConfig() config.Config {
	return config.Config{
		AppEnv:             "test",
		AppName:            "Macwell SEO Platform",
		TargetSiteDomain:   "macwelltechnologies.com",
		TargetSiteURL:      "https://macwelltechnologies.com",
		BackendPort:        8086,
		CORSAllowedOrigins: []string{"http://localhost:3021"},
		SessionSecret:      strings.Repeat("x", 32),
		TokenEncryptionKey: strings.Repeat("ab", 32),
		SessionTTL:         24 * time.Hour,
		CookieSecure:       false,
		RateLimitRPS:       100,
		RateLimitBurst:     100,
	}
}

func TestHealthAndOpenAPIEndpoints(t *testing.T) {
	store := newMemoryStore()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := NewRouter(testConfig(), log, store)

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("expected 200 on /healthz, got %d", res.Code)
	}
	if res.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("missing security header X-Content-Type-Options")
	}

	req = httptest.NewRequest(http.MethodGet, "/readyz", nil)
	res = httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("expected 200 on /readyz, got %d", res.Code)
	}

	store.pingErr = context.DeadlineExceeded
	req = httptest.NewRequest(http.MethodGet, "/readyz", nil)
	res = httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 on /readyz when DB fails, got %d", res.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/openapi.json", nil)
	res = httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"openapi": "3.1.0"`) {
		t.Fatalf("expected OpenAPI 3.1 JSON response, got status=%d body=%s", res.Code, res.Body.String())
	}
}

func TestAuthLifecycleAndRBAC(t *testing.T) {
	store := newMemoryStore()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := NewRouter(testConfig(), log, store)

	// Unauthenticated overview request must be rejected.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/overview", nil)
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on unauthenticated overview, got %d", res.Code)
	}

	// Unknown JSON field must be rejected by strict validation.
	req = httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBufferString(`{"email":"admin@macwelltechnologies.com","password":"AdminSecretPass123!","extra":1}`))
	res = httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for unknown field, got %d", res.Code)
	}

	// Login as viewer and ensure POST /sites returns 403 Forbidden.
	req = httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBufferString(`{"email":"viewer@macwelltechnologies.com","password":"ViewerSecretPass123!"}`))
	res = httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("expected 200 on viewer login, got %d: %s", res.Code, res.Body.String())
	}
	cookies := res.Result().Cookies()
	if len(cookies) == 0 || !cookies[0].HttpOnly {
		t.Fatalf("expected HttpOnly session cookie, got %+v", cookies)
	}
	viewerCookie := cookies[0]

	req = httptest.NewRequest(http.MethodPost, "/api/v1/sites", bytes.NewBufferString(`{"domain":"macwelltechnologies.com","base_url":"https://macwelltechnologies.com","display_name":"Macwell Technologies","is_primary":true}`))
	req.AddCookie(viewerCookie)
	res = httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for viewer creating site, got %d", res.Code)
	}

	// Login as admin, create site, verify overview returns real count = 1, then logout.
	req = httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBufferString(`{"email":"admin@macwelltechnologies.com","password":"AdminSecretPass123!"}`))
	res = httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("expected 200 on admin login, got %d", res.Code)
	}
	adminCookie := res.Result().Cookies()[0]

	req = httptest.NewRequest(http.MethodPost, "/api/v1/sites", bytes.NewBufferString(`{"domain":"macwelltechnologies.com","base_url":"https://macwelltechnologies.com","display_name":"Macwell Technologies","is_primary":true}`))
	req.AddCookie(adminCookie)
	res = httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusCreated {
		t.Fatalf("expected 201 for admin creating site, got %d: %s", res.Code, res.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/overview", nil)
	req.AddCookie(adminCookie)
	res = httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("expected 200 on overview, got %d", res.Code)
	}
	var ov struct {
		Overview db.OverviewMetrics `json:"overview"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &ov); err != nil {
		t.Fatalf("decode overview: %v", err)
	}
	if ov.Overview.SitesCount != 1 {
		t.Fatalf("expected sites_count=1, got %d", ov.Overview.SitesCount)
	}

	// Cross-origin state-changing request from disallowed Origin must be blocked.
	req = httptest.NewRequest(http.MethodPost, "/api/v1/sites", bytes.NewBufferString(`{"domain":"example.com","base_url":"https://example.com","display_name":"Evil"}`))
	req.Header.Set("Origin", "https://evil.example")
	req.AddCookie(adminCookie)
	res = httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for disallowed origin, got %d", res.Code)
	}

	// Logout invalidates the session in store.
	req = httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	req.AddCookie(adminCookie)
	res = httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("expected 200 on logout, got %d", res.Code)
	}
	if _, err := store.GetSessionByTokenHash(context.Background(), crypto.HashTokenSHA256(adminCookie.Value)); err == nil {
		t.Fatal("expected session to be deleted after logout")
	}
}

func TestGoogleIntegrationEndpointsAndTokenIsolation(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token":  "secret-access-token-value",
			"refresh_token": "secret-refresh-token-value",
			"expires_in":    3600,
			"scope":         "https://www.googleapis.com/auth/webmasters openid email",
		})
	})
	mux.HandleFunc("/userinfo", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"email": "seo@macwelltechnologies.com"})
	})
	mux.HandleFunc("/revoke", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/webmasters/sites", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"siteEntry": []map[string]string{{"siteUrl": "sc-domain:macwelltechnologies.com", "permissionLevel": "siteOwner"}},
		})
	})
	mux.HandleFunc("/webmasters/sites/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/searchAnalytics/query") {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"rows": []map[string]any{
					{"keys": []string{"2026-12-13", "erp amreli", "https://macwelltechnologies.com/", "ind", "DESKTOP"}, "clicks": 5, "impressions": 80, "ctr": 0.0625, "position": 4.1},
				},
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"sitemap": []any{}})
	})
	googleSrv := httptest.NewServer(mux)
	defer googleSrv.Close()

	store := newMemoryStore()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := testConfig()
	cfg.AppBaseURL = "http://localhost:3021"
	cfg.GoogleOAuthClientID = "cid"
	cfg.GoogleOAuthClientSecret = "csecret"
	cfg.GoogleOAuthRedirectURL = "http://localhost:8086/api/v1/integrations/google/callback"

	gSvc, err := google.NewService(cfg, store, log)
	if err != nil {
		t.Fatalf("google.NewService failed: %v", err)
	}
	gSvc.WithEndpoints(google.Endpoints{
		AuthURL:          googleSrv.URL + "/auth",
		OAuthExchangeURL: googleSrv.URL + "/token",
		UserInfoURL:      googleSrv.URL + "/userinfo",
		RevokeURL:        googleSrv.URL + "/revoke",
		WebmastersAPI:    googleSrv.URL + "/webmasters",
	})
	handler := NewRouterWithGoogle(cfg, log, store, gSvc)

	// Login admin & viewer.
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBufferString(`{"email":"viewer@macwelltechnologies.com","password":"ViewerSecretPass123!"}`))
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	viewerCookie := res.Result().Cookies()[0]

	req = httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBufferString(`{"email":"admin@macwelltechnologies.com","password":"AdminSecretPass123!"}`))
	res = httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	adminCookie := res.Result().Cookies()[0]

	// Create site 1.
	req = httptest.NewRequest(http.MethodPost, "/api/v1/sites", bytes.NewBufferString(`{"domain":"macwelltechnologies.com","base_url":"https://macwelltechnologies.com","display_name":"Macwell","is_primary":true}`))
	req.AddCookie(adminCookie)
	res = httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusCreated {
		t.Fatalf("create site failed: %d", res.Code)
	}

	// Viewer cannot initiate OAuth connect.
	req = httptest.NewRequest(http.MethodPost, "/api/v1/integrations/google/connect", bytes.NewBufferString(`{"site_id":1,"provider":"google_search_console"}`))
	req.AddCookie(viewerCookie)
	res = httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for viewer OAuth connect, got %d", res.Code)
	}

	// Admin initiates OAuth connect.
	req = httptest.NewRequest(http.MethodPost, "/api/v1/integrations/google/connect", bytes.NewBufferString(`{"site_id":1,"provider":"google_search_console"}`))
	req.AddCookie(adminCookie)
	res = httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("expected 200 on connect, got %d: %s", res.Code, res.Body.String())
	}
	var connectBody struct {
		AuthURL string `json:"auth_url"`
	}
	_ = json.Unmarshal(res.Body.Bytes(), &connectBody)
	parsed, _ := url.Parse(connectBody.AuthURL)
	state := parsed.Query().Get("state")

	// OAuth callback redirects cleanly to frontend /integrations?connected=google_search_console.
	req = httptest.NewRequest(http.MethodGet, "/api/v1/integrations/google/callback?state="+url.QueryEscape(state)+"&code=code123", nil)
	req.AddCookie(adminCookie)
	res = httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusFound || !strings.Contains(res.Header().Get("Location"), "connected=google_search_console") {
		t.Fatalf("unexpected callback redirect: code=%d loc=%s", res.Code, res.Header().Get("Location"))
	}

	// Integration status must NEVER expose OAuth tokens.
	req = httptest.NewRequest(http.MethodGet, "/api/v1/integrations/status", nil)
	req.AddCookie(adminCookie)
	res = httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	body := res.Body.String()
	if res.Code != http.StatusOK || strings.Contains(body, "secret-access-token") || strings.Contains(body, "secret-refresh-token") || strings.Contains(body, "access_token_enc") {
		t.Fatalf("token leaked or unexpected status: code=%d body=%s", res.Code, body)
	}

	// Select property, sync GSC, and query analytics.
	req = httptest.NewRequest(http.MethodPost, "/api/v1/gsc/properties/select", bytes.NewBufferString(`{"site_id":1,"property_uri":"sc-domain:macwelltechnologies.com"}`))
	req.AddCookie(adminCookie)
	res = httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("select property failed: %d", res.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/v1/gsc/sync", bytes.NewBufferString(`{"site_id":1}`))
	req.AddCookie(adminCookie)
	res = httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("gsc sync failed: %d: %s", res.Code, res.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/gsc/analytics?site_id=1&days=28", nil)
	req.AddCookie(adminCookie)
	res = httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"clicks":5`) {
		t.Fatalf("unexpected analytics response: %d %s", res.Code, res.Body.String())
	}
}
