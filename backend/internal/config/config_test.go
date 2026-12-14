package config

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"
)

func validBaseConfig() Config {
	return Config{
		AppEnv:             "development",
		AppName:            "Macwell SEO Platform",
		AppBaseURL:         "http://localhost:3021",
		TargetSiteDomain:   "macwelltechnologies.com",
		TargetSiteURL:      "https://macwelltechnologies.com",
		BackendPort:        8086,
		CORSAllowedOrigins: []string{"http://localhost:3021"},
		SessionSecret:      strings.Repeat("x", 32),
		TokenEncryptionKey: strings.Repeat("ab", 32),
		SessionTTL:         24 * time.Hour,
		CookieSecure:       false,
		RateLimitRPS:       10,
		RateLimitBurst:     20,
		DBHost:             "127.0.0.1",
		DBPort:             3306,
		DBName:             "macwell_seo",
		DBUser:             "macwell_seo_app",
		DBPassword:         "secret-dev-password",
		DBMaxOpenConns:     20,
		DBMaxIdleConns:     5,
		DBConnMaxLifetime:  15 * time.Minute,
		LogLevel:           "info",
		LogFormat:          "json",
	}
}

func TestConfigValidate(t *testing.T) {
	t.Run("valid development config", func(t *testing.T) {
		cfg := validBaseConfig()
		if err := cfg.Validate(); err != nil {
			t.Fatalf("expected valid config, got: %v", err)
		}
	})

	t.Run("rejects short session secret", func(t *testing.T) {
		cfg := validBaseConfig()
		cfg.SessionSecret = "too-short"
		if err := cfg.Validate(); err == nil {
			t.Fatal("expected error for short SESSION_SECRET")
		}
	})

	t.Run("rejects non-hex encryption key", func(t *testing.T) {
		cfg := validBaseConfig()
		cfg.TokenEncryptionKey = strings.Repeat("z", 64)
		if err := cfg.Validate(); err == nil {
			t.Fatal("expected error for non-hex TOKEN_ENCRYPTION_KEY")
		}
	})

	t.Run("rejects insecure production defaults", func(t *testing.T) {
		cfg := validBaseConfig()
		cfg.AppEnv = "production"
		cfg.CookieSecure = false
		if err := cfg.Validate(); err == nil {
			t.Fatal("expected error when COOKIE_SECURE is false in production")
		}

		cfg.CookieSecure = true
		cfg.TokenEncryptionKey = strings.Repeat("0", 64)
		if err := cfg.Validate(); err == nil {
			t.Fatal("expected error when TOKEN_ENCRYPTION_KEY is all zeros in production")
		}
	})
}

func TestConfigLogValueRedactsSecrets(t *testing.T) {
	cfg := validBaseConfig()
	cfg.GoogleOAuthClientSecret = "google-secret-value-123"
	cfg.GooglePSIAPIKey = "psi-api-key-value-456"
	cfg.GitHubToken = "gh-token-secret-789"
	cfg.WebsiteRepoToken = "website-repo-token-secret-555"
	cfg.LiteLLMAPIKey = "litellm-secret-key-012"
	cfg.AIReviewerAPIKey = "reviewer-secret-key-888"
	cfg.AISecondaryAPIKey = "secondary-secret-key-999"
	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))
	log.Info("config loaded", "config", cfg)

	out := buf.String()
	for _, secret := range []string{
		cfg.DBPassword,
		cfg.SessionSecret,
		cfg.TokenEncryptionKey,
		cfg.GoogleOAuthClientSecret,
		cfg.GooglePSIAPIKey,
		cfg.GitHubToken,
		cfg.WebsiteRepoToken,
		cfg.LiteLLMAPIKey,
		cfg.AIReviewerAPIKey,
		cfg.AISecondaryAPIKey,
	} {
		if strings.Contains(out, secret) {
			t.Fatalf("secret leaked in structured logs: %s", out)
		}
	}
	if !strings.Contains(out, "[REDACTED]") {
		t.Fatalf("expected [REDACTED] markers in logs: %s", out)
	}
}

func TestWebsiteRepoConfigured(t *testing.T) {
	cfg := validBaseConfig()
	if cfg.WebsiteRepoConfigured() {
		t.Fatal("expected website repo unconfigured by default")
	}
	cfg.WebsiteRepoOwner = "savangajera7"
	cfg.WebsiteRepoName = "macwell"
	cfg.GitHubToken = "org-only-token"
	if cfg.WebsiteRepoConfigured() {
		t.Fatal("should not reuse different-owner GITHUB_TOKEN without WEBSITE_REPO_TOKEN")
	}
	cfg.WebsiteRepoToken = "website-scoped-token"
	if !cfg.WebsiteRepoConfigured() {
		t.Fatal("expected website repo configured when dedicated token is set")
	}
	if cfg.WebsiteRepoSlug() != "savangajera7/macwell" {
		t.Fatalf("unexpected slug: %q", cfg.WebsiteRepoSlug())
	}
}
