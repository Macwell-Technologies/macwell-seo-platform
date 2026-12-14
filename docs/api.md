# API Documentation

Macwell SEO Platform exposes a versioned JSON REST API under `/api/v1` documented via OpenAPI 3.1 (`backend/openapi/openapi.yaml`).

## Specification Endpoints

- `GET /api/v1/openapi.yaml` — Raw OpenAPI 3.1 YAML specification.
- `GET /api/v1/openapi.json` — OpenAPI 3.1 specification converted to JSON.
- `GET /healthz` — Liveness probe (`200 OK`).
- `GET /readyz` — Readiness probe verifying MySQL connectivity (`200 OK` or `503 Service Unavailable`).
- `GET /api/v1/health` — Authenticated-safe status summary (`status`, `version`, `db_status`, `timestamp`).

## Authentication Flow

- `POST /api/v1/auth/login` — Validates email & password against Argon2id hash, creates a DB-backed session (`user_sessions`), and sets an `HttpOnly`, `SameSite=Lax` session cookie (`macwell_seo_session`).
- `POST /api/v1/auth/logout` — Revokes the current session in MySQL and expires the cookie.
- `GET /api/v1/auth/me` — Returns current authenticated user profile (`id`, `email`, `name`, `role`).

## Core Phase 2 Endpoints

- `GET /api/v1/overview` — Returns genuine real counts from `sites`, `crawl_runs`, `gsc_daily_metrics`, `seo_issues`, and `optimization_proposals`, plus real `integrations_status` flags.
- `GET /api/v1/sites` / `POST /api/v1/sites` — Manage monitored target websites (RBAC: `admin` / `editor` required for mutations).
- `GET /api/v1/activity-logs` — Paginated audit log of authentication, configuration, OAuth, and sync events.

## Phase 3 Google Integration Endpoints

- `GET /api/v1/integrations/status` — Connection readiness, OAuth account/property metadata, sync cursors, and daily quota usage (never returns tokens).
- `POST /api/v1/integrations/google/connect` (`admin`) — Generates PKCE + CSRF `state` Google OAuth URL.
- `GET /api/v1/integrations/google/callback` — Verifies single-use `state`, exchanges code, encrypts tokens with AES-256-GCM, and redirects to `/integrations`.
- `POST /api/v1/integrations/google/disconnect` (`admin`) — Revokes stored token and resets DB status.
- `GET /api/v1/gsc/properties`, `POST /api/v1/gsc/properties/select`, `POST /api/v1/gsc/sync`, `GET /api/v1/gsc/analytics`, `GET /api/v1/gsc/sitemaps`, `POST /api/v1/gsc/sitemaps/submit`, `GET /api/v1/gsc/inspections`, `POST /api/v1/gsc/inspect`
- `GET /api/v1/ga4/properties`, `POST /api/v1/ga4/properties/select`, `POST /api/v1/ga4/sync`, `GET /api/v1/ga4/organic-pages`
- `GET /api/v1/gbp/locations`, `POST /api/v1/gbp/sync`

## Phase 4 SEO Intelligence Endpoints

- **Safe Crawler:** `POST /api/v1/crawls`, `GET /api/v1/crawls`, `GET /api/v1/crawls/{id}`, `POST /api/v1/crawls/{id}/cancel`, `GET /api/v1/crawls/{id}/pages`
- **Technical SEO & Health:** `GET /api/v1/health/summary`, `POST /api/v1/seo/audit`, `GET /api/v1/seo/audits/latest`, `GET /api/v1/seo/audits/compare`, `GET /api/v1/seo/findings`, `GET /api/v1/seo/findings/{id}`, `PATCH /api/v1/seo/findings/{id}`
- **Keyword Intelligence:** `POST /api/v1/keywords/analyze`, `GET /api/v1/keywords/summary`, `GET /api/v1/keywords/opportunities`, `GET /api/v1/keywords/associations`, `PATCH /api/v1/keywords/opportunities/{id}`
- **PageSpeed Insights v5:** `GET /api/v1/pagespeed/status`, `POST /api/v1/pagespeed/audit`, `GET /api/v1/pagespeed/audits`
- **Unified Opportunities & Competitors:** `POST /api/v1/intelligence/refresh`, `GET /api/v1/intelligence/opportunities`, `GET /api/v1/intelligence/opportunities/{id}`, `PATCH /api/v1/intelligence/opportunities/{id}`, `GET /api/v1/competitors`, `POST /api/v1/competitors/analyze`, `POST /api/v1/competitors/discover`

## Phase 5 Autonomous Agent Endpoints

- **Worker Status, Health & Policy:** `GET /api/v1/agent/status`, `GET /api/v1/agent/health`, `GET /api/v1/agent/config`, `PATCH /api/v1/agent/config` (`admin` only; supports `auto_execute_low_risk`, `require_peer_review`, `auto_merge_low_risk_pr`, and `auto_discover_competitors`)
- **Scheduler (`Asia/Kolkata`):** `GET /api/v1/agent/schedules`, `GET /api/v1/agent/schedules/executions`, `PATCH /api/v1/agent/schedules/{id}` (`admin` only), `POST /api/v1/agent/schedules/{id}/run` (`admin` only)
- **Task Queue & Planner:** `GET /api/v1/agent/tasks`, `POST /api/v1/agent/tasks`, `GET /api/v1/agent/tasks/{id}`, `POST /api/v1/agent/tasks/{id}/cancel`, `GET /api/v1/agent/plans`, `POST /api/v1/agent/plans/generate`
- **Decisions & Approvals:** `GET /api/v1/agent/decisions`, `GET /api/v1/agent/approvals`, `POST /api/v1/agent/approvals/{id}/decide` (`admin` only, single-use replay-protected)
- **Changes & Integrations Status:** `GET /api/v1/agent/changes`, `POST /api/v1/agent/changes/verify`, `GET /api/v1/agent/github/status`, `GET /api/v1/agent/website-repo/status`, `GET /api/v1/agent/llm/status`

Mutations (`POST`, `PATCH`) enforce `admin`/`editor` RBAC (`admin` strictly required for agent config, schedule overrides/manual triggers, and approvals), same-origin checks, `DisallowUnknownFields`, and rate limiting. `GOOGLE_PSI_API_KEY`, `GITHUB_TOKEN`, `WEBSITE_REPO_TOKEN`, `LITELLM_API_KEY`, `AI_REVIEWER_API_KEY`, and `AI_SECONDARY_*_API_KEY` are never returned to browser clients.
