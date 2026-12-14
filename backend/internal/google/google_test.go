package google

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/config"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/crypto"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
)

type fakeStore struct {
	db.Store
	mu          sync.Mutex
	sites       map[uint64]db.SiteRecord
	states      map[string]db.OAuthStateRecord
	conns       map[string]db.OAuthConnectionRecord
	cursors     map[string]db.SyncCursorRecord
	quotas      map[string]db.APIQuotaRecord
	gscRows     []db.GSCDailyMetricInput
	sitemaps    []db.GSCSitemapRecord
	inspections []db.GSCURLInspectionRecord
	ga4Rows     []db.GA4MetricInput
	gbpLocs     []db.GBPLocationRecord
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		sites: map[uint64]db.SiteRecord{
			1: {ID: 1, Domain: "macwelltechnologies.com", BaseURL: "https://macwelltechnologies.com", DisplayName: "Macwell Technologies", IsPrimary: true},
		},
		states:  map[string]db.OAuthStateRecord{},
		conns:   map[string]db.OAuthConnectionRecord{},
		cursors: map[string]db.SyncCursorRecord{},
		quotas:  map[string]db.APIQuotaRecord{},
	}
}

func (f *fakeStore) GetSiteByID(ctx context.Context, id uint64) (db.SiteRecord, error) {
	s, ok := f.sites[id]
	if !ok {
		return db.SiteRecord{}, db.ErrNotFound
	}
	return s, nil
}

func (f *fakeStore) CreateOAuthState(ctx context.Context, stateHash string, userID, siteID uint64, provider, verifierEnc, scopes string, expiresAt time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.states[stateHash] = db.OAuthStateRecord{
		ID: 1, UserID: userID, SiteID: siteID, Provider: provider, CodeVerifierEnc: verifierEnc, ScopesText: scopes, ExpiresAt: expiresAt,
	}
	return nil
}

func (f *fakeStore) ConsumeOAuthState(ctx context.Context, stateHash string) (db.OAuthStateRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	st, ok := f.states[stateHash]
	if !ok || st.ExpiresAt.Before(time.Now().UTC()) {
		return db.OAuthStateRecord{}, db.ErrNotFound
	}
	delete(f.states, stateHash)
	return st, nil
}

func connKey(siteID uint64, provider string) string {
	return provider + ":" + string(rune(siteID+'0'))
}

func (f *fakeStore) UpsertOAuthConnection(ctx context.Context, conn db.OAuthConnectionRecord, createdBy uint64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	k := connKey(conn.SiteID, conn.Provider)
	existing, ok := f.conns[k]
	if ok {
		conn.ID = existing.ID
		if conn.RefreshTokenEnc == "" {
			conn.RefreshTokenEnc = existing.RefreshTokenEnc
		}
		if conn.PropertyURI == "" {
			conn.PropertyURI = existing.PropertyURI
		}
	} else {
		conn.ID = uint64(len(f.conns) + 1)
	}
	conn.UpdatedAt = time.Now().UTC()
	f.conns[k] = conn
	return nil
}

func (f *fakeStore) GetOAuthConnection(ctx context.Context, siteID uint64, provider string) (db.OAuthConnectionRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.conns[connKey(siteID, provider)]
	if !ok {
		return db.OAuthConnectionRecord{}, db.ErrNotFound
	}
	return c, nil
}

func (f *fakeStore) UpdateOAuthTokens(ctx context.Context, connID uint64, accessEnc, refreshEnc string, expiresAt *time.Time, status, lastError string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for k, c := range f.conns {
		if c.ID == connID {
			c.AccessTokenEnc = accessEnc
			if refreshEnc != "" {
				c.RefreshTokenEnc = refreshEnc
			}
			c.TokenExpiresAt = expiresAt
			c.Status = status
			c.LastError = lastError
			f.conns[k] = c
			return nil
		}
	}
	return db.ErrNotFound
}

func (f *fakeStore) UpdateOAuthProperty(ctx context.Context, siteID uint64, provider, propertyURI string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	k := connKey(siteID, provider)
	c, ok := f.conns[k]
	if !ok {
		return db.ErrNotFound
	}
	c.PropertyURI = propertyURI
	f.conns[k] = c
	return nil
}

func (f *fakeStore) UpdateOAuthStatus(ctx context.Context, siteID uint64, provider, status, lastError string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	k := connKey(siteID, provider)
	c, ok := f.conns[k]
	if !ok {
		return db.ErrNotFound
	}
	c.Status = status
	c.LastError = lastError
	f.conns[k] = c
	return nil
}

