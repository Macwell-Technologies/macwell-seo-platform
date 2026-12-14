-- Phase 3: Google OAuth PKCE states, incremental sync cursors, and API quota tracking
-- Compatible with MySQL 8.0.46 (InnoDB, utf8mb4_unicode_ci)

CREATE TABLE IF NOT EXISTS oauth_states (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    state_hash CHAR(64) NOT NULL,
    user_id BIGINT UNSIGNED NOT NULL,
    site_id BIGINT UNSIGNED NOT NULL,
    provider ENUM('google_search_console', 'google_analytics_4', 'google_business_profile', 'google_ads') NOT NULL,
    code_verifier_enc TEXT NOT NULL,
    scopes_text TEXT NOT NULL,
    expires_at DATETIME(6) NOT NULL,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id),
    UNIQUE KEY uq_oauth_states_hash (state_hash),
    KEY idx_oauth_states_expires (expires_at),
    CONSTRAINT fk_oauth_states_user FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE,
    CONSTRAINT fk_oauth_states_site FOREIGN KEY (site_id) REFERENCES sites (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS sync_cursors (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    site_id BIGINT UNSIGNED NOT NULL,
    provider VARCHAR(64) NOT NULL,
    cursor_key VARCHAR(128) NOT NULL,
    last_synced_date DATE NULL,
    last_status ENUM('idle', 'running', 'succeeded', 'failed') NOT NULL DEFAULT 'idle',
    last_error VARCHAR(512) NOT NULL DEFAULT '',
    updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id),
    UNIQUE KEY uq_sync_cursors_key (site_id, provider, cursor_key),
    CONSTRAINT fk_sync_cursors_site FOREIGN KEY (site_id) REFERENCES sites (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS api_quota_usage (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    provider VARCHAR(64) NOT NULL,
    site_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
    quota_date DATE NOT NULL,
    requests_count INT UNSIGNED NOT NULL DEFAULT 0,
    tokens_used INT UNSIGNED NOT NULL DEFAULT 0,
    last_rate_limit_at DATETIME(6) NULL,
    updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id),
    UNIQUE KEY uq_api_quota_day (provider, site_id, quota_date)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
