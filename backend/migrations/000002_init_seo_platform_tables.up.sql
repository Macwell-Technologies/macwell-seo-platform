-- Phase 2: Full SEO Platform relational foundation (Google integrations, crawler, keywords, content, links, backlinks, jobs)
-- Compatible with MySQL 8.0.46 (InnoDB, utf8mb4_unicode_ci)

CREATE TABLE IF NOT EXISTS oauth_connections (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    site_id BIGINT UNSIGNED NOT NULL,
    provider ENUM('google_search_console', 'google_analytics_4', 'google_business_profile', 'google_ads', 'github') NOT NULL,
    account_email VARCHAR(255) NOT NULL DEFAULT '',
    property_uri VARCHAR(512) NOT NULL DEFAULT '',
    scopes_text TEXT NOT NULL,
    access_token_enc TEXT NOT NULL,
    refresh_token_enc TEXT NOT NULL,
    key_version INT UNSIGNED NOT NULL DEFAULT 1,
    token_expires_at DATETIME(6) NULL,
    status ENUM('connected', 'expired', 'revoked', 'pending_approval', 'error') NOT NULL DEFAULT 'connected',
    last_error VARCHAR(512) NOT NULL DEFAULT '',
    created_by BIGINT UNSIGNED NULL,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id),
    UNIQUE KEY uq_oauth_site_provider (site_id, provider),
    CONSTRAINT fk_oauth_site FOREIGN KEY (site_id) REFERENCES sites (id) ON DELETE CASCADE,
    CONSTRAINT fk_oauth_user FOREIGN KEY (created_by) REFERENCES users (id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS gsc_daily_metrics (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    site_id BIGINT UNSIGNED NOT NULL,
    metric_date DATE NOT NULL,
    query_text VARCHAR(512) NOT NULL DEFAULT '',
    query_hash CHAR(64) NOT NULL,
    page_url VARCHAR(2048) NOT NULL DEFAULT '',
    page_url_hash CHAR(64) NOT NULL,
    country CHAR(8) NOT NULL DEFAULT '',
    device VARCHAR(32) NOT NULL DEFAULT '',
    clicks INT UNSIGNED NOT NULL DEFAULT 0,
    impressions INT UNSIGNED NOT NULL DEFAULT 0,
    ctr DOUBLE NOT NULL DEFAULT 0,
    position DOUBLE NOT NULL DEFAULT 0,
    synced_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id),
    UNIQUE KEY uq_gsc_metric_dim (site_id, metric_date, query_hash, page_url_hash, country, device),
    KEY idx_gsc_site_date (site_id, metric_date),
    KEY idx_gsc_page_hash (site_id, page_url_hash),
    CONSTRAINT fk_gsc_metrics_site FOREIGN KEY (site_id) REFERENCES sites (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS gsc_sitemaps (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    site_id BIGINT UNSIGNED NOT NULL,
    feed_path VARCHAR(1024) NOT NULL,
    feed_hash CHAR(64) NOT NULL,
    is_pending TINYINT(1) NOT NULL DEFAULT 0,
    is_sitemap_index TINYINT(1) NOT NULL DEFAULT 0,
    warnings_count INT UNSIGNED NOT NULL DEFAULT 0,
    errors_count INT UNSIGNED NOT NULL DEFAULT 0,
    last_submitted_at DATETIME(6) NULL,
    last_downloaded_at DATETIME(6) NULL,
    synced_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id),
    UNIQUE KEY uq_gsc_sitemaps_feed (site_id, feed_hash),
    CONSTRAINT fk_gsc_sitemaps_site FOREIGN KEY (site_id) REFERENCES sites (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS gsc_url_inspections (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    site_id BIGINT UNSIGNED NOT NULL,
    inspected_url VARCHAR(2048) NOT NULL,
    url_hash CHAR(64) NOT NULL,
    verdict VARCHAR(64) NOT NULL DEFAULT '',
    coverage_state VARCHAR(255) NOT NULL DEFAULT '',
    indexing_state VARCHAR(64) NOT NULL DEFAULT '',
    robots_txt_state VARCHAR(64) NOT NULL DEFAULT '',
    page_fetch_state VARCHAR(64) NOT NULL DEFAULT '',
    google_canonical VARCHAR(2048) NOT NULL DEFAULT '',
    user_canonical VARCHAR(2048) NOT NULL DEFAULT '',
    last_crawl_time DATETIME(6) NULL,
    raw_json JSON NULL,
    inspected_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id),
    UNIQUE KEY uq_gsc_inspect_url (site_id, url_hash),
    CONSTRAINT fk_gsc_inspect_site FOREIGN KEY (site_id) REFERENCES sites (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS ga4_daily_metrics (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    site_id BIGINT UNSIGNED NOT NULL,
    metric_date DATE NOT NULL,
    landing_page VARCHAR(1024) NOT NULL,
    landing_page_hash CHAR(64) NOT NULL,
    channel_group VARCHAR(128) NOT NULL DEFAULT 'Organic Search',
    sessions INT UNSIGNED NOT NULL DEFAULT 0,
    engaged_sessions INT UNSIGNED NOT NULL DEFAULT 0,
    engagement_rate DOUBLE NOT NULL DEFAULT 0,
    conversions INT UNSIGNED NOT NULL DEFAULT 0,
    synced_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id),
    UNIQUE KEY uq_ga4_daily_dim (site_id, metric_date, landing_page_hash, channel_group),
    CONSTRAINT fk_ga4_metrics_site FOREIGN KEY (site_id) REFERENCES sites (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS gbp_locations (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    site_id BIGINT UNSIGNED NOT NULL,
    location_name VARCHAR(255) NOT NULL,
    location_resource_id VARCHAR(255) NOT NULL DEFAULT '',
    verification_status VARCHAR(64) NOT NULL DEFAULT 'unverified',
    api_access_status ENUM('unconfigured', 'pending_approval', 'approved', 'error') NOT NULL DEFAULT 'unconfigured',
    metadata_json JSON NULL,
    last_synced_at DATETIME(6) NULL,
    PRIMARY KEY (id),
    KEY idx_gbp_site (site_id),
    CONSTRAINT fk_gbp_site FOREIGN KEY (site_id) REFERENCES sites (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS crawl_runs (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    site_id BIGINT UNSIGNED NOT NULL,
    trigger_type ENUM('manual', 'scheduled') NOT NULL DEFAULT 'manual',
    status ENUM('queued', 'running', 'completed', 'failed', 'cancelled') NOT NULL DEFAULT 'queued',
    pages_crawled INT UNSIGNED NOT NULL DEFAULT 0,
    issues_found INT UNSIGNED NOT NULL DEFAULT 0,
    robots_checked TINYINT(1) NOT NULL DEFAULT 1,
    sitemap_urls_found INT UNSIGNED NOT NULL DEFAULT 0,
    error_message VARCHAR(1024) NOT NULL DEFAULT '',
    started_at DATETIME(6) NULL,
    finished_at DATETIME(6) NULL,
    created_by BIGINT UNSIGNED NULL,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id),
    KEY idx_crawl_runs_site_status (site_id, status),
    CONSTRAINT fk_crawl_runs_site FOREIGN KEY (site_id) REFERENCES sites (id) ON DELETE CASCADE,
    CONSTRAINT fk_crawl_runs_user FOREIGN KEY (created_by) REFERENCES users (id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS crawled_pages (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    crawl_run_id BIGINT UNSIGNED NOT NULL,
    site_id BIGINT UNSIGNED NOT NULL,
    url VARCHAR(2048) NOT NULL,
    url_hash CHAR(64) NOT NULL,
    final_url VARCHAR(2048) NOT NULL DEFAULT '',
    status_code SMALLINT UNSIGNED NOT NULL DEFAULT 0,
    redirect_hops TINYINT UNSIGNED NOT NULL DEFAULT 0,
    redirect_chain_json JSON NULL,
    content_type VARCHAR(128) NOT NULL DEFAULT '',
    title VARCHAR(512) NOT NULL DEFAULT '',
    title_hash CHAR(64) NOT NULL DEFAULT '',
    meta_description VARCHAR(1024) NOT NULL DEFAULT '',
    description_hash CHAR(64) NOT NULL DEFAULT '',
    canonical_url VARCHAR(2048) NOT NULL DEFAULT '',
    meta_robots VARCHAR(128) NOT NULL DEFAULT '',
    h1_text VARCHAR(512) NOT NULL DEFAULT '',
    h1_count SMALLINT UNSIGNED NOT NULL DEFAULT 0,
    word_count INT UNSIGNED NOT NULL DEFAULT 0,
    response_bytes INT UNSIGNED NOT NULL DEFAULT 0,
    ttfb_ms INT UNSIGNED NOT NULL DEFAULT 0,
    in_sitemap TINYINT(1) NOT NULL DEFAULT 0,
    inbound_internal_links INT UNSIGNED NOT NULL DEFAULT 0,
    outbound_internal_links INT UNSIGNED NOT NULL DEFAULT 0,
    images_missing_alt INT UNSIGNED NOT NULL DEFAULT 0,
    images_missing_dimensions INT UNSIGNED NOT NULL DEFAULT 0,
    has_viewport TINYINT(1) NOT NULL DEFAULT 0,
    crawled_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id),
    UNIQUE KEY uq_crawled_run_url (crawl_run_id, url_hash),
    KEY idx_crawled_site_status (site_id, status_code),
    KEY idx_crawled_title_hash (crawl_run_id, title_hash),
    KEY idx_crawled_desc_hash (crawl_run_id, description_hash),
    CONSTRAINT fk_crawled_pages_run FOREIGN KEY (crawl_run_id) REFERENCES crawl_runs (id) ON DELETE CASCADE,
    CONSTRAINT fk_crawled_pages_site FOREIGN KEY (site_id) REFERENCES sites (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS crawl_links (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    crawl_run_id BIGINT UNSIGNED NOT NULL,
    source_page_id BIGINT UNSIGNED NOT NULL,
    target_url VARCHAR(2048) NOT NULL,
    target_hash CHAR(64) NOT NULL,
    anchor_text VARCHAR(512) NOT NULL DEFAULT '',
    rel_attr VARCHAR(128) NOT NULL DEFAULT '',
    is_internal TINYINT(1) NOT NULL DEFAULT 1,
    target_status_code SMALLINT UNSIGNED NULL,
    PRIMARY KEY (id),
    KEY idx_crawl_links_run_source (crawl_run_id, source_page_id),
    KEY idx_crawl_links_target_hash (crawl_run_id, target_hash),
    CONSTRAINT fk_crawl_links_run FOREIGN KEY (crawl_run_id) REFERENCES crawl_runs (id) ON DELETE CASCADE,
    CONSTRAINT fk_crawl_links_source FOREIGN KEY (source_page_id) REFERENCES crawled_pages (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS seo_issues (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    crawl_run_id BIGINT UNSIGNED NOT NULL,
    site_id BIGINT UNSIGNED NOT NULL,
    crawled_page_id BIGINT UNSIGNED NULL,
    rule_code VARCHAR(64) NOT NULL,
    severity ENUM('critical', 'high', 'medium', 'low', 'info') NOT NULL DEFAULT 'medium',
    category VARCHAR(64) NOT NULL,
    title VARCHAR(255) NOT NULL,
    evidence TEXT NOT NULL,
    recommendation TEXT NOT NULL,
    status ENUM('open', 'resolved', 'ignored') NOT NULL DEFAULT 'open',
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id),
    KEY idx_seo_issues_site_status (site_id, status, severity),
    KEY idx_seo_issues_run (crawl_run_id),
    CONSTRAINT fk_seo_issues_run FOREIGN KEY (crawl_run_id) REFERENCES crawl_runs (id) ON DELETE CASCADE,
    CONSTRAINT fk_seo_issues_site FOREIGN KEY (site_id) REFERENCES sites (id) ON DELETE CASCADE,
    CONSTRAINT fk_seo_issues_page FOREIGN KEY (crawled_page_id) REFERENCES crawled_pages (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS structured_data_items (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    crawled_page_id BIGINT UNSIGNED NOT NULL,
    schema_type VARCHAR(128) NOT NULL,
    is_valid_json TINYINT(1) NOT NULL DEFAULT 1,
    validation_errors_json JSON NULL,
    payload_json JSON NULL,
    PRIMARY KEY (id),
    KEY idx_structured_data_page (crawled_page_id),
    CONSTRAINT fk_structured_data_page FOREIGN KEY (crawled_page_id) REFERENCES crawled_pages (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS page_performance_metrics (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    site_id BIGINT UNSIGNED NOT NULL,
    page_url VARCHAR(2048) NOT NULL,
    url_hash CHAR(64) NOT NULL,
    source ENUM('psi_api', 'unlighthouse') NOT NULL DEFAULT 'psi_api',
    strategy ENUM('mobile', 'desktop') NOT NULL DEFAULT 'mobile',
    performance_score SMALLINT UNSIGNED NULL,
    accessibility_score SMALLINT UNSIGNED NULL,
    best_practices_score SMALLINT UNSIGNED NULL,
    seo_score SMALLINT UNSIGNED NULL,
    lcp_ms INT UNSIGNED NULL,
    cls_score DOUBLE NULL,
    tbt_ms INT UNSIGNED NULL,
    inp_ms INT UNSIGNED NULL,
    ttfb_ms INT UNSIGNED NULL,
    measured_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id),
    KEY idx_perf_site_url_date (site_id, url_hash, measured_at),
    CONSTRAINT fk_perf_site FOREIGN KEY (site_id) REFERENCES sites (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS service_pillars (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    slug VARCHAR(128) NOT NULL,
    name VARCHAR(255) NOT NULL,
    target_path VARCHAR(255) NOT NULL DEFAULT '',
    is_core TINYINT(1) NOT NULL DEFAULT 1,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id),
    UNIQUE KEY uq_service_pillars_slug (slug)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS keyword_clusters (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    site_id BIGINT UNSIGNED NOT NULL,
    service_pillar_id BIGINT UNSIGNED NULL,
    name VARCHAR(255) NOT NULL,
    search_intent ENUM('informational', 'commercial', 'transactional', 'navigational', 'local') NOT NULL DEFAULT 'commercial',
    priority TINYINT UNSIGNED NOT NULL DEFAULT 3,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id),
    KEY idx_kw_clusters_site (site_id),
    CONSTRAINT fk_kw_clusters_site FOREIGN KEY (site_id) REFERENCES sites (id) ON DELETE CASCADE,
    CONSTRAINT fk_kw_clusters_pillar FOREIGN KEY (service_pillar_id) REFERENCES service_pillars (id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS keywords (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    site_id BIGINT UNSIGNED NOT NULL,
    cluster_id BIGINT UNSIGNED NULL,
    service_pillar_id BIGINT UNSIGNED NULL,
    keyword_text VARCHAR(255) NOT NULL,
    keyword_hash CHAR(64) NOT NULL,
    search_intent ENUM('informational', 'commercial', 'transactional', 'navigational', 'local') NOT NULL DEFAULT 'commercial',
    geo_relevance VARCHAR(128) NOT NULL DEFAULT '',
    source ENUM('gsc', 'on_page', 'google_ads', 'suggestions', 'manual') NOT NULL DEFAULT 'manual',
    is_estimated TINYINT(1) NOT NULL DEFAULT 0,
    estimated_volume INT UNSIGNED NULL,
    competition_label VARCHAR(64) NOT NULL DEFAULT '',
    current_position DOUBLE NULL,
    impressions_30d INT UNSIGNED NOT NULL DEFAULT 0,
    clicks_30d INT UNSIGNED NOT NULL DEFAULT 0,
    target_url VARCHAR(2048) NOT NULL DEFAULT '',
    priority_score SMALLINT UNSIGNED NOT NULL DEFAULT 50,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id),
    UNIQUE KEY uq_keywords_site_hash (site_id, keyword_hash),
    KEY idx_keywords_pillar (service_pillar_id),
    CONSTRAINT fk_keywords_site FOREIGN KEY (site_id) REFERENCES sites (id) ON DELETE CASCADE,
    CONSTRAINT fk_keywords_cluster FOREIGN KEY (cluster_id) REFERENCES keyword_clusters (id) ON DELETE SET NULL,
    CONSTRAINT fk_keywords_pillar FOREIGN KEY (service_pillar_id) REFERENCES service_pillars (id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS keyword_snapshots (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    keyword_id BIGINT UNSIGNED NOT NULL,
    snapshot_date DATE NOT NULL,
    avg_position DOUBLE NULL,
    impressions INT UNSIGNED NOT NULL DEFAULT 0,
    clicks INT UNSIGNED NOT NULL DEFAULT 0,
    ctr DOUBLE NOT NULL DEFAULT 0,
    PRIMARY KEY (id),
    UNIQUE KEY uq_keyword_snapshot_date (keyword_id, snapshot_date),
    CONSTRAINT fk_keyword_snapshots_kw FOREIGN KEY (keyword_id) REFERENCES keywords (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS content_briefs (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    site_id BIGINT UNSIGNED NOT NULL,
    service_pillar_id BIGINT UNSIGNED NULL,
    title VARCHAR(255) NOT NULL,
    target_slug VARCHAR(255) NOT NULL DEFAULT '',
    search_intent ENUM('informational', 'commercial', 'transactional', 'local') NOT NULL DEFAULT 'informational',
    primary_keyword VARCHAR(255) NOT NULL DEFAULT '',
    outline_json JSON NULL,
    faq_suggestions_json JSON NULL,
    generated_by ENUM('rules', 'litellm', 'manual') NOT NULL DEFAULT 'rules',
    status ENUM('draft', 'approved', 'scheduled', 'published', 'archived') NOT NULL DEFAULT 'draft',
    created_by BIGINT UNSIGNED NULL,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id),
    KEY idx_content_briefs_site_status (site_id, status),
    CONSTRAINT fk_content_briefs_site FOREIGN KEY (site_id) REFERENCES sites (id) ON DELETE CASCADE,
    CONSTRAINT fk_content_briefs_pillar FOREIGN KEY (service_pillar_id) REFERENCES service_pillars (id) ON DELETE SET NULL,
    CONSTRAINT fk_content_briefs_user FOREIGN KEY (created_by) REFERENCES users (id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS content_calendar_items (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    site_id BIGINT UNSIGNED NOT NULL,
    brief_id BIGINT UNSIGNED NULL,
    title VARCHAR(255) NOT NULL,
    target_url VARCHAR(512) NOT NULL DEFAULT '',
    scheduled_date DATE NULL,
    status ENUM('planned', 'in_progress', 'review', 'published', 'paused') NOT NULL DEFAULT 'planned',
    assigned_user_id BIGINT UNSIGNED NULL,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id),
    KEY idx_calendar_site_date (site_id, scheduled_date),
    CONSTRAINT fk_calendar_site FOREIGN KEY (site_id) REFERENCES sites (id) ON DELETE CASCADE,
    CONSTRAINT fk_calendar_brief FOREIGN KEY (brief_id) REFERENCES content_briefs (id) ON DELETE SET NULL,
    CONSTRAINT fk_calendar_user FOREIGN KEY (assigned_user_id) REFERENCES users (id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS optimization_proposals (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    site_id BIGINT UNSIGNED NOT NULL,
    target_url VARCHAR(2048) NOT NULL,
    proposal_type ENUM('meta_title', 'meta_description', 'json_ld', 'internal_link', 'faq', 'content_update') NOT NULL,
    risk_level ENUM('low', 'medium', 'high') NOT NULL DEFAULT 'medium',
    publish_mode ENUM('manual', 'auto_eligible') NOT NULL DEFAULT 'manual',
    before_payload JSON NOT NULL,
    proposed_payload JSON NOT NULL,
    edited_payload JSON NULL,
    rationale TEXT NOT NULL,
    source ENUM('rules', 'litellm', 'manual') NOT NULL DEFAULT 'rules',
    status ENUM('draft', 'pending_approval', 'approved', 'published', 'rejected', 'rolled_back') NOT NULL DEFAULT 'pending_approval',
    approved_by BIGINT UNSIGNED NULL,
    approved_at DATETIME(6) NULL,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id),
    KEY idx_proposals_site_status (site_id, status),
    CONSTRAINT fk_proposals_site FOREIGN KEY (site_id) REFERENCES sites (id) ON DELETE CASCADE,
    CONSTRAINT fk_proposals_approver FOREIGN KEY (approved_by) REFERENCES users (id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS content_revisions (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    site_id BIGINT UNSIGNED NOT NULL,
    proposal_id BIGINT UNSIGNED NULL,
    target_url VARCHAR(2048) NOT NULL,
    revision_number INT UNSIGNED NOT NULL,
    snapshot_json JSON NOT NULL,
    published_via ENUM('git_pr', 'signed_override', 'manual_export') NOT NULL DEFAULT 'git_pr',
    external_ref VARCHAR(255) NOT NULL DEFAULT '',
    rolled_back_from_id BIGINT UNSIGNED NULL,
    created_by BIGINT UNSIGNED NULL,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id),
    KEY idx_revisions_site_created (site_id, created_at),
    CONSTRAINT fk_revisions_site FOREIGN KEY (site_id) REFERENCES sites (id) ON DELETE CASCADE,
    CONSTRAINT fk_revisions_proposal FOREIGN KEY (proposal_id) REFERENCES optimization_proposals (id) ON DELETE SET NULL,
    CONSTRAINT fk_revisions_user FOREIGN KEY (created_by) REFERENCES users (id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS internal_link_suggestions (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    site_id BIGINT UNSIGNED NOT NULL,
    source_url VARCHAR(2048) NOT NULL,
    target_url VARCHAR(2048) NOT NULL,
    suggested_anchor VARCHAR(255) NOT NULL,
    relevance_score DOUBLE NOT NULL DEFAULT 0,
    rationale VARCHAR(512) NOT NULL DEFAULT '',
    status ENUM('suggested', 'accepted', 'applied', 'dismissed') NOT NULL DEFAULT 'suggested',
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id),
    KEY idx_internal_links_site_status (site_id, status),
    CONSTRAINT fk_internal_links_site FOREIGN KEY (site_id) REFERENCES sites (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS backlink_opportunities (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    site_id BIGINT UNSIGNED NOT NULL,
    domain VARCHAR(255) NOT NULL,
    opportunity_url VARCHAR(2048) NOT NULL DEFAULT '',
    category ENUM('directory', 'publication', 'partnership', 'client_attribution', 'community') NOT NULL,
    contact_email VARCHAR(255) NOT NULL DEFAULT '',
    outreach_status ENUM('identified', 'drafted', 'contacted', 'approved', 'live', 'declined') NOT NULL DEFAULT 'identified',
    draft_subject VARCHAR(255) NOT NULL DEFAULT '',
    draft_body TEXT NULL,
    notes TEXT NULL,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id),
    KEY idx_backlink_opp_site_status (site_id, outreach_status),
    CONSTRAINT fk_backlink_opp_site FOREIGN KEY (site_id) REFERENCES sites (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS backlink_records (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    site_id BIGINT UNSIGNED NOT NULL,
    source_url VARCHAR(2048) NOT NULL,
    source_hash CHAR(64) NOT NULL,
    target_url VARCHAR(2048) NOT NULL,
    anchor_text VARCHAR(255) NOT NULL DEFAULT '',
    data_source ENUM('gsc_links', 'manual_verified', 'external_import') NOT NULL DEFAULT 'manual_verified',
    is_active TINYINT(1) NOT NULL DEFAULT 1,
    last_verified_at DATETIME(6) NULL,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id),
    UNIQUE KEY uq_backlink_site_hash (site_id, source_hash),
    CONSTRAINT fk_backlink_records_site FOREIGN KEY (site_id) REFERENCES sites (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS job_schedules (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    site_id BIGINT UNSIGNED NOT NULL,
    job_type VARCHAR(64) NOT NULL,
    cadence ENUM('daily', 'weekly', 'monthly') NOT NULL,
    cron_expr VARCHAR(64) NOT NULL,
    is_enabled TINYINT(1) NOT NULL DEFAULT 1,
    requires_exclusive_browser TINYINT(1) NOT NULL DEFAULT 0,
    last_run_at DATETIME(6) NULL,
    next_run_at DATETIME(6) NULL,
    PRIMARY KEY (id),
    UNIQUE KEY uq_job_schedule_type (site_id, job_type),
    CONSTRAINT fk_job_schedules_site FOREIGN KEY (site_id) REFERENCES sites (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS job_runs (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    schedule_id BIGINT UNSIGNED NULL,
    site_id BIGINT UNSIGNED NOT NULL,
    job_type VARCHAR(64) NOT NULL,
    status ENUM('queued', 'running', 'succeeded', 'failed', 'skipped') NOT NULL DEFAULT 'queued',
    locked_by VARCHAR(128) NOT NULL DEFAULT '',
    started_at DATETIME(6) NULL,
    finished_at DATETIME(6) NULL,
    summary_json JSON NULL,
    error_message VARCHAR(1024) NOT NULL DEFAULT '',
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id),
    KEY idx_job_runs_site_status (site_id, status, created_at),
    CONSTRAINT fk_job_runs_schedule FOREIGN KEY (schedule_id) REFERENCES job_schedules (id) ON DELETE SET NULL,
    CONSTRAINT fk_job_runs_site FOREIGN KEY (site_id) REFERENCES sites (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS seo_reports (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    site_id BIGINT UNSIGNED NOT NULL,
    period_type ENUM('weekly', 'monthly', 'custom') NOT NULL DEFAULT 'monthly',
    period_start DATE NOT NULL,
    period_end DATE NOT NULL,
    report_json JSON NOT NULL,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id),
    KEY idx_seo_reports_site_period (site_id, period_start, period_end),
    CONSTRAINT fk_seo_reports_site FOREIGN KEY (site_id) REFERENCES sites (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT IGNORE INTO service_pillars (slug, name, target_path, is_core)
VALUES
    ('custom-software-development', 'Custom Software Development', '/services/custom-software-development', 1),
    ('web-application-development', 'Web Application Development', '/services/web-application-development', 1),
    ('mobile-app-development', 'Mobile Application Development', '/services/mobile-app-development', 1),
    ('crm-development', 'CRM Development', '/services/crm-development', 1),
    ('saas-development', 'SaaS Product Development', '/services/saas-development', 1),
    ('ai-integration-automation', 'AI Integration and Automation', '/services/ai-integration-automation', 1),
    ('api-backend-development', 'API and Backend Development', '/services/api-backend-development', 1),
    ('ui-ux-design', 'UI/UX Design', '/services/ui-ux-design', 1),
    ('it-consulting', 'IT Consulting', '/services/it-consulting', 1),
    ('website-development', 'Website Development', '/services/website-development', 0),
    ('technical-seo', 'Technical SEO', '/services/technical-seo', 0);