func (f *fakeStore) RevokeOAuthConnection(ctx context.Context, siteID uint64, provider string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	k := connKey(siteID, provider)
	c, ok := f.conns[k]
	if ok {
		c.AccessTokenEnc = ""
		c.RefreshTokenEnc = ""
		c.Status = "revoked"
		f.conns[k] = c
	}
	return nil
}

func (f *fakeStore) GetSyncCursor(ctx context.Context, siteID uint64, provider, cursorKey string) (db.SyncCursorRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.cursors[provider+":"+cursorKey]
	if !ok {
		return db.SyncCursorRecord{}, db.ErrNotFound
	}
	return c, nil
}

func (f *fakeStore) UpsertSyncCursor(ctx context.Context, siteID uint64, provider, cursorKey string, lastSynced *time.Time, status, lastError string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	k := provider + ":" + cursorKey
	c := f.cursors[k]
	c.SiteID = siteID
	c.Provider = provider
	c.CursorKey = cursorKey
	if lastSynced != nil {
		c.LastSyncedDate = lastSynced
	}
	c.LastStatus = status
	c.LastError = lastError
	f.cursors[k] = c
	return nil
}

func (f *fakeStore) IncrementAPIQuota(ctx context.Context, provider string, siteID uint64, quotaDate time.Time, reqDelta, tokenDelta uint32, rateLimited bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	k := provider + ":" + quotaDate.UTC().Format("2006-01-02")
	q := f.quotas[k]
	q.Provider = provider
	q.SiteID = siteID
	q.RequestsCount += reqDelta
	q.TokensUsed += tokenDelta
	f.quotas[k] = q
	return nil
}

func (f *fakeStore) GetAPIQuotaUsage(ctx context.Context, provider string, siteID uint64, quotaDate time.Time) (db.APIQuotaRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.quotas[provider+":"+quotaDate.UTC().Format("2006-01-02")], nil
}

func (f *fakeStore) UpsertGSCDailyMetrics(ctx context.Context, siteID uint64, rows []db.GSCDailyMetricInput) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gscRows = append(f.gscRows, rows...)
	return nil
}

func (f *fakeStore) UpsertGSCSitemap(ctx context.Context, rec db.GSCSitemapRecord) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sitemaps = append(f.sitemaps, rec)
	return nil
}

func (f *fakeStore) UpsertGSCURLInspection(ctx context.Context, rec db.GSCURLInspectionRecord) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.inspections = append(f.inspections, rec)
	return nil
}

func (f *fakeStore) UpsertGA4DailyMetrics(ctx context.Context, siteID uint64, rows []db.GA4MetricInput) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ga4Rows = append(f.ga4Rows, rows...)
	return nil
}

func (f *fakeStore) UpsertGBPLocation(ctx context.Context, rec db.GBPLocationRecord) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gbpLocs = append(f.gbpLocs, rec)
	return nil
}

func testGoogleConfig() config.Config {
	return config.Config{
		AppEnv:                  "test",
		TokenEncryptionKey:      strings.Repeat("ab", 32),
		GoogleOAuthClientID:     "test-client-id.apps.googleusercontent.com",
		GoogleOAuthClientSecret: "test-client-secret",
		GoogleOAuthRedirectURL:  "http://localhost:8086/api/v1/integrations/google/callback",
	}
}

