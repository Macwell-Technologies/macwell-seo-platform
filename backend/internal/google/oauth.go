package google

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/crypto"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
)

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	Scope        string `json:"scope"`
	TokenType    string `json:"token_type"`
}

type userInfoResponse struct {
	Email string `json:"email"`
}

// ScopesForProvider returns the least-privilege official Google OAuth 2.0 scopes for a provider.
func ScopesForProvider(provider string, readOnly bool) ([]string, error) {
	switch provider {
	case db.ProviderGSC:
		scope := "https://www.googleapis.com/auth/webmasters"
		if readOnly {
			scope = "https://www.googleapis.com/auth/webmasters.readonly"
		}
		return []string{scope, "openid", "email"}, nil
	case db.ProviderGA4:
		return []string{"https://www.googleapis.com/auth/analytics.readonly", "openid", "email"}, nil
	case db.ProviderGBP:
		return []string{"https://www.googleapis.com/auth/business.manage", "openid", "email"}, nil
	default:
		return nil, fmt.Errorf("unsupported provider %q", provider)
	}
}

// BeginAuth initiates an OAuth 2.0 + PKCE authorization flow and persists the single-use CSRF state.
func (s *Service) BeginAuth(ctx context.Context, userID, siteID uint64, provider string, readOnly bool) (string, error) {
	if !s.cfg.GoogleOAuthConfigured() {
		return "", ErrOAuthNotConfigured
	}
	if _, err := s.store.GetSiteByID(ctx, siteID); err != nil {
		return "", err
	}

	scopes, err := ScopesForProvider(provider, readOnly)
	if err != nil {
		return "", err
	}

	rawState, err := crypto.GenerateRandomToken(32)
	if err != nil {
		return "", err
	}
	verifier, err := crypto.GenerateRandomToken(32)
	if err != nil {
		return "", err
	}
	verifierEnc, err := crypto.EncryptGCM(s.encKey, []byte(verifier))
	if err != nil {
		return "", err
	}

	scopesText := strings.Join(scopes, " ")
	stateHash := crypto.HashTokenSHA256(rawState)
	if err := s.store.CreateOAuthState(ctx, stateHash, userID, siteID, provider, verifierEnc, scopesText, time.Now().UTC().Add(15*time.Minute)); err != nil {
		return "", err
	}

	challengeSum := sha256.Sum256([]byte(verifier))
	codeChallenge := base64.RawURLEncoding.EncodeToString(challengeSum[:])

	q := url.Values{}
	q.Set("client_id", s.cfg.GoogleOAuthClientID)
	q.Set("redirect_uri", s.cfg.GoogleOAuthRedirectURL)
	q.Set("response_type", "code")
	q.Set("scope", scopesText)
	q.Set("access_type", "offline")
	q.Set("prompt", "consent")
	q.Set("include_granted_scopes", "true")
	q.Set("state", rawState)
	q.Set("code_challenge", codeChallenge)
	q.Set("code_challenge_method", "S256")

	return s.endpoints.AuthURL + "?" + q.Encode(), nil
}

