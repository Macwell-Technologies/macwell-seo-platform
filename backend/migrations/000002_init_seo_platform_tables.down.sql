-- Rollback Phase 2 SEO platform tables in reverse dependency order

DROP TABLE IF EXISTS seo_reports;
DROP TABLE IF EXISTS job_runs;
DROP TABLE IF EXISTS job_schedules;
DROP TABLE IF EXISTS backlink_records;
DROP TABLE IF EXISTS backlink_opportunities;
DROP TABLE IF EXISTS internal_link_suggestions;
DROP TABLE IF EXISTS content_revisions;
DROP TABLE IF EXISTS optimization_proposals;
DROP TABLE IF EXISTS content_calendar_items;
DROP TABLE IF EXISTS content_briefs;
DROP TABLE IF EXISTS keyword_snapshots;
DROP TABLE IF EXISTS keywords;
DROP TABLE IF EXISTS keyword_clusters;
DROP TABLE IF EXISTS service_pillars;
DROP TABLE IF EXISTS page_performance_metrics;
DROP TABLE IF EXISTS structured_data_items;
DROP TABLE IF EXISTS seo_issues;
DROP TABLE IF EXISTS crawl_links;
DROP TABLE IF EXISTS crawled_pages;
DROP TABLE IF EXISTS crawl_runs;
DROP TABLE IF EXISTS gbp_locations;
DROP TABLE IF EXISTS ga4_daily_metrics;
DROP TABLE IF EXISTS gsc_url_inspections;
DROP TABLE IF EXISTS gsc_sitemaps;
DROP TABLE IF EXISTS gsc_daily_metrics;
DROP TABLE IF EXISTS oauth_connections;
