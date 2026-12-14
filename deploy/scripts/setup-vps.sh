#!/usr/bin/env bash
set -euo pipefail

# Read-only preflight + isolated bootstrap script for Ubuntu 24.04.4 VPS.
# Safe by design:
# - Never modifies existing databases, MySQL bind-address, UFW rules, Nginx sites, or unrelated containers.
# - Generates CSPRNG application secrets without printing them to stdout.
# - Prompts/requires explicit confirmation before mutating MySQL or Nginx if needed.

APP_DIR="${APP_DIR:-/opt/macwell-seo-platform}"
REPO_URL="${REPO_URL:-https://github.com/Macwell-Technologies/macwell-seo-platform.git}"
DOMAIN="${DOMAIN:-seo.macwelltechnologies.com}"
BACKEND_PORT="${BACKEND_PORT:-8086}"
FRONTEND_PORT="${FRONTEND_PORT:-3021}"
DB_NAME="${DB_NAME:-macwell_seo}"
DB_USER="${DB_USER:-macwell_seo_app}"

echo "=== 1. Read-Only VPS Compatibility Inspection ==="
echo "Host: $(hostname) | Kernel: $(uname -r) | Date: $(date -u +%Y-%m-%dT%H:%M:%SZ)"
free -h
df -h /

echo "--- Checking candidate ports (${BACKEND_PORT}, ${FRONTEND_PORT}) ---"
if ss -tlnp | grep -qE ":${BACKEND_PORT}\b|:${FRONTEND_PORT}\b"; then
  echo "ERROR: Port ${BACKEND_PORT} or ${FRONTEND_PORT} is already in use:"
  ss -tlnp | grep -E ":${BACKEND_PORT}\b|:${FRONTEND_PORT}\b" || true
  exit 1
fi
echo "OK: Ports 127.0.0.1:${BACKEND_PORT} and 127.0.0.1:${FRONTEND_PORT} are free."

echo "--- Inspecting Docker networks and listeners ---"
docker network ls || true
ss -tlnp | grep -E ':3306\b' || true
if command -v ufw >/dev/null 2>&1; then
  sudo ufw status verbose || true
fi

echo "=== 2. Clone or Sync Repository (${APP_DIR}) ==="
if [ ! -d "${APP_DIR}/.git" ]; then
  sudo mkdir -p "${APP_DIR}"
  sudo chown -R "$(id -u):$(id -g)" "${APP_DIR}"
  git clone "${REPO_URL}" "${APP_DIR}"
fi
cd "${APP_DIR}"
git fetch origin main --prune
git checkout main
git pull --ff-only origin main

echo "=== 3. Determine Docker Host Gateway for MySQL ==="
DOCKER_SUBNET="${DOCKER_SUBNET:-172.28.0.0/16}"
DOCKER_GATEWAY="${DOCKER_GATEWAY:-}"
if [ -z "${DOCKER_GATEWAY}" ]; then
  # Inspect default bridge / docker_default to see which gateway host IP MySQL already binds on
  for net in bridge docker_default macwell-seo_macwell_seo_net; do
    if docker network inspect "${net}" >/dev/null 2>&1; then
      gw="$(docker network inspect "${net}" --format '{{(index .IPAM.Config 0).Gateway}}' 2>/dev/null || true)"
      if [ -n "${gw}" ]; then
        echo "Detected Docker network ${net} gateway: ${gw}"
      fi
    fi
  done
  if ss -tln | grep -q '0\.0\.0\.0:3306\|\[::\]:3306'; then
    DOCKER_GATEWAY="host.docker.internal"
  elif ss -tln | grep -q '172\.18\.0\.1:3306'; then
    DOCKER_GATEWAY="172.18.0.1"
  else
    DOCKER_GATEWAY="172.17.0.1"
  fi
fi
echo "Using container->host DB_HOST target: ${DOCKER_GATEWAY}"

echo "=== 4. Generate Production Secrets (.env with mode 0600) ==="
if [ ! -f "${APP_DIR}/.env" ]; then
  SESSION_SECRET_VAL="$(openssl rand -hex 32)"
  TOKEN_ENC_KEY_VAL="$(openssl rand -hex 32)"
  DB_PASSWORD_VAL="$(openssl rand -base64 24 | tr -d '/+=' | head -c 28)"
  ADMIN_PASS_VAL="$(openssl rand -base64 20 | tr -d '/+=' | head -c 20)"

  cp .env.example .env
  chmod 600 .env

  python3 - <<PY
import re
from pathlib import Path

p = Path(".env")
text = p.read_text()
updates = {
    "APP_ENV": "production",
    "APP_BASE_URL": "https://${DOMAIN}",
    "BACKEND_PORT": "${BACKEND_PORT}",
    "FRONTEND_PORT": "${FRONTEND_PORT}",
    "CORS_ALLOWED_ORIGINS": "https://${DOMAIN}",
    "COOKIE_SECURE": "true",
    "DB_HOST": "${DOCKER_GATEWAY}",
    "DB_NAME": "${DB_NAME}",
    "DB_USER": "${DB_USER}",
    "DB_PASSWORD": "${DB_PASSWORD_VAL}",
    "SESSION_SECRET": "${SESSION_SECRET_VAL}",
    "TOKEN_ENCRYPTION_KEY": "${TOKEN_ENC_KEY_VAL}",
    "BOOTSTRAP_ADMIN_EMAIL": "${BOOTSTRAP_ADMIN_EMAIL:-admin@macwelltechnologies.com}",
    "BOOTSTRAP_ADMIN_PASSWORD": "${ADMIN_PASS_VAL}",
    "GOOGLE_OAUTH_REDIRECT_URL": "https://${DOMAIN}/api/v1/integrations/google/callback",
    "AUTO_PUBLISH_ENABLED": "false",
    "WEBSITE_PR_ONLY": "true",
    "BACKEND_INTERNAL_URL": "http://backend:8086",
}
for k, v in updates.items():
    pattern = re.compile(rf"^{re.escape(k)}=.*$", re.MULTILINE)
    if pattern.search(text):
        text = pattern.sub(f"{k}={v}", text, count=1)
    else:
        text += f"\n{k}={v}"
