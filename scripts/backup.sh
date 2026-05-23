#!/usr/bin/env bash
set -Eeuo pipefail

log() {
  printf '[backup] %s\n' "$*" >&2
}

require_env() {
  local name="$1"
  if [[ -z "${!name:-}" ]]; then
    log "missing required environment variable: ${name}"
    exit 1
  fi
}

require_command() {
  local name="$1"
  if ! command -v "${name}" >/dev/null 2>&1; then
    log "missing required command: ${name}"
    exit 1
  fi
}

require_env BIMP_POSTGRES_DSN
require_env BIMP_MINIO_ENDPOINT
require_env BIMP_MINIO_ACCESS_KEY
require_env BIMP_MINIO_SECRET_KEY
require_env BIMP_MINIO_BUCKET
require_env BIMP_BACKUP_DIR

require_command pg_dump
require_command mc

timestamp="${BIMP_BACKUP_TIMESTAMP:-$(date -u +%Y%m%dT%H%M%SZ)}"
backup_root="${BIMP_BACKUP_DIR%/}/${timestamp}"
postgres_path="${backup_root}/postgres.sql"
minio_path="${backup_root}/minio"
alias_name="${BIMP_MINIO_ALIAS:-bimp-backup}"
scheme="${BIMP_MINIO_SCHEME:-http}"

if [[ "${BIMP_BACKUP_DIR}" == "." || "${BIMP_BACKUP_DIR}" == "./"* ]]; then
  log "BIMP_BACKUP_DIR must be an absolute host path outside the repository"
  exit 1
fi

mkdir -p "${backup_root}" "${minio_path}"
chmod 700 "${backup_root}"

log "dumping postgres to ${postgres_path}"
pg_dump --dbname "${BIMP_POSTGRES_DSN}" --file "${postgres_path}" --format plain --no-owner --no-privileges

log "configuring MinIO alias ${alias_name} for ${BIMP_MINIO_ENDPOINT}"
mc alias set "${alias_name}" "${scheme}://${BIMP_MINIO_ENDPOINT}" "${BIMP_MINIO_ACCESS_KEY}" "${BIMP_MINIO_SECRET_KEY}" >/dev/null

log "mirroring MinIO bucket ${BIMP_MINIO_BUCKET} to ${minio_path}"
mc mirror "${alias_name}/${BIMP_MINIO_BUCKET}" "${minio_path}"

log "backup complete at ${backup_root}"