func TestOAuthFlowEncryptsTokensAndRefreshes(t *testing.T) {
	revokedCalled := false
	refreshCalled := false

	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		grantType := r.Form.Get("grant_type")
		if grantType == "authorization_code" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token":  "plain-access-1",
				"refresh_token": "plain-refresh-1",
				"expires_in":    3600,
				"scope":         "https://www.googleapis.com/auth/webmasters openid email",
			})
			return
		}
		if grantType == "refresh_token" {
			refreshCalled = true
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token": "plain-access-2",
				"expires_in":   3600,
			})
			return
		}
		w.WriteHeader(http.StatusBadRequest)
	})
	mux.HandleFunc("/userinfo", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"email": "seo@macwelltechnologies.com"})
	})
	mux.HandleFunc("/revoke", func(w http.ResponseWriter, r *http.Request) {
		revokedCalled = true
		w.WriteHeader(http.StatusOK)
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	store := newFakeStore()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc, err := NewService(testGoogleConfig(), store, log)
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}
	svc.WithEndpoints(Endpoints{
		AuthURL:          srv.URL + "/auth",
		OAuthExchangeURL: srv.URL + "/token",
		UserInfoURL:      srv.URL + "/userinfo",
		RevokeURL:        srv.URL + "/revoke",
	})

	authURL, err := svc.BeginAuth(context.Background(), 1, 1, db.ProviderGSC, false)
	if err != nil {
		t.Fatalf("BeginAuth failed: %v", err)
	}
	parsedAuth, err := url.Parse(authURL)
	if err != nil {
		t.Fatalf("parse authURL: %v", err)
	}
	state := parsedAuth.Query().Get("state")
	if state == "" || parsedAuth.Query().Get("code_challenge_method") != "S256" {
		t.Fatalf("missing PKCE/state in auth URL: %s", authURL)
	}

	conn, err := svc.HandleCallback(context.Background(), state, "auth-code-123")
	if err != nil {
		t.Fatalf("HandleCallback failed: %v", err)
	}
	if conn.AccountEmail != "seo@macwelltechnologies.com" || conn.Status != "connected" {
		t.Fatalf("unexpected connection record: %+v", conn)
	}
	// Encrypted tokens must NEVER equal plaintext tokens.
	if strings.Contains(conn.AccessTokenEnc, "plain-access") || strings.Contains(conn.RefreshTokenEnc, "plain-refresh") {
		t.Fatal("plaintext OAuth token found in stored encrypted fields")
	}

	// Replaying the same state must fail.
	if _, err := svc.HandleCallback(context.Background(), state, "auth-code-123"); !errors.Is(err, ErrInvalidOAuthState) {
		t.Fatalf("expected ErrInvalidOAuthState on replay, got %v", err)
	}

	// Force expiry in DB and confirm EnsureAccessToken refreshes transparently.
	expired := time.Now().UTC().Add(-5 * time.Minute)
	_ = store.UpdateOAuthTokens(context.Background(), conn.ID, conn.AccessTokenEnc, conn.RefreshTokenEnc, &expired, "connected", "")
	_, freshTok, err := svc.ensureAccessToken(context.Background(), 1, db.ProviderGSC)
	if err != nil || !refreshCalled || freshTok != "plain-access-2" {
		t.Fatalf("expected automatic token refresh to plain-access-2, got tok=%q refreshed=%v err=%v", freshTok, refreshCalled, err)
	}

	if err := svc.Disconnect(context.Background(), 1, db.ProviderGSC); err != nil {
		t.Fatalf("Disconnect failed: %v", err)
	}
	if !revokedCalled {
		t.Fatal("expected Google revoke endpoint to be called")
	}
	revokedConn, _ := store.GetOAuthConnection(context.Background(), 1, db.ProviderGSC)
	if revokedConn.Status != "revoked" || revokedConn.AccessTokenEnc != "" {
		t.Fatalf("expected revoked empty token state, got %+v", revokedConn)
	}
}