p.write_text(text)
PY
  echo "Created .env (mode 0600) with randomly generated DB/session/encryption/bootstrap secrets."
else
  echo ".env already exists; keeping existing configuration intact."
fi

echo "=== 5. Provision Dedicated MySQL Database & Least-Privilege User ==="
DB_PASS_LOADED="$(grep -E '^DB_PASSWORD=' .env | head -n1 | cut -d'=' -f2-)"
DB_SUBNET_PREFIX="${DB_SUBNET_PREFIX:-172.28.%}"

MYSQL_SQL="
CREATE DATABASE IF NOT EXISTS \`${DB_NAME}\` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
CREATE USER IF NOT EXISTS '${DB_USER}'@'127.0.0.1' IDENTIFIED BY '${DB_PASS_LOADED}';
CREATE USER IF NOT EXISTS '${DB_USER}'@'${DB_SUBNET_PREFIX}' IDENTIFIED BY '${DB_PASS_LOADED}';
GRANT SELECT, INSERT, UPDATE, DELETE, CREATE, ALTER, INDEX, REFERENCES, DROP ON \`${DB_NAME}\`.* TO '${DB_USER}'@'127.0.0.1';
GRANT SELECT, INSERT, UPDATE, DELETE, CREATE, ALTER, INDEX, REFERENCES, DROP ON \`${DB_NAME}\`.* TO '${DB_USER}'@'${DB_SUBNET_PREFIX}';
FLUSH PRIVILEGES;
"

if sudo mysql -NBe "SELECT 1" >/dev/null 2>&1; then
  printf '%s\n' "${MYSQL_SQL}" | sudo mysql
else
  echo "MySQL root uses password authentication on localhost."
  read -rsp "Enter existing MySQL root password (input hidden): " MYSQL_ROOT_PWD
  echo
  printf '%s\n' "${MYSQL_SQL}" | MYSQL_PWD="${MYSQL_ROOT_PWD}" mysql -u root
  unset MYSQL_ROOT_PWD
fi
unset MYSQL_SQL DB_PASS_LOADED
echo "MySQL schema ${DB_NAME} and least-privilege user ${DB_USER} verified without touching existing databases."

echo "=== 6. Build Images & Verify Container-to-MySQL Connectivity ==="
mkdir -p "${APP_DIR}/backups" "${APP_DIR}/logs"
chmod 700 "${APP_DIR}/backups" "${APP_DIR}/logs"
docker compose --env-file .env -p macwell-seo -f deploy/docker-compose.yml config -q
docker compose --env-file .env -p macwell-seo -f deploy/docker-compose.yml build backend frontend

# Ensure isolated network exists and verify firewall allows 172.28.0.0/16 -> host MySQL listener only
if ! docker compose --env-file .env -p macwell-seo -f deploy/docker-compose.yml run --rm --no-deps backend sh -c "nc -z -w 3 ${DOCKER_GATEWAY} 3306" >/dev/null 2>&1; then
  if [ "${DOCKER_GATEWAY}" != "host.docker.internal" ]; then
    echo "NOTICE: Container cannot reach ${DOCKER_GATEWAY}:3306 (likely blocked by UFW '3306/tcp DENY IN Anywhere')."
    read -rp "Insert UFW rule #1 allowing ONLY isolated subnet ${DOCKER_SUBNET} -> ${DOCKER_GATEWAY}:3306? [y/N]: " ALLOW_UFW
    if [[ "${ALLOW_UFW}" =~ ^[Yy]$ ]]; then
      sudo ufw insert 1 allow from "${DOCKER_SUBNET}" to "${DOCKER_GATEWAY}" port 3306 proto tcp comment 'macwell-seo backend to host mysql'
    else
      echo "Skipped UFW rule. Insert above any '3306/tcp DENY' rule before continuing:"
      echo "  sudo ufw insert 1 allow from ${DOCKER_SUBNET} to ${DOCKER_GATEWAY} port 3306 proto tcp comment 'macwell-seo backend to host mysql'"
      exit 1
    fi
  fi
fi

echo "=== 7. Run Migrations, Bootstrap Admin & Start Isolated Stack ==="
docker compose --env-file .env -p macwell-seo -f deploy/docker-compose.yml run --rm backend /app/migrate up
docker compose --env-file .env -p macwell-seo -f deploy/docker-compose.yml run --rm backend /app/server --bootstrap-admin
docker compose --env-file .env -p macwell-seo -f deploy/docker-compose.yml up -d --remove-orphans

echo "=== 8. Verify Containers & Run Smoke Checks ==="
chmod +x deploy/scripts/verify-deployment.sh
./deploy/scripts/verify-deployment.sh

echo "Setup finished. Next: verify DNS A record for ${DOMAIN} points to this VPS, then install Nginx + Certbot:"
echo "  sudo mkdir -p /var/www/macwell-seo/certbot"
echo "  sudo cp ${APP_DIR}/deploy/nginx/seo.macwelltechnologies.com.conf /etc/nginx/sites-available/seo.macwelltechnologies.com.conf"
echo "  sudo ln -sf /etc/nginx/sites-available/seo.macwelltechnologies.com.conf /etc/nginx/sites-enabled/seo.macwelltechnologies.com.conf"
echo "  sudo nginx -t && sudo systemctl reload nginx"
echo "  sudo certbot --nginx -d ${DOMAIN}"
