# Database Design & Operations (`macwell_seo`)

## Design Principles

- **Engine Compatibility:** Written strictly for MySQL 8.0.46 (`InnoDB`, `utf8mb4`, `utf8mb4_unicode_ci`).
- **Index Safety:** Long URLs and query strings use deterministic `CHAR(64)` SHA-256 hash columns for unique constraints so composite indexes stay well below InnoDB's 3,072-byte limit.
- **Data Isolation:** Uses a dedicated database (`macwell_seo`) and a dedicated least-privilege application account (`macwell_seo_app`). Never touches co-hosted databases or reuses credentials.

## Migration Summary

- `000001_init_auth_and_core`:
  - `users`, `user_sessions`, `app_settings`, `activity_logs`, `sites`
  - Seeds default `app_settings` (`auto_publish_enabled = false`) and target site entry placeholder.
- `000002_init_seo_platform_tables`:
  - Integrations: `oauth_connections`, `gsc_daily_metrics`, `gsc_sitemaps`, `gsc_url_inspections`, `ga4_daily_metrics`, `gbp_locations`
  - Crawler & Audits: `crawl_runs`, `crawled_pages`, `crawl_links`, `seo_issues`, `structured_data_items`, `page_performance_metrics`
  - Keywords & Content: `keyword_clusters`, `keywords`, `keyword_snapshots`, `service_pillars`, `content_briefs`, `content_calendar_items`, `optimization_proposals`, `content_revisions`
  - Internal Links, Backlinks & Jobs: `internal_link_suggestions`, `backlink_opportunities`, `outreach_activities`, `backlink_records`, `job_schedules`, `job_runs`, `seo_reports`
  - Seeds Macwell Technologies' real service categories (`service_pillars`).
- `000003_google_sync_and_quotas`:
  - `oauth_states`: Single-use PKCE/CSRF OAuth state tokens.
  - `sync_cursors`: Incremental synchronization cursor per site/provider.
  - `api_quota_usage`: Daily request and token consumption tracking for quota compliance.
- `000004_seo_intelligence_engine`:
  - Extends `crawl_runs` (bounds, discovery/failure counters, `cancel_requested`), `crawled_pages` (requested URL, depth, H2 extraction, image counts, `is_indexable`, `content_hash`, compact diagnostic `headers_meta_json`), and `seo_issues` (deduplication hash `finding_key`, `affected_url`, `explanation`, `confidence`, `measurement_kind`, `lifecycle_state`, `first_detected_at`, `last_detected_at`, `occurrence_count`).
  - Adds `crawl_assets`, `crawl_url_queue` (persistent recoverable crawl frontier), `seo_audit_runs`, `seo_rule_results`, `keyword_opportunities`, `keyword_page_associations`, `pagespeed_audits`, `seo_opportunities`, and `competitor_snapshots`.
  - Avoids raw HTML body persistence; stores normalized metadata, hashes, and compact diagnostic snippets only.
- `000005_autonomous_agent`:
  - `agent_configs`: Per-site autonomous execution toggles, authorized org repo (`Macwell-Technologies/macwell-seo-platform`), concurrency, daily GitHub change cap, and memory/CPU thresholds.
  - `agent_scheduled_jobs` & `agent_job_executions`: Persistent `Asia/Kolkata` jobs, DB lease locks (`lock_owner`, `locked_until`), execution status (`succeeded`, `noop`, `failed`, `skipped_pressure`), and durations.
  - `agent_plans`, `agent_tasks` (idempotent per `(site_id, idempotency_key)`), & `agent_task_attempts`: Persistent task frontier, retry/backoff state, and separated facts vs heuristic vs AI payloads.
  - `agent_approvals` & `agent_decisions`: Single-use replay-protected approval nonces (`status='consumed'` atomically) and immutable decision audit history.
  - `agent_github_changes` & `agent_change_impacts`: Isolated PR metadata, CI check state, deployment verification status, rollback commit refs, and before/after continuous learning snapshots.
  - `agent_llm_usage` & `agent_worker_heartbeats`: Daily token/cost budget tracking and background worker liveness/memory/CPU telemetry.

## Running Migrations

```bash
cd backend
go run ./cmd/migrate up
go run ./cmd/migrate version
```

To roll back one migration in development:
```bash
cd backend
go run ./cmd/migrate down 1
```

## Backup & Restoration

Scripts live under `deploy/scripts/`:
- `backup-db.sh`: Creates timestamped `.sql.gz` + `.sha256` backups using `mysqldump --single-transaction --routines --triggers`.
- `restore-db.sh`: Verifies checksum and restores into target database after explicit confirmation.
