# Macwell SEO Platform

Open-source SEO automation, technical audit, Search Console intelligence, and safe website optimization platform built by [Macwell Technologies](https://macwelltechnologies.com) for `https://macwelltechnologies.com`.

> **Current Phase:** Phase 6 — Production Readiness, Separate Website Repository Adapter, GitHub-to-VPS CD Pipeline & Deployment Runbook (Backend + Frontend + Persistent Autonomous Agent).

## Overview

Macwell SEO Platform is a modular monolith connecting technical SEO diagnostics, official Google Search Console / GA4 / PageSpeed Insights telemetry, keyword intelligence, internal linking, structured data validation, and safety-gated content publishing into a self-hosted open-source application.

Core principles:
- Official Google APIs and respectful `robots.txt`-aware crawling only.
- Genuine telemetry, loading states, errors, and empty states (no fabricated search volumes, clicks, doorway pages, or spam links).
- Reversible optimization workflows with manual approval by default (`AUTO_PUBLISH_ENABLED=false`) and immutable revision snapshots.

## Features

- **Phase 2 Foundation (Implemented):**
  - Modular Go REST API (`chi/v5`), structured `log/slog` JSON logging, graceful shutdown, strict input validation, and OpenAPI 3.1 documentation.
  - Argon2id authentication, DB-backed `HttpOnly` sessions, RBAC (`admin`, `editor`, `viewer`), activity audit logs, and AES-256-GCM encryption module for OAuth tokens.
  - MySQL 8.0.46 compatible schema and embedded `golang-migrate` runner targeting a dedicated `macwell_seo` database.
  - Responsive Next.js (JavaScript) + Tailwind CSS + Framer Motion admin dashboard with login, navigation shell, and genuine empty-state overview.
  - Isolated Dockerfiles, Docker Compose blueprint, unenabled Nginx reverse proxy config, database backup/restore scripts, and GitHub Actions CI/security pipelines.
- **Phase 3 (Implemented):**
  - Google OAuth 2.0 + PKCE flow with AES-256-GCM encrypted token storage, refresh, and revocation (`backend/internal/google`).
  - Google Search Console property discovery, incremental Search Analytics sync, sitemap monitoring/submission, and quota-guarded URL Inspection.
  - Optional GA4 organic landing page telemetry and capability-gated Google Business Profile support.
  - Dashboard views for `/integrations`, `/search-console`, `/rankings`, and `/analytics`.
- **Phase 4 (Implemented):**
  - SSRF-protected polite Go website crawler (`backend/internal/crawler`) with host allowlists, DNS rebinding protection, redirect validation, `robots.txt` awareness, XML sitemap discovery, persistent crawl queue, cancellation, and backpressure.
  - Deterministic technical SEO auditor (`backend/internal/seo`) checking indexing, canonicals, broken links, duplicates, metadata, heading structure, images, JSON-LD syntax/structure, response speed, compression, and mobile viewport with deduplicated lifecycle tracking (`new`, `recurring`, `resolved`, `regressed`).
  - Keyword intelligence engine (`backend/internal/keywords`) discovering 10 opportunity types across Search Console query history, crawled pages, and Macwell Technologies' 9 core service pillars without fabricating search volumes.
  - Official PageSpeed Insights v5 integration (`backend/internal/pagespeed`) with strict separation between CrUX field telemetry and Lighthouse lab measurements, 6h caching, quota tracking, and honest missing-key reporting (`GOOGLE_PSI_API_KEY`).
  - Unified prioritization engine (`backend/internal/intelligence`) combining technical, keyword, and performance signals deterministically without requiring AI availability, plus SSRF-safe public competitor topic analysis.
  - Next.js JavaScript dashboard pages for `/health`, `/technical-audit`, `/keywords`, `/performance`, `/opportunities`, and `/competitors`.
- **Phase 5 (Implemented):**
  - Persistent background agent worker (`backend/internal/agent`) starting and shutting down gracefully inside the server lifecycle independently of HTTP requests or dashboard sessions, recovering stale locks after restarts.
  - Persistent `Asia/Kolkata` scheduler (`scheduler`) running 12 configurable monitoring, sync, audit, crawling, planning, execution, and reporting jobs with DB lease locking and host CPU/memory backpressure.
  - Deterministic evidence-backed planner (`planner`) with idempotent queue deduplication, bounded worker retries with exponential backoff + jitter (`queue`), and explicit separation of observed facts, calculations, heuristics, and optional AI hints.
  - Centralized risk-classification & kill-switch policy engine (`policy`) enforcing explicit human approval on high-risk actions and replay-protected single-use approval nonces (`executor`).
  - Repository-scoped GitHub REST integration (`internal/github`) creating isolated branches and PRs with secret/path scanning, CI check tracking, deployment verification, and reversible rollback support.
  - Optional budget-capped LiteLLM OpenAI-compatible client (`agent/llm`) with primary->fallback model retry and untrusted-data prompt-injection filtering.
  - JavaScript Next.js dashboard views for `/agent`, `/agent/tasks`, `/agent/approvals`, `/agent/scheduler`, `/agent/changes`, `/agent/activity`, and expanded `/integrations` cards.
- **Phase 6 (Implemented):**
  - Separate website repository adapter (`backend/internal/website`) tailored to Next.js TypeScript + pnpm (`savangajera7/macwell`) with isolated credentials (`WEBSITE_REPO_TOKEN`), PR-only defaults (`WEBSITE_PR_ONLY=true`), SEO file discovery, and `/api/v1/agent/website-repo/status`.
  - GitHub-to-VPS CD pipeline (`.github/workflows/deploy.yml`), idempotent VPS bootstrap (`deploy/scripts/setup-vps.sh`), health verification (`deploy/scripts/verify-deployment.sh`), hardened Docker/Nginx config, and [docs/production-runbook.md](docs/production-runbook.md).
- **Upcoming Operations:**
  - Server-side provisioning, DNS & TLS setup (`seo.macwelltechnologies.com`), OAuth/GitHub/LiteLLM secret configuration, and live smoke validation using the production runbook.

## Architecture

```text
Internet (HTTPS :443)
  └── Nginx Reverse Proxy (seo.macwelltechnologies.com)
        ├── /api/* , /openapi.* , /healthz ──▶ Go Backend (:8086 internal)
        │                                          └── Host MySQL 8.0 (:3306, DB: macwell_seo)
        └── /* ────────────────────────────────▶ Next.js JS Frontend (:3021 internal)
```

See [docs/architecture.md](docs/architecture.md) for the full module structure.

## Technology Stack

- **Backend:** Go, `chi/v5`, `go-sql-driver/mysql`, `golang-migrate/v4`, `validator/v10`, `log/slog`, Argon2id, AES-256-GCM, OpenAPI 3.1.
- **Frontend:** Next.js App Router (JavaScript), React, Tailwind CSS, Framer Motion, Lucide Icons.
- **Database:** Existing MySQL 8.0 / MariaDB instance (`macwell_seo` database, least-privilege `macwell_seo_app` user).
- **Infrastructure:** Docker, Docker Compose, Nginx reverse proxy, GitHub Actions (`go test`, `govulncheck`, `gosec`, ESLint, Vitest, Next.js build, Trivy, Gitleaks).

## Screenshots

*Screenshots will be added in Phase 6 after all 17 live dashboard screens are implemented.*

## Installation

### Prerequisites
- Go `1.25+`
- Node.js `22+` and `npm`
- Existing MySQL `8.0+` (or compatible MariaDB instance for local dev)

### 1. Clone and Configure
```bash
git clone https://github.com/Macwell-Technologies/macwell-seo-platform.git
cd macwell-seo-platform
cp .env.example .env
```

Generate cryptographic keys:
```bash
openssl rand -hex 32   # SESSION_SECRET
openssl rand -hex 32   # TOKEN_ENCRYPTION_KEY (64 hex chars = 32 bytes)
```

### 2. Initialize Database Schema & Admin User
```bash
cd backend
go run ./cmd/migrate up
go run ./cmd/server --bootstrap-admin
```
*(Set `BOOTSTRAP_ADMIN_EMAIL`, `BOOTSTRAP_ADMIN_NAME`, and `BOOTSTRAP_ADMIN_PASSWORD` in `.env` before running `--bootstrap-admin`.)*

## Configuration

All runtime configuration is environment-driven via `.env` (never committed). See [.env.example](.env.example) for all placeholders:
- `DB_HOST`, `DB_PORT`, `DB_NAME`, `DB_USER`, `DB_PASSWORD`: Connects to `macwell_seo`. Inside Docker on Linux, use `DB_HOST=host.docker.internal` with verified host gateway routing.
- `SESSION_SECRET` and `TOKEN_ENCRYPTION_KEY`: Required cryptographic secrets; the backend fails fast if missing or weak in production.
- `AUTO_PUBLISH_ENABLED`: Defaults to `false` globally (kill-switch blocking autonomous code changes until explicitly permitted).
- `AGENT_ENABLED`, `AGENT_TIMEZONE`, `GITHUB_TOKEN`, `GITHUB_OWNER`, `GITHUB_REPO`, `WEBSITE_REPO_*`, `LITELLM_*`, `AI_REVIEWER_*`, `AI_SECONDARY_*`: Autonomous agent scheduling, repository-scoped GitHub PR automation + CI-gated auto-merge (`src/data/seo-overrides.json` bridge via [deploy/website-bridge/README.md](deploy/website-bridge/README.md)), multi-provider AI failover pool, and cross-model peer review. See [docs/agent-operations.md](docs/agent-operations.md) for the full setup, permission, and recovery guide.

## API Setup

OpenAPI 3.1 specification lives at [backend/openapi/openapi.yaml](backend/openapi/openapi.yaml) and is served by the API at:
- `GET /api/v1/openapi.yaml`
- `GET /api/v1/openapi.json`
- `GET /healthz` and `GET /readyz`

See [docs/api.md](docs/api.md) for authentication and endpoint details.

## Development Instructions

```bash
# Run Go backend (port 8086)
cd backend && go run ./cmd/server

# Run Go unit & integration tests
cd backend && go test -race ./...

# Run Next.js JavaScript dashboard (port 3021)
cd frontend && npm ci && npm run dev -- -p 3021

# Run frontend lint, component tests & build
cd frontend && npm run lint && npm test && npm run build
```

See [docs/database.md](docs/database.md) and [docs/deployment.md](docs/deployment.md) for database migrations, backups, and deployment details.

## Security Notes

- Never commit `.env` files, private SSH keys, credentials, or production database dumps.
- Never expose MySQL (`3306`) or internal container ports publicly.
- OAuth tokens are encrypted at rest with AES-256-GCM before storage.
- Report vulnerabilities privately via [SECURITY.md](SECURITY.md).

## Roadmap

- [x] Phase 1: Inspection, Baseline SEO Audit & Architecture Plan
- [x] Phase 2: Go + Next.js Foundation, MySQL Migrations, Docker & CI
- [x] Phase 3: Google Search Console, GA4, PSI & GBP Integrations
- [x] Phase 4: Technical SEO Crawler, Auditor & Keyword Intelligence
- [x] Phase 5: Persistent Autonomous SEO Agent, Scheduler & Approval Engine
- [x] Phase 6: Separate Website Adapter, Production Hardening, CD Pipeline & VPS Runbook
- [x] Live VPS Deployment (`seo.macwelltechnologies.com`) + Multi-Provider Peer Review, `seo-overrides.json` Bridge, CI-Gated PR Auto-Merge & Auto Competitor Discovery

## Contribution Guidelines

Contributions are welcome! Please read [CONTRIBUTING.md](CONTRIBUTING.md) and [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md) before submitting pull requests.

## License

Original source code is licensed under the [MIT License](LICENSE) (`Copyright (c) 2026 Macwell Technologies`). Third-party packages retain their respective licenses; see [NOTICE](NOTICE).
