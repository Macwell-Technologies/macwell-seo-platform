package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/auth"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/crypto"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
)

type loginRequest struct {
	Email    string `json:"email" validate:"required,email,max=255"`
	Password string `json:"password" validate:"required,min=10,max=256"`
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if details, err := decodeAndValidate(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", err.Error(), details...)
		return
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))
	user, err := s.store.GetUserByEmail(r.Context(), email)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, r, http.StatusUnauthorized, "invalid_credentials", "Invalid email or password")
			return
		}
		s.log.Error("login lookup failed", "error", err)
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Unable to process login")
		return
	}

	if !user.IsActive {
		writeError(w, r, http.StatusUnauthorized, "account_disabled", "This account has been disabled")
		return
	}

	ok, err := auth.VerifyPassword(req.Password, user.PasswordHash)
	if err != nil || !ok {
		writeError(w, r, http.StatusUnauthorized, "invalid_credentials", "Invalid email or password")
		return
	}

	rawToken, err := crypto.GenerateRandomToken(32)
	if err != nil {
		s.log.Error("session token generation failed", "error", err)
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Unable to create session")
		return
	}
	tokenHash := crypto.HashTokenSHA256(rawToken)
	expiresAt := time.Now().UTC().Add(s.cfg.SessionTTL)

	ip := clientIP(r)
	ua := r.UserAgent()
	if len(ua) > 512 {
		ua = ua[:512]
	}

	if err := s.store.CreateSession(r.Context(), user.ID, tokenHash, ua, ip, expiresAt); err != nil {
		s.log.Error("session insert failed", "error", err)
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Unable to persist session")
		return
	}
	_ = s.store.UpdateUserLastLogin(r.Context(), user.ID, time.Now().UTC())
	_ = s.store.InsertActivityLog(r.Context(), &user.ID, nil, "auth.login", "user", email, ip, "")

	http.SetCookie(w, buildSessionCookie(rawToken, expiresAt, int(s.cfg.SessionTTL.Seconds()), s.cfg.CookieSecure))

	writeJSON(w, http.StatusOK, map[string]any{
		"user": auth.AuthenticatedUser{
			ID:    user.ID,
			Email: user.Email,
			Name:  user.Name,
			Role:  user.Role,
		},
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(SessionCookieName); err == nil && cookie.Value != "" {
		tokenHash := crypto.HashTokenSHA256(cookie.Value)
		_ = s.store.DeleteSessionByTokenHash(r.Context(), tokenHash)
	}
	if user, ok := auth.UserFromContext(r.Context()); ok {
		_ = s.store.InsertActivityLog(r.Context(), &user.ID, nil, "auth.logout", "user", user.Email, clientIP(r), "")
	}

	http.SetCookie(w, buildSessionCookie("", time.Unix(0, 0).UTC(), -1, s.cfg.CookieSecure))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func buildSessionCookie(value string, expires time.Time, maxAge int, secure bool) *http.Cookie {
	// #nosec G124 -- Secure is enforced true in production via config.Validate(); false permitted only for local HTTP development.
	return &http.Cookie{
		Name:     SessionCookieName,
		Value:    value,
		Path:     "/",
		Expires:  expires,
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	}
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, r, http.StatusUnauthorized, "unauthorized", "Authentication required")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": user})
}
