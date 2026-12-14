# Contributing to Macwell SEO Platform

Thank you for contributing to **Macwell SEO Platform**, maintained by [Macwell Technologies](https://macwelltechnologies.com).

## Principles

1. **Ethical SEO Only:** No artificial traffic generation, fake impressions/clicks, search engine scraping in violation of Terms of Service, link spam, or fabricated metrics.
2. **Evidence-First:** Never invent analytics, volumes, or audit results. Show genuine data, loading states, empty states, or explicit error messages.
3. **Safety by Default:** Automated publishing and database mutations must support explicit approval gates, immutable revisions, and rollback paths.
4. **JavaScript Frontend / Go Backend:** Keep the backend in Go (`backend/`) and the Next.js frontend in JavaScript (`.js`/`.jsx`, no TypeScript) per project architecture.

## Development Workflow

1. Fork the repository and create a feature branch from `main` (e.g., `feat/crawler-canonical-check`).
2. Copy `.env.example` to `.env` for local configuration; **never commit `.env` or real credentials**.
3. Follow language conventions:
   - Go: `gofmt`, `go vet`, `go test -race ./...`, small cohesive packages under `backend/internal/`.
   - Frontend: ESLint clean, responsive across desktop/tablet/mobile, accessible semantic markup, tests passing.
4. Update documentation (`docs/`, `backend/openapi/openapi.yaml`, `CHANGELOG.md`) when changing APIs, schema migrations, or environment variables.
5. Add unit and integration tests for every new feature or bug fix.

## Pull Request Checklist

- [ ] Tests pass locally (`go test -race ./...`, `npm run lint`, `npm test`, `npm run build`).
- [ ] Migrations include both `.up.sql` and `.down.sql` files compatible with MySQL 8.0.
- [ ] No secrets, private server IPs, or production dumps are included in commits.
- [ ] New third-party dependencies are documented in `NOTICE` where required by their licenses.
