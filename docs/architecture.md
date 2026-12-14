# Architecture Overview

Macwell SEO Platform follows a **modular monolith** architecture split cleanly into two runtime services communicating over an internal localhost/Docker bridge network behind Nginx:

1. **Go Backend (`backend/`):**
   - `cmd/server`: HTTP API server with graceful shutdown and optional `--bootstrap-admin` setup mode.
   - `cmd/migrate`: Embedded SQL migration runner (`up`, `down`, `version`).
   - `internal/config`: Environment-driven configuration with strict validation.
   - `internal/logger`: Structured JSON logging (`log/slog`) with sensitive-field protection.
   - `internal/crypto`: AES-256-GCM encryption/decryption helpers and SHA-256/random token generators.
   - `internal/auth`: Argon2id password hashing, DB-backed sessions (`HttpOnly`, `SameSite=Lax`), and RBAC (`admin`, `editor`, `viewer`).
   - `internal/db`: MySQL 8.0+ connection pooling and repositories (`store.go`, `google_store.go`, `crawl_store.go`, `seo_audit_store.go`, `intelligence_store.go`).
   - `internal/google`: Official Google OAuth 2.0 + PKCE and Search Console, optional GA4, and capability-gated GBP clients.
   - `internal/crawler`: SSRF-protected polite HTTP crawler (`ssrf.go`, `robots.go`, `sitemap.go`, `parser.go`, `crawler.go`) with DNS rebinding defense, per-hop redirect validation, `robots.txt` awareness, bounded response/gzip limits, persistent DB frontier queue, and heap backpressure.
   - `internal/seo`: Deterministic technical SEO auditor evaluating crawl telemetry with cross-run finding deduplication, lifecycle state tracking, and audit comparison.
   - `internal/keywords`: Search Console + crawl + Macwell service pillar keyword intelligence engine producing transparent opportunity scores without fabricated search volumes.
   - `internal/pagespeed`: Serialized, 6h-cached PageSpeed Insights v5 client strictly separating CrUX field metrics from Lighthouse lab diagnostics.
   - `internal/intelligence`: Unified multi-signal prioritization engine (`seo_opportunities`) and SSRF-protected public competitor page comparison.
   - `internal/github`: Organization repository-scoped GitHub REST adapter (`Macwell-Technologies/macwell-seo-platform`), branch/PR workflows, CI check-run polling, and diff/secret scanning.
   - `internal/agent`: Persistent background supervisor (`supervisor.go`), `Asia/Kolkata` scheduler (`scheduler/`), DB-leased task queue with backoff (`queue/`), deterministic evidence-backed planner (`planner/`), centralized policy & prompt-injection guard (`policy/`), controlled execution & single-use approval verifier (`executor/`), optional budget-capped LiteLLM adapter (`llm/`), and SSRF-safe live monitor/learning evaluator (`monitor/`).
   - `internal/api`: `chi/v5` HTTP router, security headers, CORS, IP rate limiting, request validation, uniform error envelopes, health checks, and OpenAPI 3.1 endpoints.

2. **Next.js Frontend (`frontend/`):**
   - Pure JavaScript (`.js`/`.jsx`) App Router application.
   - Tailwind CSS design system + Framer Motion subtle UI transitions (`prefers-reduced-motion` aware).
   - Authenticated dashboard shell (`Sidebar`, `Topbar`, responsive mobile drawer), `/login`, `/` overview with genuine empty states, and `/api/*` server-side proxy helpers so session cookies stay `HttpOnly` and secure.

3. **Persistence (`macwell_seo` on Host MySQL 8.0):**
   - Dedicated database and least-privilege user (`macwell_seo_app`) without interfering with co-hosted databases.
   - Docker containers connect via explicit `host-gateway` networking (`host.docker.internal:3306`) only after verifying host MySQL listener grants and firewall rules.
