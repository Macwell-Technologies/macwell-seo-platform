# Autonomous SEO Agent Operations Guide

This guide covers environment configuration, scheduling (`Asia/Kolkata`), risk policies, optional LiteLLM setup, GitHub integration, and recovery/rollback workflows for Phase 5.

## 1. Environment Variables

All credentials are configured via runtime environment variables (or `.env`, never committed to Git).

| Variable | Default | Purpose |
|---|---|---|
| `AGENT_ENABLED` | `true` | Starts persistent background supervisor alongside backend server |
| `AGENT_TIMEZONE` | `Asia/Kolkata` | Calendar timezone used for daily, weekly, and monthly schedules |
| `AGENT_WORKER_CONCURRENCY` | `2` | Maximum concurrent queued tasks processed per site (`1..4`) |
| `AGENT_POLL_INTERVAL_SECONDS` | `15` | Heartbeat, schedule check, and queue polling interval |
| `AGENT_MEMORY_LIMIT_MB` | `750` | Soft memory ceiling (`SysMemMB`) triggering noncritical pressure pause |
| `AGENT_CPU_LOAD_LIMIT` | `3.2` | Linux 1m load average threshold pausing noncritical jobs cleanly |
| `AUTO_PUBLISH_ENABLED` | `false` | Global safety kill-switch; must be `true` for any low-risk auto-PR |
| `GITHUB_TOKEN` | *(empty)* | Least-privilege repo-scoped GitHub PAT for PR & CI status checks |
| `GITHUB_OWNER` | `Macwell-Technologies` | Authorized GitHub organization/owner |
| `GITHUB_REPO` | `macwell-seo-platform` | Authorized repository name |
| `GITHUB_BASE_BRANCH` | `main` | Base target branch for PRs |
| `GITHUB_PR_ONLY` | `true` | Enforces isolated branch + PR creation (never direct main force-push) |
| `LITELLM_BASE_URL` | *(empty)* | Optional OpenAI-compatible LiteLLM gateway URL |
| `LITELLM_API_KEY` | *(empty)* | Optional LiteLLM bearer key (redacted in logs & APIs) |
| `LITELLM_MODEL` | *(empty)* | Primary LiteLLM model alias |
| `LITELLM_FALLBACK_MODEL` | *(empty)* | Optional fallback model alias on 429/5xx |
| `LITELLM_DAILY_TOKEN_BUDGET` | `100000` | Daily token ceiling enforced in MySQL (`agent_llm_usage`) |
| `LITELLM_DAILY_COST_BUDGET_USD` | `5.0` | Daily estimated USD ceiling |

## 2. Default Schedule (`Asia/Kolkata`)

- `uptime_health_5m`: Every 5 minutes — live SSRF-safe HTTP availability check.
- `lightweight_technical_1h`: Hourly — `robots.txt` / homepage meta / pending deployment verification.
- `gsc_sync_daily`: `06:00 IST` — incremental Search Console sync (when connected).
- `technical_seo_audit_daily`: `06:15 IST` — deterministic technical SEO audit on latest crawl.
- `keyword_analysis_daily`: `06:30 IST` — GSC + crawl opportunity discovery.
- `pagespeed_monitor_daily`: `06:45 IST` — quota-guarded PSI v5 check (when key set).
- `opportunity_prioritization_daily`: `07:00 IST` — generates daily plan & deduplicated task queue.
- `safe_improvement_daily`: `07:30 IST` — evaluates queued/approved tasks within policy & cap.
- `full_crawl_weekly`: `Sun 02:00 IST` — bounded polite website crawl (`<=150` pages, delay `>=500ms`).
- `competitor_gap_weekly`: `Sun 03:30 IST` — updates change impact evaluations & competitor gaps.
- `content_strategy_weekly`: `Mon 08:00 IST` — weekly service-pillar & internal-link plan.
- `seo_report_monthly`: `Day 1 09:00 IST` — monthly before/after SEO trend review.

## 3. Permissions & Risk Policy

- **Low-risk (`meta_title`, `meta_description`, `internal_link`, `broken_internal_link`, `image_alt`, `json_ld_syntax`, `metadata_fix`, `heading_hierarchy`):** Auto-PR permitted only when `AUTO_PUBLISH_ENABLED=true`, site `auto_execute_low_risk=true`, category is in `allowed_auto_categories_json`, daily cap is unreached, and affected URL count `<= 5`.
- **Medium-risk (`canonical_change`, `redirect_change`, `service_page_rewrite`, etc.):** Requires explicit approval unless `allow_medium_risk_auto=true` AND exact category is allowlisted.
- **High-risk (`delete_page`, `db_migration`, `dns_change`, `nginx_change`, `firewall_change`, `auth_change`, unrecognized actions):** **Always** requires human approval via `/agent/approvals` with single-use replay-protected nonces.

## 4. One-Time Credentials Required for Full Autonomous Operation

1. **Google Search Console / GA4:** Configure `GOOGLE_OAUTH_CLIENT_ID`, `GOOGLE_OAUTH_CLIENT_SECRET`, `GOOGLE_OAUTH_REDIRECT_URL`, and connect inside `/integrations`.
2. **PageSpeed Insights v5:** Set `GOOGLE_PSI_API_KEY` for scheduled lab/CrUX checks.
3. **GitHub PR Automation:** Generate a fine-grained repository-scoped PAT (`Contents: Read/Write`, `Pull requests: Read/Write`, `Checks: Read`, `Deployments: Read`) restricted solely to `Macwell-Technologies/macwell-seo-platform`, set `GITHUB_TOKEN`, and verify `/integrations`.
4. **Optional LiteLLM:** Configure `LITELLM_BASE_URL`, `LITELLM_API_KEY`, and `LITELLM_MODEL`. Without LiteLLM, all monitoring, audits, planner prioritization, and policy execution continue working deterministically.

## 5. Recovery & Rollback Guide

- **Worker Crash / Restart Recovery:** On startup, `Supervisor` calls `RecoverExpiredAgentLocks` to release stale task leases (`running` past `locked_until`) and stale job locks so queued work resumes safely without duplicates.
- **Emergency Pause:** Set `AUTO_PUBLISH_ENABLED=false` (or toggle site `enabled` / `auto_execute_low_risk` via `PATCH /api/v1/agent/config`) to halt automated PR creation immediately while preserving monitoring.
- **Code Rollback:** Every GitHub change opens a dedicated branch (`seo-agent/task-<id>-...`) and PR referencing target URLs and pre-change snapshots; close/revert the specific PR commit via GitHub rather than touching unrelated commits.
