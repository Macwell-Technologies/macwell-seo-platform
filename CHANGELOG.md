# Changelog

All notable changes to **Macwell SEO Platform** are documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added — Full Autonomous Loop, Cross-Model Peer Review & Live Website Bridge
- Migration `000006_autonomous_peer_review_and_competitors`: Added `auto_merge_low_risk_pr`, `require_peer_review`, and `auto_discover_competitors` policy toggles on `agent_configs` plus `reviewer_model`, `reviewer_verdict`, `reviewer_notes`, and `merged_commit_sha` tracking on `agent_github_changes`.
- `backend/internal/config` & `backend/internal/agent/llm`: Added multi-provider OpenAI-compatible AI pool (`LITELLM_*` Author, `AI_REVIEWER_*` Independent Peer Reviewer, `AI_SECONDARY_1_*` / `AI_SECONDARY_2_*` failover pool) and `PeerReviewChange(...)` combining deterministic injection/length/claim validation with cross-model JSON review before PR creation or merge.
- `backend/internal/website`, `backend/internal/github`, & `deploy/website-bridge/`: Added live `src/data/seo-overrides.json` PR updater (`PrepareLiveSEOChanges`), CI-verified squash auto-merge (`MergePullRequest`), and Next.js metadata bridge documentation (`deploy/website-bridge/`).
- `backend/internal/intelligence`, `backend/internal/agent/planner`, & `POST /api/v1/competitors/discover`: Added SSRF-safe live competitor discovery & service-gap analysis (`competitor_content_gap`) generating real website optimization tasks automatically during `competitor_gap_weekly` or manual discovery runs.
- Frontend UI (`/agent`, `/agent/changes`, `/competitors`, `/integrations`): Exposed autonomy policy toggles (`require_peer_review`, `auto_merge_low_risk_pr`, `auto_discover_competitors`), peer-review verdicts/merged commit SHAs, multi-provider AI pool status, and one-click competitor discovery.

### Added — Phase 6 (Production Readiness, Website Repository Adapter & CD Pipeline)
- `backend/internal/website` & `backend/internal/github`: Separate authorized website repository adapter targeting Next.js TypeScript + pnpm repositories (`WEBSITE_REPO_OWNER`, `WEBSITE_REPO_NAME`, `WEBSITE_REPO_BRANCH`, `WEBSITE_REPO_TOKEN`, `WEBSITE_REPO_FRAMEWORK`, `WEBSITE_PR_ONLY=true`), isolated token scoping, `GetFileContent` SEO file inspection, and `GET /api/v1/agent/website-repo/status`.
- Frontend `/agent` & `/integrations`: Surfaced Separate Website Repository setup/connection status cleanly without exposing credentials.
- `.github/workflows/deploy.yml`, `deploy/scripts/setup-vps.sh`, `deploy/scripts/verify-deployment.sh`, and `docs/production-runbook.md`: Post-CI SSH deployment workflow (isolated `macwell-seo` Compose stack), preflight port/MySQL/UFW checks, Nginx + Certbot configuration updates, DB backup/migration ordering, and rollback procedures.
- Hardened `backend/Dockerfile` (`CMD ["/app/server"]` so `/app/migrate` and `--bootstrap-admin` run cleanly) and `deploy/docker-compose.yml` env precedence.

### Added — Phase 5 (Autonomous SEO Agent & Persistent Execution Engine)
- Migration `000005_autonomous_agent` adding `agent_configs`, `agent_scheduled_jobs`, `agent_job_executions`, `agent_plans`, `agent_tasks`, `agent_task_attempts`, `agent_approvals`, `agent_decisions`, `agent_github_changes`, `agent_llm_usage`, `agent_worker_heartbeats`, and `agent_change_impacts`.
- `internal/agent`: Persistent worker supervisor integrated into server startup/shutdown independently of HTTP traffic, recovering expired leases across restarts and monitoring Go memory + Linux load pressure.
- `internal/agent/scheduler`: Persistent `Asia/Kolkata` cron/interval scheduler seeding 12 configurable monitoring, sync, audit, planning, crawl, competitor, and reporting jobs with DB lease locking and manual run support.
- `internal/agent/planner` & `internal/agent/queue`: Deterministic evidence-backed task generation with cooldown deduplication, idempotency keys, bounded worker concurrency, and exponential backoff with jitter.
- `internal/agent/policy` & `internal/agent/executor`: Centralized risk gates enforcing `AUTO_PUBLISH_ENABLED`, allowlisted low/medium categories, unconditional human approval for high-risk actions, single-use replay-protected approval nonces, and prompt-injection filtering.
- `internal/github` & `internal/agent/llm`: Repository-scoped GitHub branch/commit/PR/CI/deployment verification adapter with diff/secret path guards, plus optional token/USD budget-capped LiteLLM client with fallback retry.
- `internal/agent/monitor`: SSRF-safe live availability probes, post-deploy verification, and before/after Search Console & health impact tracking.
- REST API endpoints and OpenAPI `0.5.0` paths under `/api/v1/agent/*` with RBAC enforcement.
- JavaScript Next.js dashboard views for `/agent`, `/agent/tasks`, `/agent/approvals`, `/agent/scheduler`, `/agent/changes`, `/agent/activity`, and GitHub/LiteLLM/PSI cards in `/integrations`.

