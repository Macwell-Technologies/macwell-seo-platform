# Deployment Blueprint (`seo.macwelltechnologies.com`)

> **Production Safety:** Never disturb existing VPS applications (`macwelltechnologies.com`, `PulseCRM`, `WAHA`, `School ERP`, existing Java services) or existing host MySQL 8.0.46 databases. See [docs/production-runbook.md](production-runbook.md) for the complete copy-pasteable Ubuntu 24.04.4 setup, DNS, Certbot, GitHub Actions CD, verification, and rollback commands.

## Target Production Topology

- **Host OS:** Ubuntu 24.04.4 LTS
- **Database:** Existing host MySQL 8.0.46 on port `3306` (never start a second MySQL server or expose `3306` publicly).
- **Reverse Proxy:** Existing host Nginx terminating TLS via Certbot and forwarding `seo.macwelltechnologies.com` to loopback-bound containers:
  - Backend candidate port: `127.0.0.1:8086` (must verify free on VPS before enabling).
  - Frontend candidate port: `127.0.0.1:3021` (must verify free on VPS before enabling).

## Pre-Deployment Verification Checklist (Read-Only on VPS)

Before creating `macwell_seo` or running `docker compose up`:
1. Inspect existing Docker bridge networks (`docker network inspect bridge`, `docker network inspect docker_default`) to confirm which subnet gateway MySQL listens on (do not assume `172.18.0.1` for new user-defined networks without checking).
2. Inspect `sudo ufw status verbose` to verify port `3306` is blocked externally.
3. Verify candidate ports `8086` and `3021` are unused (`ss -tlnp`).
4. Create `macwell_seo` database and least-privilege `macwell_seo_app` user scoped strictly to `macwell_seo.*` and the verified host/bridge IP.
5. Copy `deploy/nginx/seo.macwelltechnologies.com.conf` only after ports are confirmed, test with `sudo nginx -t`, issue TLS with Certbot, and reload Nginx safely without disturbing existing sites.

## Rollback Plan

1. Keep previous Docker image tags locally (`macwell-seo-backend:<prev>`, `macwell-seo-frontend:<prev>`).
2. Always capture a verified `deploy/scripts/backup-db.sh` snapshot before running new migrations.
3. Roll back containers via `IMAGE_TAG=<prev> docker compose -p macwell-seo -f deploy/docker-compose.yml up -d` and revert schema migrations only if necessary using verified backups.
