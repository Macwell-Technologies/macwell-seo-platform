# Production VPS Deployment & Operations Runbook (`seo.macwelltechnologies.com`)

This runbook documents the exact commands to deploy **Macwell SEO Platform** on your Ubuntu 24.04.4 VPS (`94.136.191.175`) without disturbing existing services (`macwelltechnologies.com`, `PulseCRM`, `WAHA`, `School ERP`, Java services, or existing MySQL 8.0.46 databases).

---

## 1. Read-Only VPS Discovery (Run First)

Verify available RAM/disk, free ports `8086` and `3021`, MySQL listeners, Docker networks, and UFW before creating anything:

```bash
free -h
df -h /
ss -tlnp | grep -E ':8086|:3021|:3306' || true
docker network ls
docker network inspect bridge --format '{{json .IPAM.Config}}'
docker network inspect docker_default --format '{{json .IPAM.Config}}' 2>/dev/null || true
sudo ufw status verbose
sudo mysql -u root -p -e "SELECT user, host FROM mysql.user;"
```

Expected safety check:
- Ports `127.0.0.1:8086` and `127.0.0.1:3021` are free.
- Existing containers (`waha`, `docker-api-1`, `docker-web-1`, `ktmtl-backend`, etc.) and databases remain untouched.
- MySQL binds strictly on `127.0.0.1:3306` and `172.18.0.1:3306` (not `0.0.0.0:3306`), and `3306/tcp` remains `DENY IN Anywhere`.
- Existing Docker networks occupy `172.17.0.0/16` (`bridge`), `172.18.0.0/16` (`ktmtl_default`), and `172.19.0.0/16` (`docker_default`), so `deploy/docker-compose.yml` pins `macwell_seo_internal` to unused `172.28.0.0/16`.

---

## 2. DNS Setup (Required Before Certbot HTTPS)

Currently `macwelltechnologies.com` resolves via Cloudflare, while `seo.macwelltechnologies.com` has no DNS record yet.

1. Log in to **Cloudflare DNS** for `macwelltechnologies.com`.
2. Add an `A` record:
   - **Name:** `seo`
   - **IPv4 address:** `94.136.191.175`
   - **Proxy status:** Start with **DNS only (grey cloud)** so Let's Encrypt HTTP-01 (`certbot --nginx`) completes cleanly; you can enable Cloudflare proxy (**Proxied / Full Strict**) afterwards if desired.
3. Verify DNS propagation from the VPS:

```bash
getent ahosts seo.macwelltechnologies.com
```

---

## 3. Automated Bootstrap Script OR Step-by-Step Server Setup

### Option A — Automated Idempotent Setup Script (`deploy/scripts/setup-vps.sh`)

```bash
sudo mkdir -p /opt/macwell-seo-platform
sudo chown -R "$(id -u):$(id -g)" /opt/macwell-seo-platform
git clone https://github.com/Macwell-Technologies/macwell-seo-platform.git /opt/macwell-seo-platform
cd /opt/macwell-seo-platform
bash deploy/scripts/setup-vps.sh
```

> **Note:** `setup-vps.sh` generates strong CSPRNG values for `DB_PASSWORD`, `SESSION_SECRET`, `TOKEN_ENCRYPTION_KEY`, and initial `BOOTSTRAP_ADMIN_PASSWORD` inside `/opt/macwell-seo-platform/.env` (mode `0600`) without printing them to logs. Inspect `/opt/macwell-seo-platform/.env` directly as the server admin to obtain your initial admin password, then change it and blank `BOOTSTRAP_ADMIN_PASSWORD=` after first login.

### Option B — Manual Step-by-Step Setup

1. Clone into dedicated directory `/opt/macwell-seo-platform`:

```bash
sudo mkdir -p /opt/macwell-seo-platform
sudo chown -R "$(id -u):$(id -g)" /opt/macwell-seo-platform
git clone https://github.com/Macwell-Technologies/macwell-seo-platform.git /opt/macwell-seo-platform
cd /opt/macwell-seo-platform
```

2. Create `.env` with mode `0600` using generated CSPRNG secrets:

```bash
cp .env.example .env
chmod 600 .env
echo "Generated SESSION_SECRET=$(openssl rand -hex 32)"
echo "Generated TOKEN_ENCRYPTION_KEY=$(openssl rand -hex 32)"
echo "Generated DB_PASSWORD=$(openssl rand -base64 24 | tr -d '/+=' | head -c 28)"
```

