#!/usr/bin/env bash
set -euo pipefail

# Verified database restoration script for macwell_seo.
# Usage: ./restore-db.sh <path-to-backup.sql.gz>

if [ "$#" -ne 1 ]; then
  echo "Usage: $0 <backup.sql.gz>" >&2
  exit 2
fi

ENV_FILE="${ENV_FILE:-.env}"
read_env_val() {
  local key="$1"
  if [ -f "${ENV_FILE}" ]; then
    grep -E "^${key}=" "${ENV_FILE}" | head -n1 | cut -d'=' -f2- || true
  fi
}

BACKUP_FILE="$1"
DB_HOST="${RESTORE_DB_HOST:-127.0.0.1}"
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

if [ ! -f "${BACKUP_FILE}" ]; then
  echo "ERROR: Backup file not found: ${BACKUP_FILE}" >&2
  exit 1
fi

if [ -f "${BACKUP_FILE}.sha256" ]; then
  sha256sum -c "${BACKUP_FILE}.sha256"
fi

echo "Restoring ${BACKUP_FILE} into ${DB_NAME} on ${DB_HOST}:${DB_PORT}..."
gzip -dc "${BACKUP_FILE}" | mysql \
  --host="${DB_HOST}" \
  --port="${DB_PORT}" \
  --user="${DB_USER}" \
  "${DB_NAME}"

echo "Restore completed successfully."
