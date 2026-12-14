package google

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/config"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/crypto"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
)

const (
	// Soft safety guardrails kept conservatively below official Google limits.
	DailyURLInspectionSoftCap = 1800
	DailyGA4RequestSoftCap    = 1000
	MaxAnalyticsPagesPerSync  = 20
)

var (
	ErrOAuthNotConfigured = errors.New("google OAuth credentials are not configured on the server")
	ErrNotConnected       = errors.New("google provider is not connected for this site")
	ErrPropertyNotSet     = errors.New("google property has not been selected for this site")
	ErrQuotaExceeded      = errors.New("google API quota limit reached; try again later")
	ErrPendingApproval    = errors.New("google API access requires project approval (0 QPM quota)")
	ErrInvalidOAuthState  = errors.New("invalid or expired OAuth state")
)

// Endpoints allows overriding official Google API base URLs in unit tests.
type Endpoints struct {
	AuthURL          string
	OAuthExchangeURL string
	RevokeURL        string
	UserInfoURL      string
	WebmastersAPI    string
	SearchConsole    string
	GA4AdminAPI      string
	GA4DataAPI       string
	GBPAccountAPI    string
	GBPInfoAPI       string
}

// DefaultEndpoints returns official production Google REST API base URLs.
func DefaultEndpoints() Endpoints {
	return Endpoints{
		AuthURL:          "https://accounts.google.com/o/oauth2/v2/auth",
		OAuthExchangeURL: "https://oauth2.googleapis.com/token",
		RevokeURL:        "https://oauth2.googleapis.com/revoke",
		UserInfoURL:      "https://www.googleapis.com/oauth2/v2/userinfo",
		WebmastersAPI:    "https://searchconsole.googleapis.com/webmasters/v3",
		SearchConsole:    "https://searchconsole.googleapis.com/v1",
		GA4AdminAPI:      "https://analyticsadmin.googleapis.com/v1beta",
		GA4DataAPI:       "https://analyticsdata.googleapis.com/v1beta",
		GBPAccountAPI:    "https://mybusinessaccountmanagement.googleapis.com/v1",
		GBPInfoAPI:       "https://mybusinessbusinessinformation.googleapis.com/v1",
	}
}

// Service coordinates OAuth token management and official Google API integrations.
type Service struct {
	cfg        config.Config
	store      db.Store
	log        *slog.Logger
	encKey     []byte
	httpClient *http.Client
	endpoints  Endpoints
	refreshMu  sync.Mutex
}

// NewService constructs a Google integration Service with AES-256-GCM encryption support.
func NewService(cfg config.Config, store db.Store, log *slog.Logger) (*Service, error) {
	key, err := crypto.ParseHexKey(cfg.TokenEncryptionKey)
	if err != nil {
		return nil, fmt.Errorf("parse token encryption key: %w", err)
	}
	return &Service{
		cfg:    cfg,
		store:  store,
		log:    log,
		encKey: key,
		httpClient: &http.Client{
			Timeout: 25 * time.Second,
		},
		endpoints: DefaultEndpoints(),
	}, nil
}

// WithEndpoints clones or updates endpoints (intended for deterministic test suites).
func (s *Service) WithEndpoints(ep Endpoints) *Service {
	s.endpoints = ep
	return s
}

type googleAPIError struct {
	Status int
	Body   string
}

