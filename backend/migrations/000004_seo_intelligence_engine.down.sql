-- Rollback Phase 4 tables and column extensions in reverse dependency order

DROP TABLE IF EXISTS competitor_snapshots;
DROP TABLE IF EXISTS seo_opportunities;
DROP TABLE IF EXISTS pagespeed_audits;
DROP TABLE IF EXISTS keyword_page_associations;
DROP TABLE IF EXISTS keyword_opportunities;
DROP TABLE IF EXISTS seo_rule_results;

ALTER TABLE seo_issues
    DROP INDEX idx_seo_issues_category,
    DROP INDEX uq_seo_issues_site_finding,
    DROP COLUMN occurrence_count,
    DROP COLUMN last_detected_at,
    DROP COLUMN first_detected_at,
    DROP COLUMN lifecycle_state,
    DROP COLUMN measurement_kind,
    DROP COLUMN confidence,
    DROP COLUMN explanation,
    DROP COLUMN affected_url,
    DROP COLUMN finding_key;

DROP TABLE IF EXISTS seo_audit_runs;
DROP TABLE IF EXISTS crawl_url_queue;
DROP TABLE IF EXISTS crawl_assets;

ALTER TABLE crawled_pages
    DROP INDEX idx_crawled_content_hash,
    DROP COLUMN headers_meta_json,
    DROP COLUMN content_hash,
    DROP COLUMN is_indexable,
    DROP COLUMN images_total,
    DROP COLUMN outbound_external_links,
    DROP COLUMN h2_texts_json,
    DROP COLUMN h2_count,
    DROP COLUMN depth,
    DROP COLUMN requested_url;

ALTER TABLE crawl_runs
    DROP COLUMN cancel_requested,
    DROP COLUMN config_json,
    DROP COLUMN pages_failed,
    DROP COLUMN urls_discovered,
    DROP COLUMN concurrency,
    DROP COLUMN delay_ms,
    DROP COLUMN max_depth,
    DROP COLUMN max_pages;
