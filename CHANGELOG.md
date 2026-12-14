# Changelog

All notable changes to **Macwell SEO Platform** are documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added — Phase 2 (Foundation)
- Repository hygiene and security baseline (`.gitignore`, `.env.example`, `CONTRIBUTING.md`, `SECURITY.md`, `CODE_OF_CONDUCT.md`, `NOTICE`).
- Modular Go backend foundation with environment validation, `log/slog` JSON logging, graceful shutdown, health endpoints, `chi/v5` router, security headers, rate limiting, Argon2id session authentication, RBAC, AES-256-GCM encryption module, MySQL 8.0 connection pool, embedded `golang-migrate` runner, and OpenAPI 3.1 specification.
- MySQL 8.0.46 compatible initial migrations for `macwell_seo` covering auth, sites, OAuth vault, Google integrations, crawler, keywords, content strategy, revisions, internal links, backlinks, and scheduled jobs.
- Next.js (JavaScript) App Router dashboard foundation with Tailwind CSS, Framer Motion, responsive navigation shell, login flow, overview page with genuine empty states, and SSR/client session handling.
- Isolated Dockerfiles, `deploy/docker-compose.yml`, unenabled Nginx reverse proxy template, and MySQL backup/restore scripts.
- GitHub Actions CI workflows for Go tests/vet/vulnerability checks, frontend lint/tests/build, Docker validation, and secret scanning.

### Added — Phase 1 (Inspection & Architecture)
- Initial repository sync, baseline SEO audit of `https://macwelltechnologies.com`, tool evaluation, database schema plan, security model, and phased implementation roadmap.
