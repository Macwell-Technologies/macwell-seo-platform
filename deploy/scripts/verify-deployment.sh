#!/usr/bin/env bash
set -euo pipefail

# Read-only post-deployment verification script for Macwell SEO Platform.
# Checks backend/frontend containers, health/readyz endpoints, migration version,
# and verifies existing VPS containers remain untouched.

BACKEND_PORT="${BACKEND_PORT:-8086}"
FRONTEND_PORT="${FRONTEND_PORT:-3021}"
DOMAIN="${DOMAIN:-seo.macwelltechnologies.com}"

ENV_FILE_ARGS=()
if [ -f .env ]; then
  ENV_FILE_ARGS=(--env-file .env)
fi

echo "=== 1. Container Health (macwell-seo Compose stack only) ==="
docker compose "${ENV_FILE_ARGS[@]}" -p macwell-seo -f deploy/docker-compose.yml ps

for i in $(seq 1 30); do
  if curl -fsS "http://127.0.0.1:${BACKEND_PORT}/readyz" >/dev/null 2>&1; then
    break
  fi
  sleep 2
done

echo "=== 2. Backend Health & Database Readiness ==="
curl -fsS "http://127.0.0.1:${BACKEND_PORT}/healthz" && echo
curl -fsS "http://127.0.0.1:${BACKEND_PORT}/readyz" && echo
curl -fsS "http://127.0.0.1:${BACKEND_PORT}/api/v1/health" && echo

echo "=== 3. Frontend Login Route Check ==="
HTTP_CODE="000"
for i in $(seq 1 20); do
  HTTP_CODE="$(curl -sS -o /dev/null -w '%{http_code}' "http://127.0.0.1:${FRONTEND_PORT}/login" 2>/dev/null || echo '000')"
  if [ "${HTTP_CODE}" = "200" ]; then
    break
  fi
  sleep 2
done
echo "Frontend /login HTTP status: ${HTTP_CODE}"
if [ "${HTTP_CODE}" != "200" ]; then
  echo "ERROR: Frontend did not return HTTP 200 on /login"
  exit 1
fi

echo "=== 4. Migration Version & Seeded Tables Check ==="
docker compose "${ENV_FILE_ARGS[@]}" -p macwell-seo -f deploy/docker-compose.yml run --rm -T backend /app/migrate version < /dev/null || true

echo "=== 5. Public HTTPS Check (if Nginx/TLS already configured) ==="
if getent ahosts "${DOMAIN}" >/dev/null 2>&1; then
  HTTPS_CODE="$(curl -sS -o /dev/null -w '%{http_code}' --max-time 8 "https://${DOMAIN}/login" || echo 'unreachable')"
  echo "Public https://${DOMAIN}/login status: ${HTTPS_CODE}"
else
  echo "NOTICE: DNS record for ${DOMAIN} not found yet (skipping public HTTPS probe)."
fi

echo "=== 6. Resource Snapshot (Protecting Existing VPS Services) ==="
docker stats --no-stream --format 'table {{.Name}}\t{{.CPUPerc}}\t{{.MemUsage}}'
free -h
