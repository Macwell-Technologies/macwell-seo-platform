# Architecture Overview

Macwell SEO Platform follows a **modular monolith** architecture split cleanly into two runtime services communicating over an internal localhost/Docker bridge network behind Nginx:

1. **Go Backend (`backend/`):**
   - `cmd/server`: HTTP API server with graceful shutdown and optional `--bootstrap-admin` setup mode.
   - `cmd/migrate`: Embedded SQL migration runner (`up`, `down`, `version`).
   - `internal/config`: Environment-driven configuration with strict validation.
   - `internal/logger`: Structured JSON logging (`log/slog`) with sensitive-field protection.
   - `internal/crypto`: AES-256-GCM encryption/decryption helpers and SHA-256/random token generators.
   - `internal/auth`: Argon2id password hashing, DB-backed sessions (`HttpOnly`, `SameSite=Lax`), and RBAC (`admin`, `editor`, `viewer`).
   - `internal/db`: MySQL 8.0+ connection pooling and data repositories.
   - `internal/api`: `chi/v5` HTTP router, security headers, CORS, IP rate limiting, request validation, uniform error envelopes, health checks, and OpenAPI 3.1 endpoints.

2. **Next.js Frontend (`frontend/`):**
   - Pure JavaScript (`.js`/`.jsx`) App Router application.
   - Tailwind CSS design system + Framer Motion subtle UI transitions (`prefers-reduced-motion` aware).
   - Authenticated dashboard shell (`Sidebar`, `Topbar`, responsive mobile drawer), `/login`, `/` overview with genuine empty states, and `/api/*` server-side proxy helpers so session cookies stay `HttpOnly` and secure.

3. **Persistence (`macwell_seo` on Host MySQL 8.0):**
   - Dedicated database and least-privilege user (`macwell_seo_app`) without interfering with co-hosted databases.
   - Docker containers connect via explicit `host-gateway` networking (`host.docker.internal:3306`) only after verifying host MySQL listener grants and firewall rules.