Edit `/opt/macwell-seo-platform/.env` and set:
- `APP_ENV=production`
- `APP_BASE_URL=https://seo.macwelltechnologies.com`
- `CORS_ALLOWED_ORIGINS=https://seo.macwelltechnologies.com`
- `COOKIE_SECURE=true`
- `DB_HOST=172.18.0.1` *(or verified host gateway from Section 1)*
- `DB_NAME=macwell_seo`
- `DB_USER=macwell_seo_app`
- `DB_PASSWORD=<generated password>`
- `SESSION_SECRET=<64-char hex>`
- `TOKEN_ENCRYPTION_KEY=<64-char hex>`
- `BOOTSTRAP_ADMIN_EMAIL=admin@macwelltechnologies.com`
- `BOOTSTRAP_ADMIN_NAME=Macwell Admin`
- `BOOTSTRAP_ADMIN_PASSWORD=<strong-initial-password>`
- `GOOGLE_OAUTH_REDIRECT_URL=https://seo.macwelltechnologies.com/api/v1/integrations/google/callback`
- `AUTO_PUBLISH_ENABLED=false`
- `WEBSITE_PR_ONLY=true`

3. Provision isolated MySQL database and least-privilege user (prompting once for existing MySQL `root` password):

```bash
DB_PASS="$(grep -E '^DB_PASSWORD=' /opt/macwell-seo-platform/.env | head -n1 | cut -d'=' -f2-)"
mysql -u root -p <<SQL
CREATE DATABASE IF NOT EXISTS \`macwell_seo\` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
CREATE USER IF NOT EXISTS 'macwell_seo_app'@'127.0.0.1' IDENTIFIED BY '${DB_PASS}';
CREATE USER IF NOT EXISTS 'macwell_seo_app'@'172.28.%' IDENTIFIED BY '${DB_PASS}';
GRANT SELECT, INSERT, UPDATE, DELETE, CREATE, ALTER, INDEX, REFERENCES, DROP ON \`macwell_seo\`.* TO 'macwell_seo_app'@'127.0.0.1';
GRANT SELECT, INSERT, UPDATE, DELETE, CREATE, ALTER, INDEX, REFERENCES, DROP ON \`macwell_seo\`.* TO 'macwell_seo_app'@'172.28.%';
FLUSH PRIVILEGES;
SQL
unset DB_PASS
```

4. Insert a UFW allow rule **at position 1 (above `3306/tcp DENY IN Anywhere`)** for ONLY the isolated `172.28.0.0/16` Compose subnet to reach `172.18.0.1:3306`:

```bash
sudo ufw insert 1 allow from 172.28.0.0/16 to 172.18.0.1 port 3306 proto tcp comment 'macwell-seo backend to host mysql'
```

5. Build images, run migrations (`000001`–`000005`), bootstrap initial admin, and start the stack:

```bash
cd /opt/macwell-seo-platform
mkdir -p backups logs && chmod 700 backups logs
docker compose --env-file .env -p macwell-seo -f deploy/docker-compose.yml config -q
docker compose --env-file .env -p macwell-seo -f deploy/docker-compose.yml build backend frontend
docker compose --env-file .env -p macwell-seo -f deploy/docker-compose.yml run --rm backend /app/migrate up
docker compose --env-file .env -p macwell-seo -f deploy/docker-compose.yml run --rm backend /app/server --bootstrap-admin
docker compose --env-file .env -p macwell-seo -f deploy/docker-compose.yml up -d --remove-orphans
```

---

## 4. Nginx & HTTPS Setup (`seo.macwelltechnologies.com`)

After DNS resolves to `94.136.191.175`:

```bash
sudo mkdir -p /var/www/macwell-seo/certbot
sudo cp /opt/macwell-seo-platform/deploy/nginx/seo.macwelltechnologies.com.conf /etc/nginx/sites-available/seo.macwelltechnologies.com.conf
sudo ln -sf /etc/nginx/sites-available/seo.macwelltechnologies.com.conf /etc/nginx/sites-enabled/seo.macwelltechnologies.com.conf
sudo nginx -t && sudo systemctl reload nginx
sudo certbot --nginx -d seo.macwelltechnologies.com
sudo nginx -t && sudo systemctl reload nginx
```

---

## 5. GitHub Actions Auto-Deploy Secrets (On GitHub Repository)

Add these **Repository Secrets** on `https://github.com/Macwell-Technologies/macwell-seo-platform/settings/secrets/actions` to enable `.github/workflows/deploy.yml` after green CI runs:

| Secret | Value |
|---|---|
| `VPS_HOST` | `94.136.191.175` |
| `VPS_USER` | Your SSH deployment username |
| `VPS_PORT` | `22` (or custom SSH port) |
| `VPS_SSH_KEY` | Dedicated Ed25519 private key authorized in `~/.ssh/authorized_keys` on the VPS |
| `VPS_APP_DIR` | `/opt/macwell-seo-platform` |

---

## 6. Optional Runtime Integrations in `/opt/macwell-seo-platform/.env`

Never commit credentials to Git. Configure optional integrations directly in `.env`, then restart only `backend`:

