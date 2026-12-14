package config

import (
	"bufio"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds validated environment configuration for the platform backend.
type Config struct {
	AppEnv                   string
	AppName                  string
	AppBaseURL               string
	TargetSiteDomain         string
	TargetSiteURL            string
	BackendPort              int
	CORSAllowedOrigins       []string
	SessionSecret            string
	TokenEncryptionKey       string
	SessionTTL               time.Duration
	CookieSecure             bool
	RateLimitRPS             float64
	RateLimitBurst           int
	AutoPublishEnabled       bool
	DBHost                   string
	DBPort                   int
	DBName                   string
	DBUser                   string
	DBPassword               string
	DBTLSMode                string
	DBMaxOpenConns           int
	DBMaxIdleConns           int
	DBConnMaxLifetime        time.Duration
	LogLevel                 string
	LogFormat                string
	BootstrapAdminEmail      string
	BootstrapAdminName       string
	BootstrapAdminPass       string
	GoogleOAuthClientID      string
	GoogleOAuthClientSecret  string
	GoogleOAuthRedirectURL   string
	GooglePSIAPIKey          string
	AgentEnabled             bool
	AgentTimezone            string
	AgentWorkerConcurrency   int
	AgentPollInterval        time.Duration
	AgentMemoryLimitMB       int
	AgentCPULoadLimit        float64
	AgentMaxQueueSize        int
	GitHubToken              string
	GitHubOwner              string
	GitHubRepo               string
	GitHubBaseBranch         string
	GitHubAPIBaseURL         string
	GitHubPROnly             bool
	WebsiteRepoPath          string
	WebsiteRepoOwner         string
	WebsiteRepoName          string
	WebsiteRepoBranch        string
	WebsiteRepoToken         string
	WebsiteRepoFramework     string
	WebsitePROnly            bool
	LiteLLMBaseURL           string
	LiteLLMAPIKey            string
	LiteLLMModel             string
	LiteLLMFallbackModel     string
	LiteLLMTimeout           time.Duration
	LiteLLMMaxTokens         int
	LiteLLMDailyTokenBudget  int
	LiteLLMDailyCostBudget   float64
	AIReviewerBaseURL        string
	AIReviewerAPIKey         string
	AIReviewerModel          string
	AIReviewerFallbackModel  string
	AISecondaryBaseURL       string
	AISecondaryAPIKey        string
	AISecondaryModel         string
	AISecondaryFallbackModel string
}

// AIProviderConfig describes one OpenAI-compatible AI model endpoint (author, reviewer, or extra pool).
type AIProviderConfig struct {
	Name          string
	Role          string
	BaseURL       string
	APIKey        string
	Model         string
	FallbackModel string
}

// Load reads environment variables (optionally loading a local .env file outside production)
// and validates every required field.
func Load() (Config, error) {
	if err := loadLocalDotEnv(); err != nil {
		return Config{}, err
	}

	appEnv := strings.ToLower(getEnvDefault("APP_ENV", "development"))
	cfg := Config{
		AppEnv:                   appEnv,
		AppName:                  getEnvDefault("APP_NAME", "Macwell SEO Platform"),
		AppBaseURL:               getEnvDefault("APP_BASE_URL", "http://localhost:3021"),
		TargetSiteDomain:         getEnvDefault("TARGET_SITE_DOMAIN", "macwelltechnologies.com"),
		TargetSiteURL:            getEnvDefault("TARGET_SITE_URL", "https://macwelltechnologies.com"),
		BackendPort:              getEnvInt("BACKEND_PORT", 8086),
		CORSAllowedOrigins:       splitCSV(getEnvDefault("CORS_ALLOWED_ORIGINS", "http://localhost:3021")),
		SessionSecret:            os.Getenv("SESSION_SECRET"),
		TokenEncryptionKey:       os.Getenv("TOKEN_ENCRYPTION_KEY"),
		SessionTTL:               time.Duration(getEnvInt("SESSION_TTL_HOURS", 24)) * time.Hour,
		CookieSecure:             getEnvBool("COOKIE_SECURE", appEnv == "production"),
		RateLimitRPS:             getEnvFloat("RATE_LIMIT_RPS", 10),
		RateLimitBurst:           getEnvInt("RATE_LIMIT_BURST", 20),
		AutoPublishEnabled:       getEnvBool("AUTO_PUBLISH_ENABLED", false),
		DBHost:                   getEnvDefault("DB_HOST", "127.0.0.1"),
		DBPort:                   getEnvInt("DB_PORT", 3306),
		DBName:                   getEnvDefault("DB_NAME", "macwell_seo"),
		DBUser:                   getEnvDefault("DB_USER", "macwell_seo_app"),
		DBPassword:               os.Getenv("DB_PASSWORD"),
		DBTLSMode:                getEnvDefault("DB_TLS_MODE", "false"),
		DBMaxOpenConns:           getEnvInt("DB_MAX_OPEN_CONNS", 20),
		DBMaxIdleConns:           getEnvInt("DB_MAX_IDLE_CONNS", 5),
		DBConnMaxLifetime:        time.Duration(getEnvInt("DB_CONN_MAX_LIFETIME_MINUTES", 15)) * time.Minute,
		LogLevel:                 strings.ToLower(getEnvDefault("LOG_LEVEL", "info")),
		LogFormat:                strings.ToLower(getEnvDefault("LOG_FORMAT", "json")),
		BootstrapAdminEmail:      strings.TrimSpace(os.Getenv("BOOTSTRAP_ADMIN_EMAIL")),
		BootstrapAdminName:       strings.TrimSpace(os.Getenv("BOOTSTRAP_ADMIN_NAME")),
		BootstrapAdminPass:       os.Getenv("BOOTSTRAP_ADMIN_PASSWORD"),
		GoogleOAuthClientID:      strings.TrimSpace(os.Getenv("GOOGLE_OAUTH_CLIENT_ID")),
		GoogleOAuthClientSecret:  strings.TrimSpace(os.Getenv("GOOGLE_OAUTH_CLIENT_SECRET")),
		GoogleOAuthRedirectURL:   getEnvDefault("GOOGLE_OAUTH_REDIRECT_URL", "http://localhost:8086/api/v1/integrations/google/callback"),
		GooglePSIAPIKey:          strings.TrimSpace(os.Getenv("GOOGLE_PSI_API_KEY")),
		AgentEnabled:             getEnvBool("AGENT_ENABLED", true),
		AgentTimezone:            getEnvDefault("AGENT_TIMEZONE", "Asia/Kolkata"),
		AgentWorkerConcurrency:   getEnvInt("AGENT_WORKER_CONCURRENCY", 2),
		AgentPollInterval:        time.Duration(getEnvInt("AGENT_POLL_INTERVAL_SECONDS", 15)) * time.Second,
		AgentMemoryLimitMB:       getEnvInt("AGENT_MEMORY_LIMIT_MB", 750),
		AgentCPULoadLimit:        getEnvFloat("AGENT_CPU_LOAD_LIMIT", 3.2),
		AgentMaxQueueSize:        getEnvInt("AGENT_MAX_QUEUE_SIZE", 200),
		GitHubToken:              strings.TrimSpace(os.Getenv("GITHUB_TOKEN")),
		GitHubOwner:              getEnvDefault("GITHUB_OWNER", "Macwell-Technologies"),
		GitHubRepo:               getEnvDefault("GITHUB_REPO", "macwell-seo-platform"),
		GitHubBaseBranch:         getEnvDefault("GITHUB_BASE_BRANCH", "main"),
		GitHubAPIBaseURL:         getEnvDefault("GITHUB_API_BASE_URL", "https://api.github.com"),
		GitHubPROnly:             getEnvBool("GITHUB_PR_ONLY", true),
		WebsiteRepoPath:          strings.TrimSpace(os.Getenv("WEBSITE_REPO_PATH")),
		WebsiteRepoOwner:         strings.TrimSpace(os.Getenv("WEBSITE_REPO_OWNER")),
		WebsiteRepoName:          strings.TrimSpace(os.Getenv("WEBSITE_REPO_NAME")),
		WebsiteRepoBranch:        getEnvDefault("WEBSITE_REPO_BRANCH", "main"),
		WebsiteRepoToken:         strings.TrimSpace(os.Getenv("WEBSITE_REPO_TOKEN")),
		WebsiteRepoFramework:     getEnvDefault("WEBSITE_REPO_FRAMEWORK", "nextjs-ts-pnpm"),
		WebsitePROnly:            getEnvBool("WEBSITE_PR_ONLY", true),
		LiteLLMBaseURL:           strings.TrimSpace(os.Getenv("LITELLM_BASE_URL")),
		LiteLLMAPIKey:            strings.TrimSpace(os.Getenv("LITELLM_API_KEY")),
		LiteLLMModel:             strings.TrimSpace(os.Getenv("LITELLM_MODEL")),
		LiteLLMFallbackModel:     strings.TrimSpace(os.Getenv("LITELLM_FALLBACK_MODEL")),
		LiteLLMTimeout:           time.Duration(getEnvInt("LITELLM_TIMEOUT_SECONDS", 30)) * time.Second,
		LiteLLMMaxTokens:         getEnvInt("LITELLM_MAX_TOKENS", 1200),
		LiteLLMDailyTokenBudget:  getEnvInt("LITELLM_DAILY_TOKEN_BUDGET", 100000),
		LiteLLMDailyCostBudget:   getEnvFloat("LITELLM_DAILY_COST_BUDGET_USD", 5.0),
		AIReviewerBaseURL:        strings.TrimSpace(os.Getenv("AI_REVIEWER_BASE_URL")),
		AIReviewerAPIKey:         strings.TrimSpace(os.Getenv("AI_REVIEWER_API_KEY")),
		AIReviewerModel:          strings.TrimSpace(os.Getenv("AI_REVIEWER_MODEL")),
		AIReviewerFallbackModel:  strings.TrimSpace(os.Getenv("AI_REVIEWER_FALLBACK_MODEL")),
		AISecondaryBaseURL:       strings.TrimSpace(os.Getenv("AI_SECONDARY_BASE_URL")),
		AISecondaryAPIKey:        strings.TrimSpace(os.Getenv("AI_SECONDARY_API_KEY")),
		AISecondaryModel:         strings.TrimSpace(os.Getenv("AI_SECONDARY_MODEL")),
		AISecondaryFallbackModel: strings.TrimSpace(os.Getenv("AI_SECONDARY_FALLBACK_MODEL")),
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Validate checks bounds, formats, and production secret hygiene.
func (c Config) Validate() error {
	switch c.AppEnv {
	case "development", "test", "staging", "production":
	default:
		return fmt.Errorf("invalid APP_ENV %q: must be development, test, staging, or production", c.AppEnv)
	}

	if c.BackendPort < 1 || c.BackendPort > 65535 {
		return fmt.Errorf("invalid BACKEND_PORT %d: must be between 1 and 65535", c.BackendPort)
	}
	if c.DBPort < 1 || c.DBPort > 65535 {
		return fmt.Errorf("invalid DB_PORT %d: must be between 1 and 65535", c.DBPort)
	}
	if strings.TrimSpace(c.DBHost) == "" {
		return fmt.Errorf("DB_HOST must not be empty")
	}
	if strings.TrimSpace(c.DBName) == "" {
		return fmt.Errorf("DB_NAME must not be empty")
	}
	if strings.TrimSpace(c.DBUser) == "" {
		return fmt.Errorf("DB_USER must not be empty")
	}
	if c.DBMaxOpenConns < 1 || c.DBMaxIdleConns < 0 || c.DBMaxIdleConns > c.DBMaxOpenConns {
		return fmt.Errorf("invalid DB connection pool bounds: max_open=%d max_idle=%d", c.DBMaxOpenConns, c.DBMaxIdleConns)
	}
	if c.SessionTTL <= 0 {
		return fmt.Errorf("SESSION_TTL_HOURS must be positive")
	}
	if c.RateLimitRPS <= 0 || c.RateLimitBurst < 1 {
		return fmt.Errorf("RATE_LIMIT_RPS and RATE_LIMIT_BURST must be positive")
	}
	if len(c.SessionSecret) < 32 {
		return fmt.Errorf("SESSION_SECRET must be at least 32 characters")
	}
	if len(c.TokenEncryptionKey) != 64 || !isHex(c.TokenEncryptionKey) {
		return fmt.Errorf("TOKEN_ENCRYPTION_KEY must be a 64-character hex string (32 bytes)")
	}
	if c.AppEnv == "production" {
		if strings.Contains(c.SessionSecret, "replace-with") {
			return fmt.Errorf("SESSION_SECRET must not use placeholder value in production")
		}
		if strings.Trim(c.TokenEncryptionKey, "0") == "" {
			return fmt.Errorf("TOKEN_ENCRYPTION_KEY must not be all zeros in production")
		}
		if strings.TrimSpace(c.DBPassword) == "" || strings.Contains(c.DBPassword, "replace-with") {
			return fmt.Errorf("DB_PASSWORD must be configured securely in production")
		}
		if !c.CookieSecure {
			return fmt.Errorf("COOKIE_SECURE must be true in production")
		}
	}

	switch c.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("invalid LOG_LEVEL %q", c.LogLevel)
	}
	switch c.LogFormat {
	case "json", "text":
	default:
		return fmt.Errorf("invalid LOG_FORMAT %q", c.LogFormat)
	}
	return nil
}

// LogValue implements slog.LogValuer so sensitive fields are never serialized to logs.
func (c Config) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("app_env", c.AppEnv),
		slog.String("app_name", c.AppName),
		slog.Int("backend_port", c.BackendPort),
		slog.String("target_site_domain", c.TargetSiteDomain),
		slog.String("db_host", c.DBHost),
		slog.Int("db_port", c.DBPort),
		slog.String("db_name", c.DBName),
		slog.String("db_user", c.DBUser),
		slog.String("db_password", "[REDACTED]"),
		slog.String("session_secret", "[REDACTED]"),
		slog.String("token_encryption_key", "[REDACTED]"),
		slog.Bool("cookie_secure", c.CookieSecure),
		slog.Bool("auto_publish_enabled", c.AutoPublishEnabled),
		slog.Bool("google_oauth_configured", c.GoogleOAuthConfigured()),
		slog.String("google_oauth_client_secret", "[REDACTED]"),
		slog.String("google_psi_api_key", "[REDACTED]"),
		slog.Bool("agent_enabled", c.AgentEnabled),
		slog.String("agent_timezone", c.AgentTimezone),
		slog.Int("agent_worker_concurrency", c.AgentWorkerConcurrency),
		slog.Bool("github_configured", c.GitHubConfigured()),
		slog.String("github_repo", c.GitHubOwner+"/"+c.GitHubRepo),
		slog.String("github_token", "[REDACTED]"),
		slog.Bool("website_repo_configured", c.WebsiteRepoConfigured()),
		slog.String("website_repo", c.WebsiteRepoSlug()),
		slog.String("website_repo_framework", c.WebsiteRepoFramework),
		slog.Bool("website_pr_only", c.WebsitePROnly),
		slog.String("website_repo_token", "[REDACTED]"),
		slog.Bool("litellm_configured", c.LiteLLMConfigured()),
		slog.String("litellm_model", c.LiteLLMModel),
		slog.String("litellm_api_key", "[REDACTED]"),
		slog.Bool("ai_reviewer_configured", c.AIReviewerConfigured()),
		slog.String("ai_reviewer_model", c.AIReviewerModel),
		slog.String("ai_reviewer_api_key", "[REDACTED]"),
		slog.String("ai_secondary_model", c.AISecondaryModel),
		slog.String("ai_secondary_api_key", "[REDACTED]"),
	)
}

