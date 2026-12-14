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
	"testing"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/auth"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/config"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/crypto"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
)

type memoryStore struct {
	pingErr  error
	users    map[string]db.UserRecord
	sessions map[string]db.SessionRecord
	sites    []db.SiteRecord
	logs     []db.ActivityLogRecord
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
		sessions: map[string]db.SessionRecord{},
		sites:    []db.SiteRecord{},
		logs:     []db.ActivityLogRecord{},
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

func testConfig() config.Config {
	return config.Config{
		AppEnv:             "test",
		AppName:            "Macwell SEO Platform",
		TargetSiteDomain:   "macwelltechnologies.com",
		TargetSiteURL:      "https://macwelltechnologies.com",
		BackendPort:        8086,
		CORSAllowedOrigins: []string{"http://localhost:3021"},
		SessionSecret:      "0123456789abcdef0123456789abcdef",
		TokenEncryptionKey: "aabbccddeeff00112233445566778899aabbccddeeff00112233445566778899",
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