func (e *googleAPIError) Error() string {
	var parsed struct {
		Error struct {
			Status  string `json:"status"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal([]byte(e.Body), &parsed) == nil && strings.TrimSpace(parsed.Error.Message) != "" {
		msg := strings.TrimSpace(parsed.Error.Message)
		if len(msg) > 240 {
			msg = msg[:240]
		}
		if parsed.Error.Status != "" {
			return fmt.Sprintf("google api status %d (%s): %s", e.Status, parsed.Error.Status, msg)
		}
		return fmt.Sprintf("google api status %d: %s", e.Status, msg)
	}
	return fmt.Sprintf("google api status %d", e.Status)
}

func (s *Service) ensureAccessToken(ctx context.Context, siteID uint64, provider string) (db.OAuthConnectionRecord, string, error) {
	conn, err := s.store.GetOAuthConnection(ctx, siteID, provider)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			return db.OAuthConnectionRecord{}, "", ErrNotConnected
		}
		return db.OAuthConnectionRecord{}, "", err
	}
	if conn.Status == "revoked" || conn.AccessTokenEnc == "" {
		return conn, "", ErrNotConnected
	}

	accessBytes, err := crypto.DecryptGCM(s.encKey, conn.AccessTokenEnc)
	if err != nil {
		return conn, "", fmt.Errorf("decrypt access token: %w", err)
	}

	needsRefresh := conn.TokenExpiresAt != nil && conn.TokenExpiresAt.Before(time.Now().UTC().Add(2*time.Minute))
	if !needsRefresh {
		return conn, string(accessBytes), nil
	}

	if conn.RefreshTokenEnc == "" {
		_ = s.store.UpdateOAuthStatus(ctx, siteID, provider, "expired", "access token expired and no refresh token stored")
		return conn, "", ErrNotConnected
	}

	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()

	// Re-read in case a concurrent caller already refreshed this token.
	latest, err := s.store.GetOAuthConnection(ctx, siteID, provider)
	if err == nil && latest.TokenExpiresAt != nil && latest.TokenExpiresAt.After(time.Now().UTC().Add(2*time.Minute)) {
		freshBytes, decErr := crypto.DecryptGCM(s.encKey, latest.AccessTokenEnc)
		if decErr == nil {
			return latest, string(freshBytes), nil
		}
	}

	refreshBytes, err := crypto.DecryptGCM(s.encKey, conn.RefreshTokenEnc)
	if err != nil {
		return conn, "", fmt.Errorf("decrypt refresh token: %w", err)
	}

	tokResp, err := s.exchangeRefreshToken(ctx, string(refreshBytes))
	if err != nil {
		_ = s.store.UpdateOAuthStatus(ctx, siteID, provider, "expired", err.Error())
		return conn, "", fmt.Errorf("refresh token: %w", err)
	}

	encAccess, err := crypto.EncryptGCM(s.encKey, []byte(tokResp.AccessToken))
	if err != nil {
		return conn, "", fmt.Errorf("encrypt refreshed access token: %w", err)
	}
	encRefresh := ""
	if tokResp.RefreshToken != "" {
		encRefresh, err = crypto.EncryptGCM(s.encKey, []byte(tokResp.RefreshToken))
		if err != nil {
			return conn, "", fmt.Errorf("encrypt rotated refresh token: %w", err)
		}
	}

	var exp *time.Time
	if tokResp.ExpiresIn > 0 {
		t := time.Now().UTC().Add(time.Duration(tokResp.ExpiresIn) * time.Second)
		exp = &t
	}

	if err := s.store.UpdateOAuthTokens(ctx, conn.ID, encAccess, encRefresh, exp, "connected", ""); err != nil {
		return conn, "", err
	}
	conn.TokenExpiresAt = exp
	conn.Status = "connected"
	return conn, tokResp.AccessToken, nil
}

func (s *Service) doAuthorizedJSON(ctx context.Context, method, targetURL, accessToken string, reqBody, dst any) (int, error) {
	var bodyReader io.Reader
	if reqBody != nil {
		raw, err := json.Marshal(reqBody)
		if err != nil {
			return 0, fmt.Errorf("marshal request body: %w", err)
		}
		bodyReader = bytes.NewReader(raw)
	}

	req, err := http.NewRequestWithContext(ctx, method, targetURL, bodyReader)
	if err != nil {
		return 0, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return 0, fmt.Errorf("google http request failed: %w", err)
	}
	defer resp.Body.Close()

	rawResp, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return resp.StatusCode, fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return resp.StatusCode, &googleAPIError{Status: resp.StatusCode, Body: string(rawResp)}
	}
	if dst != nil && len(rawResp) > 0 {
		if err := json.Unmarshal(rawResp, dst); err != nil {
			return resp.StatusCode, fmt.Errorf("decode google json response: %w", err)
		}
	}
	return resp.StatusCode, nil
}

func postFormJSON(ctx context.Context, client *http.Client, endpoint string, form url.Values, dst any) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return 0, fmt.Errorf("build form request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("form http request failed: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return resp.StatusCode, fmt.Errorf("read form response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return resp.StatusCode, &googleAPIError{Status: resp.StatusCode, Body: string(raw)}
	}
	if dst != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, dst); err != nil {
			return resp.StatusCode, fmt.Errorf("decode form json: %w", err)
		}
	}
	return resp.StatusCode, nil
}