func TestGSCGA4AndGBPCapabilitySync(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/webmasters/sites", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"siteEntry": []map[string]string{
				{"siteUrl": "sc-domain:macwelltechnologies.com", "permissionLevel": "siteOwner"},
			},
		})
	})
	mux.HandleFunc("/webmasters/sites/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/searchAnalytics/query") {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"rows": []map[string]any{
					{
						"keys":        []string{"2026-12-12", "custom software amreli", "https://macwelltechnologies.com/", "ind", "MOBILE"},
						"clicks":      8,
						"impressions": 150,
						"ctr":         0.0533,
						"position":    5.2,
					},
				},
			})
			return
		}
		if strings.HasSuffix(r.URL.Path, "/sitemaps") {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"sitemap": []map[string]any{
					{"path": "https://macwelltechnologies.com/sitemap.xml", "isPending": false, "warnings": "0", "errors": "0"},
				},
			})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})
	mux.HandleFunc("/sc/urlInspection/index:inspect", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"inspectionResult": map[string]any{
				"indexStatusResult": map[string]string{
					"verdict":         "PASS",
					"coverageState":   "Submitted and indexed",
					"indexingState":   "INDEXING_ALLOWED",
					"robotsTxtState":  "ALLOWED",
					"pageFetchState":  "SUCCESSFUL",
					"googleCanonical": "https://macwelltechnologies.com/",
					"userCanonical":   "https://macwelltechnologies.com/",
				},
			},
		})
	})
	mux.HandleFunc("/ga4admin/accountSummaries", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"accountSummaries": []map[string]any{
				{"propertySummaries": []map[string]string{{"property": "properties/999001", "displayName": "Macwell Web"}}},
			},
		})
	})
	mux.HandleFunc("/ga4data/properties/999001:runReport", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"rows": []map[string]any{
				{
					"dimensionValues": []map[string]string{{"value": "20261212"}, {"value": "/services"}, {"value": "Organic Search"}},
					"metricValues":    []map[string]string{{"value": "45"}, {"value": "35"}, {"value": "0.777"}, {"value": "3"}},
				},
			},
		})
	})
	mux.HandleFunc("/gbpaccount/accounts", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":{"code":429,"message":"Quota exceeded for quota metric 'Requests' (0 QPM)"}}`))
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	store := newFakeStore()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc, err := NewService(testGoogleConfig(), store, log)
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}
	svc.WithEndpoints(Endpoints{
		WebmastersAPI: srv.URL + "/webmasters",
		SearchConsole: srv.URL + "/sc",
		GA4AdminAPI:   srv.URL + "/ga4admin",
		GA4DataAPI:    srv.URL + "/ga4data",
		GBPAccountAPI: srv.URL + "/gbpaccount",
	})

	// Seed encrypted active tokens for GSC, GA4, and GBP.
	future := time.Now().UTC().Add(time.Hour)
	for _, p := range []string{db.ProviderGSC, db.ProviderGA4, db.ProviderGBP} {
		rawToken, _ := crypto.EncryptGCM(svc.encKey, []byte("token-"+p))
		prop := ""
		if p == db.ProviderGSC {
			prop = "sc-domain:macwelltechnologies.com"
		} else if p == db.ProviderGA4 {
			prop = "properties/999001"
		}
		_ = store.UpsertOAuthConnection(context.Background(), db.OAuthConnectionRecord{
			SiteID: 1, Provider: p, PropertyURI: prop, AccessTokenEnc: rawToken, TokenExpiresAt: &future, Status: "connected",
		}, 1)
	}

	props, err := svc.ListGSCProperties(context.Background(), 1)
	if err != nil || len(props) != 1 || props[0].PermissionLevel != "siteOwner" {
		t.Fatalf("ListGSCProperties failed: %+v err=%v", props, err)
	}

	syncRes, err := svc.SyncGSCIncremental(context.Background(), 1)
	if err != nil || syncRes.RowsSynced != 1 || syncRes.SitemapsSync != 1 {
		t.Fatalf("SyncGSCIncremental failed: %+v err=%v", syncRes, err)
	}

	insp, err := svc.InspectURL(context.Background(), 1, "https://macwelltechnologies.com/")
	if err != nil || insp.Verdict != "PASS" {
		t.Fatalf("InspectURL failed: %+v err=%v", insp, err)
	}

	// URL inspection must reject unrelated domains.
	if _, err := svc.InspectURL(context.Background(), 1, "https://unrelated.example/"); err == nil {
		t.Fatal("expected InspectURL to reject foreign domain")
	}

	gaProps, err := svc.ListGA4Properties(context.Background(), 1)
	if err != nil || len(gaProps) != 1 {
		t.Fatalf("ListGA4Properties failed: %+v err=%v", gaProps, err)
	}
	gaCount, err := svc.SyncGA4OrganicLandingPages(context.Background(), 1, 28)
	if err != nil || gaCount != 1 {
		t.Fatalf("SyncGA4OrganicLandingPages failed: count=%d err=%v", gaCount, err)
	}

	// GBP 0 QPM must return ErrPendingApproval and record pending_approval cleanly.
	gbpRes, err := svc.SyncGBPLocations(context.Background(), 1)
	if !errors.Is(err, ErrPendingApproval) || gbpRes.AccessStatus != "pending_approval" {
		t.Fatalf("expected ErrPendingApproval for GBP 0 QPM, got res=%+v err=%v", gbpRes, err)
	}
}

func TestDefaultEndpointsAndGoogleErrorFormatting(t *testing.T) {
	ep := DefaultEndpoints()
	if ep.WebmastersAPI != "https://searchconsole.googleapis.com/webmasters/v3" {
		t.Fatalf("expected official searchconsole.googleapis.com base URL, got %q", ep.WebmastersAPI)
	}
	err := (&googleAPIError{
		Status: 403,
		Body:   `{"error":{"code":403,"message":"Google Search Console API has not been used in project","status":"PERMISSION_DENIED"}}`,
	}).Error()
	if !strings.Contains(err, "PERMISSION_DENIED") || !strings.Contains(err, "Google Search Console API") {
		t.Fatalf("expected parsed google error summary, got %q", err)
	}
}