// GoogleOAuthConfigured returns true when client ID, client secret, and redirect URL are present.
func (c Config) GoogleOAuthConfigured() bool {
	return c.GoogleOAuthClientID != "" && c.GoogleOAuthClientSecret != "" && c.GoogleOAuthRedirectURL != ""
}

// GitHubConfigured returns true when a repository-scoped token, owner, and repo are present.
func (c Config) GitHubConfigured() bool {
	return c.GitHubToken != "" && c.GitHubOwner != "" && c.GitHubRepo != ""
}

// WebsiteRepoConfigured returns true when a separate authorized website repository
// owner, name, and scoped repository token (or same-owner GitHub token) are configured.
func (c Config) WebsiteRepoConfigured() bool {
	if c.WebsiteRepoOwner == "" || c.WebsiteRepoName == "" {
		return false
	}
	if c.WebsiteRepoToken != "" {
		return true
	}
	return strings.EqualFold(c.WebsiteRepoOwner, c.GitHubOwner) && c.GitHubToken != ""
}

// WebsiteRepoSlug returns owner/repo when configured, or an empty string otherwise.
func (c Config) WebsiteRepoSlug() string {
	if c.WebsiteRepoOwner == "" || c.WebsiteRepoName == "" {
		return ""
	}
	return c.WebsiteRepoOwner + "/" + c.WebsiteRepoName
}