### Google Integrations (Search Console, GA4, PSI, GBP)
- `GOOGLE_OAUTH_CLIENT_ID` & `GOOGLE_OAUTH_CLIENT_SECRET` (Authorized Redirect URI: `https://seo.macwelltechnologies.com/api/v1/integrations/google/callback`).
- `GOOGLE_PSI_API_KEY` (server-side only; never exposed to browser JS).
- Do **not** use the Google Indexing API for normal service pages or blog posts; use GSC sitemap submission & URL Inspection.

### GitHub Autonomous PR Integration
- Fine-grained PAT scoped strictly to `Macwell-Technologies/macwell-seo-platform`:
  - **Permissions:** Actions (`Read-only`), Commit statuses (`Read-only`), Contents (`Read and write`), Pull requests (`Read and write`).
  - Set `GITHUB_TOKEN=...`, `GITHUB_OWNER=Macwell-Technologies`, `GITHUB_REPO=macwell-seo-platform`, `GITHUB_PR_ONLY=true`.

### Separate Website Source Repository Adapter (`savangajera7/macwell`)
- Fine-grained PAT scoped strictly to your website source repository:
  - Set `WEBSITE_REPO_OWNER=savangajera7`, `WEBSITE_REPO_NAME=macwell`, `WEBSITE_REPO_BRANCH=main`, `WEBSITE_REPO_TOKEN=...`, `WEBSITE_REPO_FRAMEWORK=nextjs-ts-pnpm`, `WEBSITE_PR_ONLY=true`.
- Keep `AUTO_PUBLISH_ENABLED=false` initially so proposals and PRs require explicit approval. When ready for autonomous updates, set `AUTO_PUBLISH_ENABLED=true`, add the metadata bridge from `deploy/website-bridge/README.md` into `savangajera7/macwell` (`src/data/seo-overrides.json` + `src/lib/metadata.ts`), and enable low-risk execution + CI-gated PR auto-merge under **Agent Overview**.

### Multi-Provider AI Pool & Independent Cross-Model Peer Reviewer
- Primary Author (`LITELLM_BASE_URL`, `LITELLM_API_KEY`, `LITELLM_MODEL`, optional `LITELLM_FALLBACK_MODEL`), plus optional independent Peer Reviewer (`AI_REVIEWER_BASE_URL`, `AI_REVIEWER_API_KEY`, `AI_REVIEWER_MODEL`) and failover pool (`AI_SECONDARY_1_*`, `AI_SECONDARY_2_*`).
- Before opening or auto-merging any website SEO PR, an independent reviewer model + deterministic validator checks the proposed diff for length limits, prompt-injection cleanliness, and verified business claims (`reviewer_verdict=approved`).

Apply `.env` changes safely:

```bash
cd /opt/macwell-seo-platform
docker compose --env-file .env -p macwell-seo -f deploy/docker-compose.yml up -d backend
bash deploy/scripts/verify-deployment.sh
```

---

## 7. Verification, Resource Monitoring & Backups

```bash
cd /opt/macwell-seo-platform
bash deploy/scripts/verify-deployment.sh
docker logs --tail 100 macwell-seo-backend
docker logs --tail 100 macwell-seo-frontend
```

Manual compressed & checksummed DB backup (reads `.env` safely over `127.0.0.1` without executing `.env`):

```bash
cd /opt/macwell-seo-platform
BACKUP_DIR=/opt/macwell-seo-platform/backups ./deploy/scripts/backup-db.sh
```

Install daily `macwell_seo` DB backup cron (02:30 server time) safely into user crontab:

```bash
(crontab -l 2>/dev/null | grep -v 'deploy/scripts/backup-db.sh'; echo '30 2 * * * cd /opt/macwell-seo-platform && BACKUP_DIR=/opt/macwell-seo-platform/backups ./deploy/scripts/backup-db.sh >>/opt/macwell-seo-platform/logs/backup.log 2>&1') | crontab -
crontab -l | grep backup-db.sh
```

---

## 8. Rollback Procedure (Affects Only `macwell-seo` Stack)

If a release misbehaves:

```bash
cd /opt/macwell-seo-platform
PREV_SHA="$(cat .last_deploy_commit)"
git checkout "${PREV_SHA}"
docker compose -p macwell-seo -f deploy/docker-compose.yml build backend frontend
docker compose -p macwell-seo -f deploy/docker-compose.yml up -d --remove-orphans
```

Or stop only the SEO platform stack cleanly without touching existing services:

```bash
cd /opt/macwell-seo-platform
docker compose -p macwell-seo -f deploy/docker-compose.yml down
```

If a database schema restore is required (never touch any existing database):

```bash
cd /opt/macwell-seo-platform
./deploy/scripts/restore-db.sh /opt/macwell-seo-platform/backups/<backup-file>.sql.gz
```
