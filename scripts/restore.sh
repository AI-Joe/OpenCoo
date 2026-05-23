#!/usr/bin/env bash
set -Eeuo pipefail

log() {
  printf '[restore] %s\n' "$*" >&2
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
require_env BIMP_RESTORE_DIR

require_command psql
require_command mc

restore_root="${BIMP_RESTORE_DIR%/}"
postgres_path="${restore_root}/postgres.sql"
minio_path="${restore_root}/minio"
alias_name="${BIMP_MINIO_ALIAS:-bimp-restore}"
scheme="${BIMP_MINIO_SCHEME:-http}"

if [[ ! -d "${restore_root}" ]]; then
  log "restore directory does not exist: ${restore_root}"
  exit 1
fi
if [[ ! -f "${postgres_path}" ]]; then
  log "postgres dump not found: ${postgres_path}"
  exit 1
fi
if [[ ! -d "${minio_path}" ]]; then
  log "MinIO mirror directory not found: ${minio_path}"
  exit 1
fi

log "restoring postgres from ${postgres_path}"
psql "${BIMP_POSTGRES_DSN}" --set ON_ERROR_STOP=on --file "${postgres_path}"

log "configuring MinIO alias ${alias_name} for ${BIMP_MINIO_ENDPOINT}"
mc alias set "${alias_name}" "${scheme}://${BIMP_MINIO_ENDPOINT}" "${BIMP_MINIO_ACCESS_KEY}" "${BIMP_MINIO_SECRET_KEY}" >/dev/null

log "mirroring ${minio_path} back to MinIO bucket ${BIMP_MINIO_BUCKET}"
mc mirror --overwrite "${minio_path}" "${alias_name}/${BIMP_MINIO_BUCKET}"

log "restore complete from ${restore_root}"