// LiteLLMConfigured returns true when at least one AI provider endpoint, key, and model alias are present.
func (c Config) LiteLLMConfigured() bool {
	return len(c.AIProviders()) > 0
}

// AIReviewerConfigured returns true when an independent reviewer provider/model is configured.
func (c Config) AIReviewerConfigured() bool {
	return c.AIReviewerBaseURL != "" && c.AIReviewerAPIKey != "" && c.AIReviewerModel != ""
}

// AIProviders returns all configured OpenAI-compatible AI providers in priority order without leaking secrets.
func (c Config) AIProviders() []AIProviderConfig {
	var list []AIProviderConfig
	if c.LiteLLMBaseURL != "" && c.LiteLLMAPIKey != "" && c.LiteLLMModel != "" {
		list = append(list, AIProviderConfig{
			Name:          "primary-author",
			Role:          "author",
			BaseURL:       c.LiteLLMBaseURL,
			APIKey:        c.LiteLLMAPIKey,
			Model:         c.LiteLLMModel,
			FallbackModel: c.LiteLLMFallbackModel,
		})
	}
	if c.AIReviewerBaseURL != "" && c.AIReviewerAPIKey != "" && c.AIReviewerModel != "" {
		list = append(list, AIProviderConfig{
			Name:          "independent-reviewer",
			Role:          "reviewer",
			BaseURL:       c.AIReviewerBaseURL,
			APIKey:        c.AIReviewerAPIKey,
			Model:         c.AIReviewerModel,
			FallbackModel: c.AIReviewerFallbackModel,
		})
	}
	if c.AISecondaryBaseURL != "" && c.AISecondaryAPIKey != "" && c.AISecondaryModel != "" {
		list = append(list, AIProviderConfig{
			Name:          "secondary-pool",
			Role:          "pool",
			BaseURL:       c.AISecondaryBaseURL,
			APIKey:        c.AISecondaryAPIKey,
			Model:         c.AISecondaryModel,
			FallbackModel: c.AISecondaryFallbackModel,
		})
	}
	return list
}

func loadLocalDotEnv() error {
	appEnv := strings.ToLower(os.Getenv("APP_ENV"))
	if appEnv == "production" || appEnv == "test" {
		return nil
	}

	candidates := []struct {
		dir  string
		file string
	}{
		{dir: ".", file: ".env"},
		{dir: "..", file: ".env"},
	}
	for _, c := range candidates {
		f, err := os.OpenInRoot(c.dir, c.file)
		if err != nil {
			continue
		}
		parseErr := parseDotEnvReader(f)
		_ = f.Close()
		if parseErr != nil {
			return fmt.Errorf("load %s/%s: %w", c.dir, c.file, parseErr)
		}
		break
	}
	return nil
}

func parseDotEnvReader(f *os.File) error {
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		return nil
	}
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
			val = val[1 : len(val)-1]
		}
		if key != "" && os.Getenv(key) == "" {
			_ = os.Setenv(key, val)
		}
	}
	return scanner.Err()
}

func getEnvDefault(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func getEnvInt(key string, def int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return -1
	}
	return n
}

func getEnvFloat(key string, def float64) float64 {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return -1
	}
	return f
}

func getEnvBool(key string, def bool) bool {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return def
	}
	return b
}

func splitCSV(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func isHex(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}
