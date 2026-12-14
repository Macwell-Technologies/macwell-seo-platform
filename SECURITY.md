# Security Policy

## Supported Versions

Active development happens on the `main` branch. Security patches apply to `main` and tagged releases.

## Reporting a Vulnerability

**Do not open a public GitHub issue for security vulnerabilities.**

Please report security issues privately to:
- **Email:** `project@macwelltechnologies.com` (Subject: `[SECURITY] Macwell SEO Platform Vulnerability Report`)

Include:
- Description of the vulnerability and affected component/file.
- Steps to reproduce or minimal proof of concept.
- Potential impact assessment.

We aim to acknowledge reports within **48 hours** and coordinate remediation before public disclosure.

## Security Design Expectations

- All OAuth refresh/access tokens and external API credentials must be encrypted at rest using AES-256-GCM (`TOKEN_ENCRYPTION_KEY`) before database storage.
- Never log secrets, authorization headers, session tokens, or SQL connection strings.
- Never expose database ports (`3306`) or internal backend/frontend ports publicly.
- Use least-privilege MySQL credentials restricted strictly to the `macwell_seo` database.
- Keep `AUTO_PUBLISH_ENABLED=false` unless explicitly authorized with revision snapshots and rollback verified.
