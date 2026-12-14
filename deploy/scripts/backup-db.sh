#!/usr/bin/env bash
set -euo pipefail

# Compressed, checksummed backup for the macwell_seo database.
# Reads DB_* values safely without executing .env (tolerant of unquoted spaces),
# or accepts MYSQL_PWD / ~/.my.cnf. Connects to 127.0.0.1 on the host by default.

ENV_FILE="${ENV_FILE:-.env}"
read_env_val() {
  local key="$1"
  if [ -f "${ENV_FILE}" ]; then
    grep -E "^${key}=" "${ENV_FILE}" | head -n1 | cut -d'=' -f2- || true
  fi
}

DB_HOST="${BACKUP_DB_HOST:-127.0.0.1}"
DB_PORT="${DB_PORT:-$(read_env_val DB_PORT)}"
DB_PORT="${DB_PORT:-3306}"
DB_NAME="${DB_NAME:-$(read_env_val DB_NAME)}"
DB_NAME="${DB_NAME:-macwell_seo}"
DB_USER="${DB_USER:-$(read_env_val DB_USER)}"
DB_USER="${DB_USER:-macwell_seo_app}"
if [ -z "${MYSQL_PWD:-}" ]; then
  ENV_DB_PASS="$(read_env_val DB_PASSWORD)"
  if [ -n "${ENV_DB_PASS}" ]; then
    export MYSQL_PWD="${ENV_DB_PASS}"
  fi
  unset ENV_DB_PASS
fi

BACKUP_DIR="${BACKUP_DIR:-./backups}"
RETENTION_DAYS="${RETENTION_DAYS:-14}"

mkdir -p "${BACKUP_DIR}"
chmod 700 "${BACKUP_DIR}"

STAMP="$(date -u +%Y%m%dT%H%M%SZ)"
OUT_FILE="${BACKUP_DIR}/${DB_NAME}_${STAMP}.sql.gz"
TMP_FILE="$(mktemp "${BACKUP_DIR}/.${DB_NAME}.tmp.XXXXXX")"
trap 'rm -f "${TMP_FILE}"' EXIT

mysqldump \
  --host="${DB_HOST}" \
  --port="${DB_PORT}" \
  --user="${DB_USER}" \
  --single-transaction \
  --routines \
  --triggers \
  --no-tablespaces \
  "${DB_NAME}" | gzip -9 > "${TMP_FILE}"

mv "${TMP_FILE}" "${OUT_FILE}"
chmod 600 "${OUT_FILE}"
sha256sum "${OUT_FILE}" > "${OUT_FILE}.sha256"
chmod 600 "${OUT_FILE}.sha256"

find "${BACKUP_DIR}" -maxdepth 1 -type f \( -name "${DB_NAME}_*.sql.gz" -o -name "${DB_NAME}_*.sql.gz.sha256" \) -mtime +"${RETENTION_DAYS}" -delete

echo "Backup created: ${OUT_FILE}"
