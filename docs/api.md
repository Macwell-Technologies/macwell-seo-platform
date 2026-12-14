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

- `GET /api/v1/overview` — Returns genuine real counts from `sites`, `crawl_runs`, `gsc_daily_metrics`, `seo_issues`, and `optimization_proposals` (returns zeros and integration status flags when not yet connected).
- `GET /api/v1/sites` / `POST /api/v1/sites` — Manage monitored target websites (RBAC: `admin` / `editor` required for mutations).
- `GET /api/v1/activity-logs` — Paginated audit log of authentication, configuration, and platform events.