### Added — Phase 4 (SEO Intelligence Engine)
- Migration `000004_seo_intelligence_engine` extending `crawl_runs`, `crawled_pages`, and `seo_issues` (deduplication and lifecycle tracking `new`/`recurring`/`resolved`/`regressed`) and adding `crawl_assets`, `crawl_url_queue`, `seo_audit_runs`, `seo_rule_results`, `keyword_opportunities`, `keyword_page_associations`, `pagespeed_audits`, `seo_opportunities`, and `competitor_snapshots`.
- `internal/crawler`: Polite SSRF-protected Go website crawler (`DefaultUserAgent`: `MacwellSEOBot/1.0`) enforcing scheme/port allowlists, private/link-local/metadata IP blocking, DNS rebinding protection, per-hop redirect validation, proxy disabling, bounded response/gzip decompression, `robots.txt` parsing, XML sitemap discovery, `golang.org/x/net/html` passive extraction, persistent frontier queue, cancellation, and memory backpressure.
- `internal/seo`: Deterministic technical SEO auditor evaluating indexing, canonicals, sitemaps, metadata, headings, image alt/dimensions, JSON-LD validation, TTFB, HTML size, compression, and mobile viewport with historical audit comparisons.
- `internal/keywords`: Search Console + crawl-backed keyword intelligence detecting all 10 opportunity classes (`low_ctr`, `striking_distance`, `growing_impressions`, `declining_clicks`, `unexpected_page_match`, `missing_dedicated_page`, `cannibalization`, `missing_internal_link`, `long_tail`, `service_content_gap`) mapped against Macwell Technologies' service pillars without fabricating volumes.
- `internal/pagespeed`: Official Google PageSpeed Insights v5 integration (`X-Goog-Api-Key` header isolation, 6h cache, bounded concurrency, 429/5xx exponential backoff) separating CrUX field metrics from Lighthouse lab diagnostics.
- `internal/intelligence`: Unified prioritization engine (`seo_opportunities`) combining crawler, GSC keyword, and PSI v5 signals deterministically without requiring AI availability, plus SSRF-safe public competitor topic inspection.
- REST API endpoints and OpenAPI `0.4.0` schemas for crawls, technical audits, findings, keyword intelligence, PageSpeed audits, unified opportunities, and competitors.
- Pure JavaScript Next.js dashboard pages and components for `/health`, `/technical-audit`, `/keywords`, `/performance`, `/opportunities`, and `/competitors`.

### Added — Phase 3 (Google Integrations)
- Migration `000003_google_sync_and_quotas` adding `oauth_states`, `sync_cursors`, and `api_quota_usage`.
- Go `internal/google` client supporting OAuth 2.0 + PKCE, AES-256-GCM encrypted token storage, automatic refresh, and revocation.
- Google Search Console property discovery, incremental Search Analytics sync, sitemap discovery/submission, and quota-enforced URL Inspection API.
- Optional GA4 organic landing page reporting (`v1beta`) and capability-gated Google Business Profile probing (`0 QPM` pending-approval handling).
- Next.js JavaScript dashboard pages for `/integrations`, `/search-console`, `/rankings`, and `/analytics` with honest setup and empty states.

### Added — Phase 2 (Foundation)
- Repository hygiene and security baseline (`.gitignore`, `.env.example`, `CONTRIBUTING.md`, `SECURITY.md`, `CODE_OF_CONDUCT.md`, `NOTICE`).
- Modular Go backend foundation with environment validation, `log/slog` JSON logging, graceful shutdown, health endpoints, `chi/v5` router, security headers, rate limiting, Argon2id session authentication, RBAC, AES-256-GCM encryption module, MySQL 8.0 connection pool, embedded `golang-migrate` runner, and OpenAPI 3.1 specification.
- MySQL 8.0.46 compatible initial migrations for `macwell_seo` covering auth, sites, OAuth vault, Google integrations, crawler, keywords, content strategy, revisions, internal links, backlinks, and scheduled jobs.
- Next.js (JavaScript) App Router dashboard foundation with Tailwind CSS, Framer Motion, responsive navigation shell, login flow, overview page with genuine empty states, and SSR/client session handling.
- Isolated Dockerfiles, `deploy/docker-compose.yml`, unenabled Nginx reverse proxy template, and MySQL backup/restore scripts.
- GitHub Actions CI workflows for Go tests/vet/vulnerability checks, frontend lint/tests/build, Docker validation, and secret scanning.

### Added — Phase 1 (Inspection & Architecture)
- Initial repository sync, baseline SEO audit of `https://macwelltechnologies.com`, tool evaluation, database schema plan, security model, and phased implementation roadmap.