// HandleCallback validates state, exchanges the authorization code, encrypts tokens at rest, and saves the connection.
func (s *Service) HandleCallback(ctx context.Context, state, code string) (db.OAuthConnectionRecord, error) {
	if !s.cfg.GoogleOAuthConfigured() {
		return db.OAuthConnectionRecord{}, ErrOAuthNotConfigured
	}
	if strings.TrimSpace(state) == "" || strings.TrimSpace(code) == "" {
		return db.OAuthConnectionRecord{}, ErrInvalidOAuthState
	}

	stateRec, err := s.store.ConsumeOAuthState(ctx, crypto.HashTokenSHA256(state))
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			return db.OAuthConnectionRecord{}, ErrInvalidOAuthState
		}
		return db.OAuthConnectionRecord{}, err
	}

	verifierBytes, err := crypto.DecryptGCM(s.encKey, stateRec.CodeVerifierEnc)
	if err != nil {
		return db.OAuthConnectionRecord{}, fmt.Errorf("decrypt code verifier: %w", err)
	}

	form := url.Values{}
	form.Set("code", code)
	form.Set("client_id", s.cfg.GoogleOAuthClientID)
	form.Set("client_secret", s.cfg.GoogleOAuthClientSecret)
	form.Set("redirect_uri", s.cfg.GoogleOAuthRedirectURL)
	form.Set("grant_type", "authorization_code")
	form.Set("code_verifier", string(verifierBytes))

	var tokResp tokenResponse
	if _, err := postFormJSON(ctx, s.httpClient, s.endpoints.OAuthExchangeURL, form, &tokResp); err != nil {
		return db.OAuthConnectionRecord{}, fmt.Errorf("exchange authorization code: %w", err)
	}
	if tokResp.AccessToken == "" {
		return db.OAuthConnectionRecord{}, errors.New("google returned empty access token")
	}

	accountEmail := ""
	var ui userInfoResponse
	if _, uiErr := s.doAuthorizedJSON(ctx, http.MethodGet, s.endpoints.UserInfoURL, tokResp.AccessToken, nil, &ui); uiErr == nil {
		accountEmail = strings.TrimSpace(ui.Email)
	}

	accessEnc, err := crypto.EncryptGCM(s.encKey, []byte(tokResp.AccessToken))
	if err != nil {
		return db.OAuthConnectionRecord{}, err
	}
	refreshEnc := ""
	if tokResp.RefreshToken != "" {
		refreshEnc, err = crypto.EncryptGCM(s.encKey, []byte(tokResp.RefreshToken))
		if err != nil {
			return db.OAuthConnectionRecord{}, err
		}
	}

	var exp *time.Time
	if tokResp.ExpiresIn > 0 {
		t := time.Now().UTC().Add(time.Duration(tokResp.ExpiresIn) * time.Second)
		exp = &t
	}

	scopes := stateRec.ScopesText
	if tokResp.Scope != "" {
		scopes = tokResp.Scope
	}

	conn := db.OAuthConnectionRecord{
		SiteID:          stateRec.SiteID,
		Provider:        stateRec.Provider,
		AccountEmail:    accountEmail,
		ScopesText:      scopes,
		AccessTokenEnc:  accessEnc,
		RefreshTokenEnc: refreshEnc,
		KeyVersion:      1,
		TokenExpiresAt:  exp,
		Status:          "connected",
	}
	if err := s.store.UpsertOAuthConnection(ctx, conn, stateRec.UserID); err != nil {
		return db.OAuthConnectionRecord{}, err
	}
	return s.store.GetOAuthConnection(ctx, stateRec.SiteID, stateRec.Provider)
}

func (s *Service) exchangeRefreshToken(ctx context.Context, refreshToken string) (tokenResponse, error) {
	form := url.Values{}
	form.Set("client_id", s.cfg.GoogleOAuthClientID)
	form.Set("client_secret", s.cfg.GoogleOAuthClientSecret)
	form.Set("refresh_token", refreshToken)
	form.Set("grant_type", "refresh_token")

	var tokResp tokenResponse
	if _, err := postFormJSON(ctx, s.httpClient, s.endpoints.OAuthExchangeURL, form, &tokResp); err != nil {
		return tokenResponse{}, err
	}
	if tokResp.AccessToken == "" {
		return tokenResponse{}, errors.New("empty refreshed access token")
	}
	return tokResp, nil
}

// Disconnect revokes stored tokens at Google (best-effort) and marks the DB connection revoked.
func (s *Service) Disconnect(ctx context.Context, siteID uint64, provider string) error {
	conn, err := s.store.GetOAuthConnection(ctx, siteID, provider)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			return ErrNotConnected
		}
		return err
	}

	tokenToRevoke := ""
	if conn.RefreshTokenEnc != "" {
		if dec, decErr := crypto.DecryptGCM(s.encKey, conn.RefreshTokenEnc); decErr == nil {
			tokenToRevoke = string(dec)
		}
	} else if conn.AccessTokenEnc != "" {
		if dec, decErr := crypto.DecryptGCM(s.encKey, conn.AccessTokenEnc); decErr == nil {
			tokenToRevoke = string(dec)
		}
	}

	if tokenToRevoke != "" {
		form := url.Values{}
		form.Set("token", tokenToRevoke)
		_, _ = postFormJSON(ctx, s.httpClient, s.endpoints.RevokeURL, form, nil)
	}

	return s.store.RevokeOAuthConnection(ctx, siteID, provider)
}
